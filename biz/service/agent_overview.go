package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
)

type agentUsage struct {
	Tool   string `json:"tool"`
	Client string `json:"client"`
	Key    string `json:"key" gorm:"column:key_id"`
	Calls  int64  `json:"calls"`
	Errors int64  `json:"errors"`
	Last   string `json:"last" gorm:"column:last_seen"`
}

func (s *Services) agentUsage(owner string, from, now time.Time) ([]agentUsage, bool) {
	result := []agentUsage{}
	partial := false
	for _, table := range db.AuditEventTableNames(from, now) {
		if !s.DB.Migrator().HasTable(table) {
			partial = true
			continue
		}
		var rows []agentUsage
		err := s.DB.Table(table).Select("request_uri AS tool, client_name AS client, access_key_id AS key_id, COUNT(*) AS calls, SUM(CASE WHEN status >= 400 THEN 1 ELSE 0 END) AS errors, MAX(req_time) AS last_seen").
			Where("user_id = ? AND req_time >= ? AND req_time <= ? AND request_uri LIKE ?", owner, from, now, "/mcp/tools/%").
			Group("request_uri,client_name,access_key_id").Order("last_seen DESC").Limit(501).Scan(&rows).Error
		if err != nil {
			partial = true
			continue
		}
		if len(rows) > 500 {
			partial = true
			rows = rows[:500]
		}
		for _, r := range rows {
			r.Tool = strings.TrimPrefix(r.Tool, "/mcp/tools/")
			if len(r.Key) > 6 {
				r.Key = "…" + r.Key[len(r.Key)-6:]
			} else if r.Key != "" {
				r.Key = "••••"
			}
			result = append(result, r)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Last > result[j].Last })
	return result, partial
}

func (s *Services) agentOverview(ctx context.Context, c *app.RequestContext) {
	u := s.agentPrincipal(ctx, c)
	if u == nil {
		return
	}
	a, err := auth.GetAuthority(s.DB, u.Source, u.ID)
	if err != nil {
		response.Fail(c, 403, "无法读取工具权限")
		return
	}
	cfg := s.Conf.LoadMcp()
	now := time.Now()
	since := now.AddDate(0, 0, -30)
	var rows []struct {
		Status string
		Total  int64
	}
	err = s.DB.Model(&db.TableMCPChangePlan{}).Select("status, COUNT(*) AS total").Where("user_id = ? AND create_time >= ?", u.ID, since).Group("status").Scan(&rows).Error
	if err != nil {
		response.Fail(c, 500, "无法读取计划统计")
		return
	}
	status := map[string]int64{}
	var total, finished, pending, rolledBack int64
	for _, r := range rows {
		status[r.Status] = r.Total
		total += r.Total
		if planStatusTerminal[r.Status] {
			finished += r.Total
		}
	}
	err = s.DB.Model(&db.TableMCPChangePlanStep{}).Joins("JOIN kb_mcp_change_plan AS p ON p.id = kb_mcp_change_plan_step.plan_id").
		Where("p.user_id = ? AND p.create_time >= ? AND kb_mcp_change_plan_step.status = ?", u.ID, since, "ROLLED_BACK").Distinct("plan_id").Count(&rolledBack).Error
	if err != nil {
		response.Fail(c, 500, "无法读取回滚统计")
		return
	}
	err = s.DB.Model(&db.TableMCPChangePlan{}).Where("user_id = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)", u.ID, "PENDING", now).Count(&pending).Error
	if err != nil {
		response.Fail(c, 500, "无法读取待批数量")
		return
	}
	usage, partial := s.agentUsage(u.ID, since, now)
	tools := []map[string]any{}
	for _, t := range mcpVisibleTools(cfg, a, s) {
		tools = append(tools, map[string]any{"name": t.Name, "description": agentDescription(t, cfg.ApprovalPolicy), "danger": t.Meta.DangerLevel, "resource": t.Meta.Resource, "verb": t.Meta.Verb, "dryRun": t.Meta.DryRunSupported, "write": t.PlanOnly, "schema": t.InputSchema})
	}
	last := mcpLastClient(u.ID)
	response.OK(c, map[string]any{
		"user": u.ID, "since": since, "status": status, "total": total, "finished": finished, "pending": pending, "rolledBack": rolledBack, "usage": usage, "partial": partial,
		"tools": tools, "enabled": cfg.Enabled, "approval": cfg.RequireApprovalForAgentWrites, "lastClient": last.name, "lastVersion": last.version,
		"canReadPolicy": agentCanConfigure(a, authz.VerbGet), "canWritePolicy": agentCanConfigure(a, authz.VerbUpdate),
		"limits": map[string]any{"bytes": cfg.MaxRequestBodyBytes, "rate": cfg.RateLimitPerUser, "seconds": cfg.RateLimitWindowSeconds, "subscriptions": cfg.MaxSubscriptionsPerUser},
	})
}
