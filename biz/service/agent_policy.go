package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/mcp"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

const (
	agentManual = "manual"
	agentAllow  = "allow"
	agentDeny   = "deny"
)

type agentTarget struct {
	Cluster   string `json:"cluster"`
	Namespace string `json:"namespace"`
	APIGroup  string `json:"apiGroup"`
	Resource  string `json:"resource"`
	Name      string `json:"name"`
	Tool      string `json:"tool"`
	Danger    string `json:"danger"`
	Replicas  *int   `json:"replicas,omitempty"`
}

type agentActor struct {
	User   string   `json:"user"`
	Groups []string `json:"groups"`
	Client string   `json:"client"`
}

type agentDecision struct {
	Decision string   `json:"decision"`
	Would    string   `json:"would"`
	Mode     string   `json:"mode"`
	RuleIDs  []string `json:"ruleIds"`
	Reason   string   `json:"reason"`
}

func validateAgentConfig(data []byte) error {
	var envelope struct {
		Policy json.RawMessage `json:"approvalPolicy"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if len(envelope.Policy) == 0 || string(envelope.Policy) == "null" {
		return nil
	}
	var policy sysconf.AgentPolicy
	decoder := json.NewDecoder(bytes.NewReader(envelope.Policy))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		return err
	}
	return validateAgentPolicy(&policy)
}

func validateAgentPolicy(p *sysconf.AgentPolicy) error {
	if p == nil {
		return nil
	}
	switch p.Mode {
	case "off", "shadow", "enforce":
	default:
		return errors.New("策略模式须为 off、shadow 或 enforce")
	}
	switch p.ToolLanguage {
	case "", "zh", "en", "both":
	default:
		return errors.New("工具语言须为 zh、en 或 both")
	}
	if p.OutputSchema && !p.StructuredContent {
		return errors.New("发布输出结构前须启用结构化结果")
	}
	if len(p.Allow)+len(p.Deny) > 200 {
		return errors.New("最多可配置 200 条规则")
	}
	seen := map[string]bool{}
	for _, r := range append(slices.Clone(p.Allow), p.Deny...) {
		if r.ID == "" || r.ID != strings.TrimSpace(r.ID) || len(r.ID) > 100 || seen[r.ID] {
			return fmt.Errorf("规则 ID 为空、过长或重复 %q", r.ID)
		}
		seen[r.ID] = true
		if len(r.Description) > 1000 {
			return fmt.Errorf("规则 %s 说明过长", r.ID)
		}
		for _, dim := range [][]string{r.Users, r.Groups, r.Clients, r.Clusters, r.Tools, r.Namespaces, r.APIGroups, r.Resources, r.Names, r.DangerLevels} {
			if len(dim) > 100 {
				return fmt.Errorf("规则 %s 单个维度最多 100 个值", r.ID)
			}
			for _, v := range dim {
				if len(v) > 256 || v == "" || strings.TrimSpace(v) != v || strings.ContainsAny(v, "*\n\r\x00") {
					return fmt.Errorf("规则 %s 维度须填写精确值，不限时请留空", r.ID)
				}
			}
		}
		for _, tool := range r.Tools {
			if !planStepAllowedTools[tool] {
				return fmt.Errorf("规则 %s 包含未知的写工具 %s", r.ID, tool)
			}
		}
		for _, d := range r.DangerLevels {
			if d != DangerLow && d != DangerMedium && d != DangerHigh {
				return fmt.Errorf("规则 %s 危险级别无效", r.ID)
			}
		}
		if (r.MinReplicas != nil && *r.MinReplicas < 0) || (r.MaxReplicas != nil && *r.MaxReplicas < 0) || (r.MinReplicas != nil && r.MaxReplicas != nil && *r.MinReplicas > *r.MaxReplicas) {
			return fmt.Errorf("规则 %s 副本数区间无效", r.ID)
		}
		if (r.MinReplicas != nil || r.MaxReplicas != nil) && !slices.Equal(r.Tools, []string{"scale_workload"}) {
			return fmt.Errorf("规则 %s 副本范围仅适用于单独的扩缩容规则", r.ID)
		}
	}
	for _, r := range p.Allow {
		if (len(r.Users) == 0 && len(r.Groups) == 0) || len(r.Clusters) == 0 || len(r.Namespaces) == 0 || len(r.Tools) == 0 || len(r.Resources) == 0 {
			return fmt.Errorf("放行规则 %s 须限定用户或组、集群、命名空间、工具和资源", r.ID)
		}
		for _, tool := range r.Tools {
			switch tool {
			case "restart_workload", "rollback_workload":
			case "scale_workload":
				if r.MinReplicas == nil || r.MaxReplicas == nil || *r.MinReplicas < 1 {
					return fmt.Errorf("放行规则 %s 须明确副本上下限，至少保留 1 个副本", r.ID)
				}
			default:
				return fmt.Errorf("放行规则 %s 仅允许低风险的扩缩容、重启或回滚", r.ID)
			}
		}
	}
	return nil
}

func agentMatches(r sysconf.AgentRule, a agentActor, t agentTarget) bool {
	if r.Disabled {
		return false
	}
	if len(r.Groups) > 0 && !slices.ContainsFunc(a.Groups, func(g string) bool { return slices.Contains(r.Groups, g) }) {
		return false
	}
	match := func(list []string, value string) bool { return len(list) == 0 || slices.Contains(list, value) }
	group := t.APIGroup
	if group == "" {
		group = "core"
	}
	return match(r.Users, a.User) && match(r.Tools, t.Tool) && match(r.Clients, a.Client) && match(r.Clusters, t.Cluster) &&
		match(r.Namespaces, t.Namespace) && match(r.APIGroups, group) && match(r.Resources, t.Resource) && match(r.Names, t.Name) && match(r.DangerLevels, t.Danger) &&
		(r.MinReplicas == nil || (t.Replicas != nil && *t.Replicas >= *r.MinReplicas)) &&
		(r.MaxReplicas == nil || (t.Replicas != nil && *t.Replicas <= *r.MaxReplicas))
}

func agentEvaluate(p *sysconf.AgentPolicy, actor agentActor, targets []agentTarget, verified bool) agentDecision {
	d := agentDecision{Decision: agentManual, Would: agentManual, Mode: "off", RuleIDs: []string{}, Reason: "策略未启用，需人工审批"}
	if p == nil || p.Mode == "off" {
		return d
	}
	d.Mode = p.Mode
	covered := len(targets) > 0
	for _, t := range targets {
		for _, r := range p.Deny {
			if agentMatches(r, actor, t) {
				d.Would = agentDeny
				d.RuleIDs = []string{r.ID}
				break
			}
		}
		if d.Would == agentDeny {
			break
		}
		allowed := false
		if t.Danger == DangerLow && t.Name != "" && t.APIGroup == "apps" {
			for _, r := range p.Allow {
				if agentMatches(r, actor, t) {
					allowed = true
					if !slices.Contains(d.RuleIDs, r.ID) {
						d.RuleIDs = append(d.RuleIDs, r.ID)
					}
					break
				}
			}
		}
		covered = covered && allowed
	}
	switch {
	case d.Would == agentDeny:
		d.Reason = "命中拒绝规则，拒绝优先"
	case !covered:
		d.Reason = "存在没有放行的步骤，需人工审批"
	case !verified:
		d.Reason = "对象基线不完整，需人工审批"
	default:
		d.Would = agentAllow
		d.Reason = "全部步骤命中放行规则"
	}
	if p.Mode == "enforce" {
		d.Decision = d.Would
	} else {
		d.Reason = "影子模式仅记录结果。" + d.Reason
	}
	return d
}

func (s *Services) agentPolicy() *sysconf.AgentPolicy {
	if s.Conf == nil {
		return nil
	}
	return s.Conf.LoadMcp().ApprovalPolicy
}

func (s *Services) agentDecide(u *auth.User, client string, targets []agentTarget, verified bool) (agentDecision, error) {
	p := s.agentPolicy()
	if err := validateAgentPolicy(p); err != nil {
		return agentDecision{}, err
	}
	actor := agentActor{User: u.ID, Client: client}
	if p != nil && p.Mode != "off" {
		for _, r := range append(slices.Clone(p.Allow), p.Deny...) {
			if len(r.Groups) == 0 {
				continue
			}
			err := s.DB.Table("kb_u_user_group AS ug").Joins("JOIN kb_u_group AS g ON g.id = ug.kb_group_id AND g.deleted = 0 AND g.status = 'enabled'").
				Where("ug.kb_user_id = ? AND ug.kb_user_source = ? AND ug.deleted = 0 AND ug.status = 'enabled' AND ug.expiry_date > CURRENT_TIMESTAMP", u.ID, u.Source).
				Pluck("ug.kb_group_id", &actor.Groups).Error
			if err != nil {
				return agentDecision{}, errors.New("无法验证用户组")
			}
			break
		}
	}
	return agentEvaluate(p, actor, targets, verified), nil
}

func agentTargetFromArgs(tool string, args map[string]any) agentTarget {
	t := agentTarget{Tool: tool, Cluster: mcpArg(args, "clusterId"), Namespace: mcpArg(args, "namespace"), APIGroup: mcpArg(args, "apiGroup"), Resource: mcpArg(args, "resource"), Name: mcpArg(args, "name"), Danger: DangerMedium}
	if info, ok := mcp.Find(tool); ok && info.Meta.DangerLevel != "" {
		t.Danger = info.Meta.DangerLevel
	}
	switch tool {
	case "apply_k8s":
		obj, _ := mcpParseYAMLObject(mcpArg(args, "yaml"))
		meta, _ := obj["metadata"].(map[string]any)
		t.Name = mcpArg(meta, "name")
		t.Namespace = mcpArg(meta, "namespace")
	case "scale_workload", "restart_workload", "rollback_workload":
		t.APIGroup = "apps"
		t.Resource = strings.ToLower(mcpArg(args, "kind")) + "s"
		if t.Resource == "s" || tool == "rollback_workload" {
			t.Resource = "deployments"
		}
		if tool == "scale_workload" {
			t.Replicas = new(mcpArgInt(args, "replicas", -1))
		}
	case "exec_pod_change":
		t.APIGroup = ""
		t.Resource = "pods"
	case "evict_pod":
		t.APIGroup = ""
		t.Resource = "pods"
		t.Name = mcpArg(args, "podName")
	case "drain_node":
		t.APIGroup = ""
		t.Resource = "nodes"
		t.Namespace = ""
		t.Name = mcpArg(args, "nodeName")
	case "delete_k8s_collection":
		t.Name = ""
	}
	return t
}

func agentStepTarget(st *db.TableMCPChangePlanStep) agentTarget {
	var args map[string]any
	_ = json.Unmarshal([]byte(derefStr(st.ArgsJSON)), &args)
	return agentTargetFromArgs(st.ToolName, args)
}

func (s *Services) agentPlanDecision(u *auth.User, plan *db.TableMCPChangePlan, steps []db.TableMCPChangePlanStep) (agentDecision, error) {
	targets := make([]agentTarget, 0, len(steps))
	verified := true
	for i := range steps {
		targets = append(targets, agentStepTarget(&steps[i]))
		baseline := agentStepBaseline(&steps[i])
		if baseline == nil || baseline.Hash == "" || baseline.Missing {
			verified = false
		}
	}
	return s.agentDecide(u, derefStr(plan.ClientName), targets, verified)
}
