package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

type v3Inspect struct {
	Name     string           `json:"name"`
	Existing string           `json:"existing,omitempty"`
	Spec     *clusterSpecBody `json:"spec,omitempty"`
}
type v3RbacObject struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	RoleRef         v3Ref           `json:"roleRef"`
	Subjects        []v3Ref         `json:"subjects"`
	AggregationRule json.RawMessage `json:"aggregationRule"`
	Rules           []struct {
		APIGroups     []string `json:"apiGroups"`
		Resources     []string `json:"resources"`
		Verbs         []string `json:"verbs"`
		ResourceNames []string `json:"resourceNames"`
		URLs          []string `json:"nonResourceURLs"`
	} `json:"rules"`
}
type v3Grant struct {
	Binding   string            `json:"binding"`
	Role      string            `json:"role"`
	Namespace string            `json:"namespace"`
	Subject   v3Ref             `json:"subject"`
	Rules     []snapshotRuleOut `json:"rules"`
}
type v3Inspector struct {
	Version  string    `json:"version"`
	Grants   []v3Grant `json:"grants"`
	Warnings []string  `json:"warnings"`
}

var v3Verbs = []string{"get", "list", "create", "update", "delete"}

func v3TranslateRules(role v3RbacObject) ([]snapshotRuleOut, []string) {
	var out []snapshotRuleOut
	warnings := []string{}
	name := role.Metadata.Name
	if len(role.AggregationRule) > 0 && string(role.AggregationRule) != "null" {
		return nil, []string{name + " 是聚合角色，请人工处理"}
	}
	for _, rule := range role.Rules {
		if len(rule.ResourceNames) > 0 || len(rule.URLs) > 0 || len(rule.APIGroups) == 0 || len(rule.Resources) == 0 {
			warnings = append(warnings, name+" 含限定对象、非资源路径或空规则，已跳过该条")
			continue
		}
		verbs := []string{}
		for _, v := range rule.Verbs {
			if v == "*" {
				verbs = slices.Clone(v3Verbs)
				break
			}
			if !slices.Contains(v3Verbs, v) {
				warnings = append(warnings, name+" 未自动转换动词 "+v)
				continue
			}
			if !slices.Contains(verbs, v) {
				verbs = append(verbs, v)
			}
		}
		if len(verbs) == 0 {
			continue
		}
		for _, g := range rule.APIGroups {
			if g == "" {
				g = "api"
			}
			for _, resource := range rule.Resources {
				if !v3RuleToken(g) || !v3RuleToken(resource) || strings.Contains(resource, "/") {
					warnings = append(warnings, name+" 未自动转换子资源或特殊资源 "+resource)
					continue
				}
				out = append(out, snapshotRuleOut{APIGroup: g, Resource: resource, Verbs: verbs})
			}
		}
	}
	if len(out) == 0 {
		warnings = append(warnings, name+" 没有可映射的规则")
	}
	return out, warnings
}

func v3ReadRbac(ctx context.Context, cli *testClusterClient, kind string) ([]v3RbacObject, error) {
	var out []v3RbacObject
	cursor := ""
	for range 40 {
		q := url.Values{"limit": {"250"}}
		if cursor != "" {
			q.Set("continue", cursor)
		}
		var page struct {
			Items    []v3RbacObject `json:"items"`
			Metadata struct {
				Continue string `json:"continue"`
			} `json:"metadata"`
		}
		if err := v3ClusterGet(ctx, cli, "/apis/rbac.authorization.k8s.io/v1/"+kind+"?"+q.Encode(), &page); err != nil {
			return nil, err
		}
		out = append(out, page.Items...)
		cursor = page.Metadata.Continue
		if cursor == "" {
			return out, nil
		}
	}
	return nil, errors.New("对象数量过多，请拆分处理")
}

func v3ClusterGet(ctx context.Context, cli *testClusterClient, path string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cli.host+path, nil)
	if err != nil {
		return errors.New("集群地址不合法")
	}
	if cli.token != "" {
		req.Header.Set("Authorization", "Bearer "+cli.token)
	}
	httpClient := *cli.client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := httpClient.Do(req)
	if err != nil {
		return errors.New("无法连接 apiserver，请检查地址和证书")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("apiserver HTTP %d", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 10<<20)).Decode(dest) != nil {
		return errors.New("apiserver 数据格式错误或超过大小限制")
	}
	return nil
}

func (s *Services) v3InspectCluster(ctx context.Context, in *v3Inspect) (*v3Inspector, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	spec := in.Spec
	if in.Existing != "" {
		var row db.TableCluster
		if err := s.DB.Where("id = ? AND name = ?", in.Existing, in.Name).First(&row).Error; err != nil {
			return nil, errors.New("目标集群已变化，请重新选择")
		}
		spec = &clusterSpecBody{APIServerURL: &row.APIServerURL, ImportType: &row.ImportType, ImportSecretInfo: &row.ImportSecretInfo, APIServerSkipVerifyHostname: &row.APIServerSkipVerifyHostname}
	}
	if spec == nil || spec.APIServerURL == nil || v3SafeServer(*spec.APIServerURL) == "" || spec.ImportSecretInfo == nil || *spec.ImportSecretInfo == "" || spec.ImportType == nil || (*spec.ImportType != "token" && *spec.ImportType != "kubeconfig") {
		return nil, errors.New("请提供完整的集群凭据和 apiserver 地址")
	}
	if in.Existing == "" && !strings.HasPrefix(*spec.APIServerURL, "https://") {
		return nil, errors.New("新集群请使用 HTTPS apiserver")
	}
	cli, err := s.buildTestClient(spec, in.Name)
	if err != nil {
		return nil, errors.New("无法解析集群凭据")
	}
	var version struct {
		Version string `json:"gitVersion"`
	}
	if err := v3ClusterGet(ctx, cli, "/version", &version); err != nil {
		return nil, err
	}
	if version.Version == "" {
		return nil, errors.New("未识别到 Kubernetes 版本")
	}
	result := &v3Inspector{Version: version.Version, Grants: []v3Grant{}, Warnings: []string{}}
	roles := map[string]v3RbacObject{}
	var bindings []v3RbacObject
	for _, k := range []string{"clusterroles", "roles", "clusterrolebindings", "rolebindings"} {
		items, err := v3ReadRbac(ctx, cli, k)
		if err != nil {
			result.Warnings = append(result.Warnings, k+" 读取失败，无法自动迁移这部分授权。"+err.Error())
			continue
		}
		for _, item := range items {
			if strings.HasSuffix(k, "bindings") {
				bindings = append(bindings, item)
				continue
			}
			roles[item.Metadata.Namespace+"/"+item.Metadata.Name] = item
		}
	}
	for _, binding := range bindings {
		ns := binding.Metadata.Namespace
		roleNS := ns
		if binding.RoleRef.Kind == "ClusterRole" {
			roleNS = ""
		} else if binding.RoleRef.Kind != "Role" || ns == "" {
			continue
		}
		var subjects []v3Ref
		for _, sub := range binding.Subjects {
			if (sub.Kind != "Group" && sub.Kind != "User") || strings.HasPrefix(sub.Name, "system:") || sub.Name == "" {
				continue
			}
			subjects = append(subjects, sub)
		}
		if len(subjects) == 0 {
			continue
		}
		role, ok := roles[roleNS+"/"+binding.RoleRef.Name]
		if !ok {
			result.Warnings = append(result.Warnings, binding.Metadata.Name+" 引用未读取的角色 "+binding.RoleRef.Name)
			continue
		}
		rules, notes := v3TranslateRules(role)
		result.Warnings = append(result.Warnings, notes...)
		if len(rules) == 0 {
			continue
		}
		for _, subject := range subjects {
			result.Grants = append(result.Grants, v3Grant{Binding: binding.Metadata.Name, Role: binding.RoleRef.Kind + "/" + binding.RoleRef.Name, Namespace: ns, Subject: subject, Rules: rules})
			if len(result.Grants) > 3000 {
				return nil, errors.New("授权行超过 3000 条，请按范围迁移")
			}
		}
	}
	return result, nil
}
