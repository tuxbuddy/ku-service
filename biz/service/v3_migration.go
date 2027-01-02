package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

const v3MigrationPath = "/api/config.kubuddy.cn/v4/backup/migrate-v3"

type v3User struct {
	Username string `json:"username"`
	FullName string `json:"fullName"`
	Email    string `json:"email"`
	Disabled bool   `json:"disabled"`
}
type v3Group struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
type v3Membership struct {
	Username string `json:"username"`
	Group    string `json:"group"`
}
type v3Role struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Scope       string            `json:"scope"`
	Rules       []snapshotRuleOut `json:"rules"`
}
type v3Binding struct {
	Role      string `json:"role"`
	Group     string `json:"group"`
	Cluster   string `json:"cluster,omitempty"`
	Namespace string `json:"namespace,omitempty"`
}
type v3Stage struct {
	Groups      []v3Group      `json:"groups"`
	Memberships []v3Membership `json:"memberships"`
	Roles       []v3Role       `json:"roles"`
	Bindings    []v3Binding    `json:"bindings"`
}
type v3Plan struct {
	Users          []v3User `json:"users"`
	Clusters       []string `json:"clusters"`
	Platform       v3Stage  `json:"platform"`
	Kubernetes     v3Stage  `json:"kubernetes"`
	UpdateProfiles bool     `json:"updateProfiles"`
	Title          string   `json:"title,omitempty"`
	ProductName    string   `json:"productName,omitempty"`
	RequireMFA     bool     `json:"requireMfa,omitempty"`
}
type v3MigrationRequest struct {
	Action     string            `json:"action"`
	Connection *v3Connection     `json:"connection,omitempty"`
	Cluster    *v3Inspect        `json:"cluster,omitempty"`
	Plan       *v3Plan           `json:"plan,omitempty"`
	Expected   string            `json:"expected,omitempty"`
	Created    map[string]string `json:"created,omitempty"`
}
type v3Delta struct {
	Stage   string `json:"stage"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Action  string `json:"action"`
	Message string `json:"message"`
}
type v3Report struct {
	Digest        string    `json:"digest"`
	Items         []v3Delta `json:"items"`
	Applied       bool      `json:"applied"`
	GrantsApplied bool      `json:"grantsApplied"`
	Error         string    `json:"error,omitempty"`
}
type v3Target struct {
	Users    []string          `json:"users"`
	Groups   []string          `json:"groups"`
	Clusters map[string]string `json:"clusters"`
}
type v3Run struct {
	tx       *gorm.DB
	report   *v3Report
	stage    string
	apply    bool
	profiles bool
	users    map[string]string
	groups   map[string]string
	roles    map[string]string
	scopes   map[string]string
	clusters map[string]string
	member   map[string]bool
	bound    map[string]bool
	created  map[string]string
	inputs   map[string][sha256.Size]byte
	servers  map[string]string
}

// A migration can assign roles, create accounts and read cross-namespace RBAC.
// A backup-only role must not acquire any of these capabilities.
func v3Administrator(a *authz.Authority) bool {
	if a == nil {
		return false
	}
	for _, verb := range v3Verbs {
		if !a.Kubuddy["*->*"][verb] || !a.Cluster["*->*"]["*"][verb] || !a.Namespace["*->*"]["*->*"][verb] {
			return false
		}
	}
	return true
}

func (s *Services) migrateV3(ctx context.Context, c *app.RequestContext) {
	user := auth.FromContext(ctx)
	_, machine := c.Get("kb-access-key-id")
	if user == nil || machine || auth.CheckAuthority(s.DB, user) != nil {
		response.Fail(c, 403, "请使用控制台管理员登录")
		return
	}
	a, err := auth.GetAuthority(s.DB, user.Source, user.ID)
	if err != nil || !v3Administrator(a) {
		response.Fail(c, 403, "迁移需要平台、集群和命名空间的完整管理权限")
		return
	}
	var req v3MigrationRequest
	if len(c.Request.Body()) > 12<<20 {
		response.Fail(c, 413, "数据过大，请分批迁移")
		return
	}
	dec := json.NewDecoder(bytes.NewReader(c.Request.Body()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		response.Fail(c, 400, "无法识别迁移数据格式")
		return
	}
	var out any
	switch req.Action {
	case "inventory":
		out, err = s.v3Inventory()
	case "source":
		if req.Connection == nil {
			response.Fail(c, 400, "请填写 v3 连接信息")
			return
		}
		out, err = v3Load(ctx, req.Connection)
	case "inspect":
		if req.Cluster == nil || !validV3Name(req.Cluster.Name) {
			response.Fail(c, 400, "请填写集群信息")
			return
		}
		out, err = s.v3InspectCluster(ctx, req.Cluster)
	case "preview", "execute":
		if req.Plan == nil {
			response.Fail(c, 400, "请提供迁移清单")
			return
		}
		out, err = s.v3Process(ctx, req.Plan, req.Expected, req.Created, req.Action == "execute")
	default:
		response.Fail(c, 400, "未知迁移操作")
		return
	}
	if err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	response.OK(c, out)
}

func (s *Services) v3Inventory() (*v3Target, error) {
	out := &v3Target{Clusters: map[string]string{}, Users: []string{}, Groups: []string{}}
	var clusters []db.TableCluster
	if s.DB.Model(&db.TableUser{}).Where("source = ? AND username IS NOT NULL", "dao").Order("username").Pluck("username", &out.Users).Error != nil ||
		s.DB.Model(&db.TableGroup{}).Order("name").Pluck("name", &out.Groups).Error != nil ||
		s.DB.Select("id", "name").Find(&clusters).Error != nil {
		return nil, errors.New("无法读取目标清单")
	}
	for _, c := range clusters {
		out.Clusters[c.Name] = c.ID
	}
	return out, nil
}

func validV3Name(v string) bool {
	return v != "" && v != "." && v != ".." && v == strings.TrimSpace(v) && utf8.RuneCountInString(v) <= 120 &&
		!strings.ContainsAny(v, "*/\\?#%<>") && strings.IndexFunc(v, unicode.IsControl) < 0
}

var v3TokenPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,251}$`)

func v3RuleToken(v string) bool { return v == "*" || v3TokenPattern.MatchString(v) }

func (r *v3Run) add(kind, name, action, reason string) {
	r.report.Items = append(r.report.Items, v3Delta{r.stage, kind, name, action, reason})
}
func v3NewRun(tx *gorm.DB, report *v3Report, apply bool) *v3Run {
	return &v3Run{inputs: map[string][sha256.Size]byte{}, servers: map[string]string{}, tx: tx, report: report, stage: "platform", apply: apply, users: map[string]string{}, groups: map[string]string{}, roles: map[string]string{}, scopes: map[string]string{}, clusters: map[string]string{}, member: map[string]bool{}, bound: map[string]bool{}}
}

// Bind preview to the actual records, including conflicts whose visible
// action does not change when a namesake replaces an account, group or cluster.
// Only the combined digest is returned, never the previous attribute values.
func (r *v3Run) capture(key string, fields ...any) {
	data, _ := json.Marshal(fields)
	r.inputs[key] = sha256.Sum256(data)
}

func (s *Services) v3Process(ctx context.Context, plan *v3Plan, expected string, created map[string]string, apply bool) (*v3Report, error) {
	report := &v3Report{Items: []v3Delta{}}
	run := v3NewRun(s.DB.WithContext(ctx), report, false)
	if apply {
		run.created = created
	}
	run.profiles = plan.UpdateProfiles
	if err := run.stageOne(plan); err != nil {
		return nil, err
	}
	platformInputs := maps.Clone(run.inputs)
	if err := run.stageTwo(plan); err != nil {
		return nil, err
	}
	inputs := run.inputs
	preview, _ := json.Marshal([]any{plan, report.Items, inputs})
	report.Digest = fmt.Sprintf("%x", sha256.Sum256(preview))
	if !apply {
		return report, nil
	}
	if expected == "" || report.Digest != expected {
		return nil, errors.New("清单或目标数据已变化，请重新预览")
	}
	// Re-run under a transaction. The reported actions must still match the
	// approved preview. On a concurrent edit the transaction rolls back.
	committed := &v3Report{Items: []v3Delta{}, Digest: report.Digest}
	run = v3NewRun(nil, committed, true)
	run.created = created
	run.profiles = plan.UpdateProfiles
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		run.tx = tx
		if err := run.stageOne(plan); err != nil {
			return err
		}
		if !maps.Equal(platformInputs, run.inputs) || len(committed.Items) > len(report.Items) || !slices.Equal(committed.Items, report.Items[:len(committed.Items)]) {
			return errors.New("目标发生变化")
		}
		return nil
	})
	if err != nil {
		return nil, errors.New("平台数据导入失败，本阶段已回滚。请检查目标对象并重新预览")
	}
	committed.Applied = true
	auth.EvictAllAuthority()
	if s.Conf != nil {
		s.Conf.Invalidate("ConfigLogin")
		s.Conf.Invalidate("ConfigBranding")
	}
	cut := len(committed.Items)
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		run.tx = tx
		if err := run.stageTwo(plan); err != nil {
			return err
		}
		if !maps.Equal(inputs, run.inputs) || !slices.Equal(committed.Items, report.Items) {
			return errors.New("目标发生变化")
		}
		return nil
	})
	if err != nil {
		committed.Items = committed.Items[:cut]
		committed.Error = "集群授权事务已回滚，平台数据已保留。请复核目标后重新预览并重试授权。"
		return committed, nil
	}
	committed.GrantsApplied = true
	auth.EvictAllAuthority()
	return committed, nil
}

func (r *v3Run) stageOne(plan *v3Plan) error {
	r.stage = "platform"
	if len(plan.Users) > 2000 {
		return errors.New("单次最多导入 2000 名用户")
	}
	for _, name := range plan.Clusters {
		if !validV3Name(name) || r.clusters[name] != "" {
			return errors.New("目标集群名称无效")
		}
		var cluster db.TableCluster
		err := r.query().Select("id", "name", "api_server_url").Where("name = ?", name).Take(&cluster).Error
		if errors.Is(err, gorm.ErrRecordNotFound) && !r.apply && r.created[name] == "" {
			r.clusters[name] = "pending/" + name
			continue
		}
		if err != nil {
			return errors.New("请先导入并确认目标集群 " + name)
		}
		if cluster.Name != name {
			return errors.New("集群名称不完全匹配")
		}
		// For a new cluster, the client sends the UID returned by the
		// create call. A pre-existing name was bound into the digest.
		if id := r.created[name]; id != "" {
			if id != cluster.ID {
				return errors.New("新导入的集群与目标不匹配，请重新预览")
			}
		} else {
			r.capture("cluster/"+name, cluster.ID, cluster.APIServerURL)
		}
		r.clusters[name] = cluster.ID
		r.servers[name] = cluster.APIServerURL
	}
	for _, u := range plan.Users {
		if err := r.user(u); err != nil {
			return errors.New("用户导入检查失败，请检查字段长度和唯一性")
		}
	}
	if err := r.applyStage(&plan.Platform); err != nil {
		return err
	}
	if plan.Title != "" || plan.ProductName != "" {
		patch := map[string]any{}
		for key, val := range map[string]string{"title": plan.Title, "productName": plan.ProductName} {
			if val == "" {
				continue
			}
			if strings.ContainsAny(val, "<>\x00") || utf8.RuneCountInString(val) > 120 {
				return errors.New("品牌文字不符合要求")
			}
			patch[key] = val
		}
		if err := r.settings(sysconf.UIDConfigBranding, patch); err != nil {
			return errors.New("品牌配置更新失败")
		}
	}
	if plan.RequireMFA {
		if err := r.settings(sysconf.UIDConfigLogin, map[string]any{"enableMfa": true, "mfaBindRequired": true}); err != nil {
			return errors.New("登录策略更新失败")
		}
	}
	return nil
}

func (r *v3Run) stageTwo(plan *v3Plan) error {
	r.stage = "kubernetes"
	if r.apply {
		// The first transaction has committed. Lock and re-check any of
		// its identities that the second transaction is about to grant.
		for name, id := range r.clusters {
			var row db.TableCluster
			if err := r.query().Select("id", "name", "api_server_url").Where("id = ?", id).Take(&row).Error; err != nil || row.Name != name || row.APIServerURL != r.servers[name] {
				return errors.New("集群已变化")
			}
		}
		seen := map[string]bool{}
		checkGroup := func(name string) error {
			if id := r.groups[name]; id != "" && !seen[name] {
				var row db.TableGroup
				if err := r.query().Select("name").Where("id = ?", id).Take(&row).Error; err != nil || row.Name != name {
					return errors.New("用户组已变化")
				}
				seen[name] = true
			}
			return nil
		}
		for _, m := range plan.Kubernetes.Memberships {
			if err := checkGroup(m.Group); err != nil {
				return err
			}
			if id := r.users[m.Username]; id != "" {
				var row db.TableUser
				if err := r.query().Select("username").Where("id = ? AND source = ?", id, "dao").Take(&row).Error; err != nil || derefStr(row.Username) != m.Username {
					return errors.New("用户已变化")
				}
			}
		}
		for _, binding := range plan.Kubernetes.Bindings {
			if err := checkGroup(binding.Group); err != nil {
				return err
			}
		}
	}
	return r.applyStage(&plan.Kubernetes)
}

func (r *v3Run) applyStage(stage *v3Stage) error {
	if len(stage.Groups)+len(stage.Memberships)+len(stage.Roles)+len(stage.Bindings) > 20000 {
		return errors.New("单阶段对象超过 20000 个，请分批处理")
	}
	for _, group := range stage.Groups {
		if err := r.group(group); err != nil {
			return errors.New("用户组导入失败，请核对组名")
		}
	}
	for _, role := range stage.Roles {
		if err := r.role(role); err != nil {
			return errors.New("角色导入失败，请核对角色名称、作用域和规则")
		}
	}
	for _, membership := range stage.Memberships {
		if err := r.membership(membership); err != nil {
			return errors.New("导入用户组成员失败")
		}
	}
	for _, binding := range stage.Bindings {
		if err := r.binding(binding); err != nil {
			return errors.New("导入角色绑定失败")
		}
	}
	return nil
}

func (r *v3Run) query() *gorm.DB {
	if r.apply && r.tx.Name() != "sqlite" {
		return r.tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return r.tx
}

func (r *v3Run) user(u v3User) error {
	const kind = "user"
	name := u.Username
	if !validV3Name(name) || utf8.RuneCountInString(name) > 64 || utf8.RuneCountInString(u.Email) > 120 || utf8.RuneCountInString(u.FullName) > 100 {
		return errors.New("用户名称无效")
	}
	if strings.EqualFold(name, "admin") {
		r.add(kind, name, "skip", "保留内置管理员")
		return nil
	}
	if r.users[name] != "" {
		return errors.New("用户重复")
	}
	var row db.TableUser
	err := r.query().Select("id", "username", "full_name", "email", "status", "resource_version").Where("username = ? AND source = ?", name, "dao").Take(&row).Error
	if err == nil {
		if derefStr(row.Username) != name {
			return errors.New("用户名称不完全匹配")
		}
		r.capture("user/"+name, row.ID, row.FullName, row.Email, row.Status, row.ResourceVer)
		r.users[name] = row.ID
		if derefStr(row.FullName) == u.FullName && derefStr(row.Email) == u.Email {
			r.add(kind, name, "same", "保留密码、登录状态及多因素设置")
			return nil
		}
		if !r.profiles {
			r.add(kind, name, "conflict", "资料不同，保留本地资料及登录凭据")
			return nil
		}
		r.add(kind, name, "update", "只更新姓名和邮箱")
		if r.apply {
			return r.tx.Model(&row).Updates(map[string]any{"full_name": u.FullName, "email": u.Email, "resource_version": gorm.Expr("resource_version + 1")}).Error
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	id := authNextUid()
	r.users[name] = id
	r.add(kind, name, "create", "独立随机密码，登录前由管理员重置。不会导入旧密码、密钥或 MFA")
	if !r.apply {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	status := "enabled"
	if u.Disabled {
		status = "disabled"
	}
	return r.tx.Create(&db.TableUser{ID: id, Username: &name, Source: "dao", FullName: &u.FullName, Email: &u.Email, Status: status, Password: new(string(hash)), UserExpiryDate: new(time.Now().AddDate(1, 0, 0)), PasswordExpiryDate: new(time.Now())}).Error
}

func (r *v3Run) group(g v3Group) error {
	if !validV3Name(g.Name) || utf8.RuneCountInString(g.Description) > 500 {
		return errors.New("用户组无效")
	}
	if strings.EqualFold(g.Name, "administrators") {
		r.add("group", g.Name, "skip", "保留内置管理员组")
		return nil
	}
	if r.groups[g.Name] != "" {
		return nil
	}
	var row db.TableGroup
	err := r.query().Where("name = ?", g.Name).Take(&row).Error
	if err == nil {
		if row.Name != g.Name {
			return errors.New("组名称不完全匹配")
		}
		r.capture("group/"+g.Name, row.ID, row.Description, row.Status, row.ResourceVer)
		r.groups[g.Name] = row.ID
		if row.Description != g.Description {
			r.add("group", g.Name, "conflict", "组说明不同，保留现有组及说明")
		} else {
			r.add("group", g.Name, "same", "")
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	row = db.TableGroup{ID: authNextUid(), Name: g.Name, Description: g.Description, Status: "enabled"}
	r.groups[g.Name] = row.ID
	r.add("group", g.Name, "create", g.Description)
	if r.apply {
		return r.tx.Create(&row).Error
	}
	return nil
}

func v3RuleJSON(rules []snapshotRuleOut) (string, error) {
	if len(rules) == 0 || len(rules) > 1000 {
		return "", errors.New("无效的角色规则数量")
	}
	for i := range rules {
		rule := &rules[i]
		if !v3RuleToken(rule.APIGroup) || !v3RuleToken(rule.Resource) || len(rule.Verbs) == 0 {
			return "", errors.New("角色资源无效")
		}
		for _, v := range rule.Verbs {
			if !slices.Contains(v3Verbs, v) {
				return "", errors.New("不支持的动词")
			}
		}
		sort.Strings(rule.Verbs)
	}
	sort.SliceStable(rules, func(i, j int) bool {
		return rules[i].APIGroup+"/"+rules[i].Resource < rules[j].APIGroup+"/"+rules[j].Resource
	})
	raw, _ := json.Marshal(map[string]any{"rules": rules})
	if len(raw) > 60000 {
		return "", errors.New("角色过大")
	}
	return string(raw), nil
}

func (r *v3Run) role(role v3Role) error {
	if !validV3Name(role.Name) || !strings.HasPrefix(role.Name, "v3-") || utf8.RuneCountInString(role.Description) > 500 {
		return errors.New("角色名称无效")
	}
	if (r.stage == "platform" && role.Scope != "kubuddy") || (r.stage == "kubernetes" && role.Scope != "cluster" && role.Scope != "namespace") {
		return errors.New("角色作用域无效")
	}
	if _, ok := r.roles[role.Name]; ok {
		return errors.New("角色重复")
	}
	rules, err := v3RuleJSON(role.Rules)
	if err != nil {
		return err
	}
	var row db.TableRole
	err = r.query().Where("name = ?", role.Name).Take(&row).Error
	r.scopes[role.Name] = role.Scope
	if err == nil {
		if row.Name != role.Name {
			return errors.New("角色名称不完全匹配")
		}
		r.capture("role/"+role.Name, row.ID, row.ScopeType, row.Rules, row.ResourceVer)
		var parsed struct {
			Rules []snapshotRuleOut `json:"rules"`
		}
		_ = json.Unmarshal([]byte(row.Rules), &parsed)
		existing, e := v3RuleJSON(parsed.Rules)
		if e != nil || existing != rules || row.ScopeType != role.Scope {
			r.roles[role.Name] = ""
			r.add("role", role.Name, "conflict", "同名角色权限不同，保留本地角色并跳过绑定")
			return nil
		}
		r.roles[role.Name] = row.ID
		r.add("role", role.Name, "same", "")
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	row = db.TableRole{ID: authNextUid(), Name: role.Name, ScopeType: role.Scope, Description: role.Description, Rules: rules}
	r.roles[role.Name] = row.ID
	r.add("role", role.Name, "create", fmt.Sprintf("%s · %d 条规则", role.Scope, len(role.Rules)))
	if r.apply {
		return r.tx.Create(&row).Error
	}
	return nil
}

func (r *v3Run) groupID(name string) (string, error) {
	if !validV3Name(name) || strings.EqualFold(name, "administrators") {
		return "", nil
	}
	if id, ok := r.groups[name]; ok {
		return id, nil
	}
	var g db.TableGroup
	err := r.query().Select("id", "name", "resource_version").Where("name = ?", name).Take(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err == nil {
		if g.Name != name {
			return "", errors.New("组名称不完全匹配")
		}
		r.capture("group/"+name, g.ID, g.ResourceVer)
		r.groups[name] = g.ID
	}
	return g.ID, err
}

func (r *v3Run) membership(item v3Membership) error {
	username := item.Username
	name := username + " → " + item.Group
	group, err := r.groupID(item.Group)
	if err != nil {
		return err
	}
	user := r.users[username]
	if user == "" && validV3Name(username) && !strings.EqualFold(username, "admin") {
		var row db.TableUser
		err = r.query().Select("id", "username", "resource_version").Where("username = ? AND source = ?", username, "dao").Take(&row).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			if derefStr(row.Username) != username {
				return errors.New("用户名称不完全匹配")
			}
			r.capture("user/"+username, row.ID, row.ResourceVer)
		}
		user = row.ID
	}
	if group == "" || user == "" {
		r.add("membership", name, "skip", "未匹配本地用户或组，或涉及受保护账号")
		return nil
	}
	key := group + "/" + user
	if r.member[key] {
		return nil
	}
	r.member[key] = true
	var n int64
	if err := r.tx.Model(&db.TableUserGroup{}).Where("kb_user_id = ? AND kb_user_source = ? AND kb_group_id = ?", user, "dao", group).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		r.add("membership", name, "same", "已存在，保留状态和期限")
		return nil
	}
	r.add("membership", name, "create", "成员关系有效期一年")
	if r.apply {
		return r.tx.Create(&db.TableUserGroup{ID: authNextUid(), KBUserID: user, KBUserSource: "dao", KBGroupID: group, Status: "enabled", ExpiryDate: new(time.Now().AddDate(1, 0, 0))}).Error
	}
	return nil
}

func (r *v3Run) binding(item v3Binding) error {
	name := item.Group + " → " + item.Role
	group, err := r.groupID(item.Group)
	if err != nil {
		return err
	}
	role := r.roles[item.Role]
	cluster := r.clusters[item.Cluster]
	if item.Cluster != "" {
		name += " · " + strings.TrimRight(item.Cluster+"/"+item.Namespace, "/")
	}
	if group == "" || role == "" {
		r.add("binding", name, "skip", "组未匹配或角色冲突")
		return nil
	}
	scope := r.scopes[item.Role]
	if (scope == "kubuddy") != (r.stage == "platform") || scope == "kubuddy" && (item.Cluster != "" || item.Namespace != "") ||
		scope != "kubuddy" && cluster == "" || scope == "cluster" && item.Namespace != "" ||
		scope == "namespace" && (item.Namespace != "*" && !v3TokenPattern.MatchString(item.Namespace)) {
		return errors.New("无效的授权范围")
	}
	key := strings.Join([]string{group, role, cluster, item.Namespace}, "/")
	if r.bound[key] {
		return nil
	}
	r.bound[key] = true
	var n int64
	if err := r.tx.Model(&db.TableGroupRole{}).Where("kb_group_id = ? AND kb_role_id = ? AND scope_cluster = ? AND scope_namespace = ?", group, role, cluster, item.Namespace).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		r.add("binding", name, "same", "")
		return nil
	}
	r.add("binding", name, "create", "")
	if r.apply {
		return r.tx.Create(&db.TableGroupRole{ID: authNextUid(), KBGroupID: group, KBRoleID: role, ScopeCluster: cluster, ScopeNamespace: item.Namespace}).Error
	}
	return nil
}

func (r *v3Run) settings(id string, patch map[string]any) error {
	var cfg db.TableSystemConfig
	if err := r.query().Where("id = ?", id).First(&cfg).Error; err != nil {
		return err
	}
	r.capture("settings/"+id, cfg.ResourceVer)
	var original map[string]any
	if json.Unmarshal([]byte(cfg.Value), &original) != nil || original == nil {
		return errors.New("无法解析系统配置")
	}
	changed := []string{}
	for k, v := range patch {
		if original[k] != v {
			original[k] = v
			changed = append(changed, k)
		}
	}
	if len(changed) == 0 {
		r.add("settings", cfg.Name, "same", "")
		return nil
	}
	sort.Strings(changed)
	r.add("settings", cfg.Name, "update", "仅更新 "+strings.Join(changed, "、"))
	if !r.apply {
		return nil
	}
	history := cfg
	history.ID = newShortUID()
	history.IsCurrent = false
	if err := r.tx.Create(&history).Error; err != nil {
		return err
	}
	data, err := json.Marshal(original)
	if err != nil {
		return err
	}
	return r.tx.Model(&cfg).Updates(map[string]any{"value": string(data), "update_time": time.Now(), "resource_version": gorm.Expr("resource_version + 1")}).Error
}
