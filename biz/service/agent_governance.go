package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/oekit/authx/uidgen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/orderedmap"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

const agentGroupingEvent = "manual_group"
const agentExtensionEvent = "expiry_extended"

func (s *Services) registerAgentGovernance(h *server.Hertz) {
	const base = "/api/mcp.kubuddy.cn/v4/agent-governance"
	h.GET(base, s.agentOverview)
	h.GET(base+"/impact/:planId", s.agentImpact)
	h.POST(base+"/simulate", s.agentSimulate)
	h.POST(base+"/groups", s.agentChangeGroup)
	h.POST(base+"/extend/:planId", s.agentExtend)
}

func (s *Services) agentPrincipal(ctx context.Context, c *app.RequestContext) *auth.User {
	u := auth.FromContext(ctx)
	if u == nil {
		changePlanUnauthenticated(c)
		return nil
	}
	if auth.CheckAuthority(s.DB, u) != nil {
		response.Fail(c, http.StatusForbidden, "账号不可用")
		return nil
	}
	// Access keys may only read their owner's data. Keep the boundary explicit
	// even if the REST middleware expands its key allow-list in the future.
	if _, machine := c.Get("kb-access-key-id"); string(c.Method()) == http.MethodPost && machine {
		response.Fail(c, http.StatusForbidden, "请使用控制台登录会话")
		return nil
	}
	return u
}

func agentReadRequest(c *app.RequestContext, req any) bool {
	body := c.Request.Body()
	if len(body) > 512<<10 {
		response.Fail(c, 413, "参数过大")
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(req); err != nil || dec.Decode(new(any)) != io.EOF {
		response.Fail(c, 400, "请求格式或字段不合法")
		return false
	}
	return true
}

func agentCanConfigure(a *authz.Authority, verb authz.Verb) bool {
	return a != nil && a.Evaluate(&authz.ApiResource{ScopeType: authz.ScopeKubuddy, Group: "config.kubuddy.cn", Resource: "system-config", Verb: verb, Acceptable: true})
}

// The trial uses a supplied draft, never writes it and never calls a tool.
func (s *Services) agentSimulate(ctx context.Context, c *app.RequestContext) {
	u := s.agentPrincipal(ctx, c)
	if u == nil {
		return
	}
	authzInfo, err := auth.GetAuthority(s.DB, u.Source, u.ID)
	if err != nil || !agentCanConfigure(authzInfo, authz.VerbGet) {
		response.Fail(c, 403, "需要 MCP 配置读取权限")
		return
	}
	var req struct {
		Policy     *sysconf.AgentPolicy `json:"policy"`
		Actor      agentActor           `json:"actor"`
		Targets    []agentTarget        `json:"targets"`
		Unverified bool                 `json:"unverified"`
	}
	if !agentReadRequest(c, &req) {
		return
	}
	if req.Policy == nil {
		req.Policy = s.agentPolicy()
	}
	if err := validateAgentPolicy(req.Policy); err != nil {
		response.Fail(c, 400, err.Error())
		return
	}
	if len(req.Targets) == 0 || len(req.Targets) > 100 {
		response.Fail(c, 400, "需要 1 到 100 个样例步骤")
		return
	}
	for i := range req.Targets {
		t := &req.Targets[i]
		if !planStepAllowedTools[t.Tool] {
			response.Fail(c, 400, "样例必须使用已注册的写工具")
			return
		}
		canonical := agentTargetFromArgs(t.Tool, nil)
		t.Danger = canonical.Danger
		switch t.Tool {
		case "scale_workload", "restart_workload", "rollback_workload":
			t.APIGroup = "apps"
		case "drain_node", "evict_pod", "exec_pod_change":
			t.APIGroup = ""
			t.Resource = canonical.Resource
		}
	}
	response.OK(c, agentEvaluate(req.Policy, req.Actor, req.Targets, !req.Unverified))
}

type agentGroup struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func agentRecord(tx *gorm.DB, row *db.TableMCPChangePlan, event string, value any) error {
	seq, err := planEventNextPlanSeq(tx, row.ID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return tx.Create(&db.TableMCPPlanEvent{EventID: uidgen.UUIDWithHyphen(), UserID: row.UserID, PlanID: row.ID, ClientTaskID: row.ClientTaskID, PlanSeq: seq, Event: event, Status: row.Status, Payload: new(string(data)), CreateTime: time.Now()}).Error
}

func agentLockedPlans(tx *gorm.DB, owner string, ids []string) ([]db.TableMCPChangePlan, error) {
	if err := planEventLockUserCursor(tx, owner); err != nil {
		return nil, err
	}
	q := tx.Where("user_id = ? AND id IN ?", owner, ids).Order("id")
	if tx.Name() != "sqlite" {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []db.TableMCPChangePlan
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) != len(ids) {
		return nil, errors.New("计划不可用或重复")
	}
	return rows, nil
}

func (s *Services) agentChangeGroup(ctx context.Context, c *app.RequestContext) {
	u := s.agentPrincipal(ctx, c)
	if u == nil {
		return
	}
	var req struct {
		PlanIDs []string `json:"planIds"`
		Title   string   `json:"title"`
		Action  string   `json:"action"`
	}
	if !agentReadRequest(c, &req) {
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if len(req.PlanIDs) < 1 || len(req.PlanIDs) > 50 || utf8.RuneCountInString(req.Title) > 100 ||
		(req.Action != "merge" && req.Action != "split" && req.Action != "reset") ||
		(req.Action == "merge" && (len(req.PlanIDs) < 2 || req.Title == "")) {
		response.Fail(c, 400, "请检查分组操作、名称和计划数量（最多 50 个）")
		return
	}
	group := agentGroup{}
	if req.Action == "merge" {
		group = agentGroup{"manual:" + uidgen.UUIDWithHyphen(), req.Title}
	}
	var rows []db.TableMCPChangePlan
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		rows, err = agentLockedPlans(tx, u.ID, req.PlanIDs)
		if err != nil {
			return err
		}
		for i := range rows {
			row := &rows[i]
			if req.Action == "split" {
				group = agentGroup{"manual:" + uidgen.UUIDWithHyphen(), "独立计划 · " + row.ID}
			}
			if err := agentRecord(tx, row, agentGroupingEvent, group); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.Fail(c, 409, "无法调整变更集，请刷新后重试")
		return
	}
	for i := range rows {
		s.agentReviewAudit(c, u, &rows[i], agentGroupingEvent, req.Action)
	}
	response.OK(c, map[string]any{"changed": len(rows)})
}

// Apply only to the summary projection. Never overwrite client_task_id, which
// authenticates apply_plan calls, or join plans from different owners.
func (s *Services) agentReviewGroups(owner string, plans []db.TableMCPChangePlan) (map[string]agentGroup, error) {
	out := map[string]agentGroup{}
	if len(plans) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(plans))
	for _, p := range plans {
		ids = append(ids, p.ID)
	}
	latest := s.DB.Model(&db.TableMCPPlanEvent{}).Select("MAX(id)").Where("user_id = ? AND plan_id IN ? AND event = ?", owner, ids, agentGroupingEvent).Group("plan_id")
	var events []db.TableMCPPlanEvent
	if err := s.DB.Select("plan_id", "payload").Where("user_id = ? AND id IN (?)", owner, latest).Find(&events).Error; err != nil {
		return nil, err
	}
	for _, ev := range events {
		var g agentGroup
		if json.Unmarshal([]byte(derefStr(ev.Payload)), &g) == nil && strings.HasPrefix(g.ID, "manual:") {
			out[ev.PlanID] = g
		}
	}
	return out, nil
}

func (s *Services) agentReviewAudit(c *app.RequestContext, u *auth.User, row *db.TableMCPChangePlan, event, action string) {
	s.mcpPlanAudit(&mcpPlanAuditSpec{c: c, plan: row, actor: u, verb: "update", method: "MCP/plan_" + event, requestURI: "/mcp/change-plans/" + row.ID, status: 200, reqBody: orderedmap.New().Put("action", action), respBody: orderedmap.New().Put("status", row.Status)})
}

func (s *Services) agentExtend(ctx context.Context, c *app.RequestContext) {
	u := s.agentPrincipal(ctx, c)
	if u == nil {
		return
	}
	var req struct {
		Minutes int `json:"minutes"`
	}
	if !agentReadRequest(c, &req) {
		return
	}
	if req.Minutes < 1 || req.Minutes > 1440 {
		response.Fail(c, 400, "单次可延长 1 至 1440 分钟")
		return
	}
	var row db.TableMCPChangePlan
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		plans, err := agentLockedPlans(tx, u.ID, []string{c.Param("planId")})
		if err != nil {
			return err
		}
		row = plans[0]
		if row.Status != "PENDING" || row.ExpiresAt == nil || !row.ExpiresAt.After(time.Now()) {
			return errors.New("计划不可延期")
		}
		var count int64
		if err := tx.Model(&db.TableMCPPlanEvent{}).Where("plan_id = ? AND event = ?", row.ID, agentExtensionEvent).Count(&count).Error; err != nil {
			return err
		}
		if count >= 3 {
			return errors.New("延期次数已达上限")
		}
		until := row.ExpiresAt.Add(time.Duration(req.Minutes) * time.Minute)
		update := tx.Model(&row).Where("status = ? AND expires_at > ?", "PENDING", time.Now()).Update("expires_at", until)
		if update.Error != nil || update.RowsAffected != 1 {
			return errors.New("计划已变更")
		}
		row.ExpiresAt = &until
		return agentRecord(tx, &row, agentExtensionEvent, map[string]any{"minutes": req.Minutes, "expiresAt": until, "count": count + 1})
	})
	if err != nil {
		response.Fail(c, 409, "只能延长未过期的待审批计划，最多 3 次")
		return
	}
	s.agentReviewAudit(c, u, &row, agentExtensionEvent, fmt.Sprintf("+%dm", req.Minutes))
	response.OK(c, map[string]any{"expiresAt": row.ExpiresAt})
}
