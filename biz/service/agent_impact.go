package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
)

type agentImpactRow struct {
	agentTarget
	Seq         int    `json:"seq"`
	StepID      string `json:"stepId"`
	State       string `json:"state"`
	Reason      string `json:"reason,omitempty"`
	CurrentPods *int   `json:"currentPods,omitempty"`
}

type agentSimilar struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
	Common      int    `json:"common"`
	SameTask    bool   `json:"sameTask"`
}

func (t agentTarget) objectKey() string {
	return strings.Join([]string{t.Cluster, t.Namespace, t.APIGroup, t.Resource, t.Name}, "\x00")
}

func agentTargetPods(u *auth.User, t agentTarget) *int {
	if t.Cluster == "" || t.Resource == "" || t.Name == "" {
		return nil
	}
	if t.Resource == "pods" && t.APIGroup == "" {
		return new(1)
	}
	if t.Resource != "nodes" && t.Resource != "services" && t.APIGroup != "apps" {
		return nil
	}
	a, err := mcpAuthority(u)
	if err != nil || !mcpCanK8sScoped(a, t.APIGroup, t.Resource, authz.VerbGet, t.Cluster, t.Namespace) {
		return nil
	}
	cl, err := mcpClusterClient(t.Cluster)
	if err != nil {
		return nil
	}
	if t.Resource == "nodes" && t.APIGroup == "" {
		if !mcpCanK8sScoped(a, "", "pods", authz.VerbList, t.Cluster, "") {
			return nil
		}
		return agentCountPods(t.Cluster, "", "fieldSelector="+url.QueryEscape("spec.nodeName="+t.Name))
	}
	data, status, err := mcpDo(cl, "GET", mcpK8sPathV(cl, t.APIGroup, t.Resource, t.Namespace, t.Name), nil)
	if err != nil || status != 200 {
		return nil
	}
	var obj struct {
		Spec struct {
			Selector map[string]any `json:"selector"`
		} `json:"spec"`
		Status struct {
			Replicas  *int `json:"replicas"`
			Scheduled *int `json:"currentNumberScheduled"`
		} `json:"status"`
	}
	if json.Unmarshal(data, &obj) != nil {
		return nil
	}
	if t.APIGroup == "apps" {
		if t.Resource == "daemonsets" {
			return obj.Status.Scheduled
		}
		return obj.Status.Replicas
	}
	if len(obj.Spec.Selector) == 0 || !mcpCanK8sScoped(a, "", "pods", authz.VerbList, t.Cluster, t.Namespace) {
		return nil
	}
	selector := []string{}
	for k, v := range obj.Spec.Selector {
		val, ok := v.(string)
		if !ok {
			return nil
		}
		selector = append(selector, k+"="+val)
	}
	return agentCountPods(t.Cluster, t.Namespace, "labelSelector="+url.QueryEscape(strings.Join(selector, ",")))
}

func agentCountPods(cluster, ns, query string) *int {
	cl, err := mcpClusterClient(cluster)
	if err != nil {
		return nil
	}
	data, status, err := mcpDo(cl, "GET", mcpK8sPath("", "pods", ns, "")+"?limit=500&"+query, nil)
	if err != nil || status != 200 {
		return nil
	}
	var result struct {
		Items    []struct{} `json:"items"`
		Metadata struct {
			Continue string `json:"continue"`
		} `json:"metadata"`
	}
	if json.Unmarshal(data, &result) != nil || result.Metadata.Continue != "" {
		return nil
	}
	return new(len(result.Items))
}

func (s *Services) agentImpact(ctx context.Context, c *app.RequestContext) {
	u := s.agentPrincipal(ctx, c)
	if u == nil {
		return
	}
	var plan db.TableMCPChangePlan
	if err := s.DB.Where("id = ? AND user_id = ?", c.Param("planId"), u.ID).Take(&plan).Error; err != nil {
		response.Fail(c, 404, "未找到计划")
		return
	}
	steps, err := s.mcpPlanStepsRows(plan.ID)
	if err != nil {
		response.Fail(c, 500, "无法读取计划步骤")
		return
	}
	decision, err := s.agentPlanDecision(u, &plan, steps)
	if err != nil {
		response.Fail(c, 500, "无法读取当前策略")
		return
	}
	rows := make([]agentImpactRow, 0, len(steps))
	clusters, scopes, objects := map[string]bool{}, map[string]bool{}, map[string]bool{}
	changed := false
	for i := range steps {
		st := &steps[i]
		t := agentStepTarget(st)
		row := agentImpactRow{agentTarget: t, Seq: st.Seq, StepID: st.ID, State: "unknown"}
		if t.Cluster != "" {
			clusters[t.Cluster] = true
		}
		if t.Namespace != "" {
			scopes[t.Cluster+"/"+t.Namespace] = true
		}
		if t.Resource != "" {
			objects[t.objectKey()] = true
		}
		b := agentStepBaseline(st)
		switch {
		case b == nil:
			row.Reason = "旧计划没有基线"
		case b.Unavailable != "":
			row.Reason = b.Unavailable
		case i >= 50:
			row.Reason = "仅预览前 50 步，执行时校验全部已批准步骤"
		case st.Status == "SKIPPED" || st.Status == "APPLIED" || st.Status == "ROLLED_BACK":
			row.State = "closed"
		default:
			live, err := agentReadBaseline(u, t)
			if err != nil || live.Unavailable != "" {
				row.Reason = "当前无法核对对象"
			} else if agentCompareBaseline(*b, live) != nil {
				row.State = "changed"
				changed = true
			} else if live.Missing {
				row.State = "new"
			} else {
				row.State = "current"
				row.CurrentPods = agentTargetPods(u, t)
			}
		}
		rows = append(rows, row)
	}
	similar, err := s.agentSimilarPlans(&plan, objects)
	if err != nil {
		response.Fail(c, 500, "无法读取同类操作")
		return
	}
	var extensions int64
	if err := s.DB.Model(&db.TableMCPPlanEvent{}).Where("user_id = ? AND plan_id = ? AND event = ?", u.ID, plan.ID, agentExtensionEvent).Count(&extensions).Error; err != nil {
		response.Fail(c, 500, "无法读取延期记录")
		return
	}
	summary := fmt.Sprintf("%d 个步骤涉及 %d 个集群、%d 个命名空间和 %d 个目标。", len(steps), len(clusters), len(scopes), len(objects))
	if len(rows) == 1 {
		r := rows[0]
		summary = fmt.Sprintf("%s 将作用于 %s 的 %s/%s。", r.Tool, strings.Trim(r.Cluster+"/"+r.Namespace, "/"), r.Resource, r.Name)
		if r.Replicas != nil {
			summary += fmt.Sprintf("期望副本数为 %d。", *r.Replicas)
		}
	}
	response.OK(c, map[string]any{"summary": summary, "rows": rows, "changed": changed, "similar": similar, "decision": decision, "extensions": extensions, "automated": derefStr(plan.ApproverUserID) == "policy"})
}

func (s *Services) agentSimilarPlans(plan *db.TableMCPChangePlan, objects map[string]bool) ([]agentSimilar, error) {
	out := []agentSimilar{}
	var history []db.TableMCPChangePlan
	err := s.DB.Select("id", "description", "status", "create_time", "client_task_id").Where("user_id = ? AND id <> ?", plan.UserID, plan.ID).Order("create_time DESC").Limit(100).Find(&history).Error
	if err != nil || len(history) == 0 {
		return out, err
	}
	ids := make([]string, 0, len(history))
	for _, item := range history {
		ids = append(ids, item.ID)
	}
	var steps []db.TableMCPChangePlanStep
	if err := s.DB.Select("plan_id", "tool_name", "args_json").Where("plan_id IN ?", ids).Order("create_time DESC").Limit(1000).Find(&steps).Error; err != nil {
		return nil, err
	}
	matches := map[string][]string{}
	for i := range steps {
		id := steps[i].PlanID
		key := agentStepTarget(&steps[i]).objectKey()
		if objects[key] && !slices.Contains(matches[id], key) {
			matches[id] = append(matches[id], key)
		}
	}
	for _, item := range history {
		if len(matches[item.ID]) > 0 {
			out = append(out, agentSimilar{item.ID, item.Description, item.Status, mcpMillisISO(item.CreateTime), len(matches[item.ID]), derefStr(plan.ClientTaskID) != "" && derefStr(plan.ClientTaskID) == derefStr(item.ClientTaskID)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Common > out[j].Common })
	return out[:min(len(out), 10)], nil
}
