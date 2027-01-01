package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sort"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/tuxbuddy/kubuddy-service/pkg/version"
)

// 平台统一运维接口（HTTP 8080，免鉴权）：
//   - GET /healthz 存活；/readyz 就绪；/version 版本；/status 状态
//
// 响应统一为 {code,data,message,trace_id} 信封。

var opsStartTime = time.Now()

type opsEnvelope struct {
	Code    int    `json:"code"`
	Data    any    `json:"data"`
	Message string `json:"message"`
	TraceID string `json:"trace_id"`
}

type opsCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type opsVersionData struct {
	Service   string `json:"service"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time"`
	GoVersion string `json:"go_version"`
	StartTime string `json:"start_time"`
	Uptime    string `json:"uptime"`
}

type opsStatusData struct {
	Service   string     `json:"service"`
	Status    string     `json:"status"`
	Version   string     `json:"version"`
	StartTime string     `json:"start_time"`
	Uptime    string     `json:"uptime"`
	Checks    []opsCheck `json:"checks"`
}

// OpsHealthz 是 GET /healthz 的统一存活探针。
func (s *Services) OpsHealthz(c *app.RequestContext) {
	opsWrite(c, http.StatusOK, 0, "ok", map[string]any{"status": "ok"})
}

// OpsReadyz 是 GET /readyz 的统一就绪探针。
func (s *Services) OpsReadyz(c *app.RequestContext) {
	checks, ok := s.opsChecks(context.Background())
	status := "ok"
	if !ok {
		status = "error"
	}
	data := map[string]any{"status": status, "checks": checks}
	if ok {
		opsWrite(c, http.StatusOK, 0, "ok", data)
		return
	}
	opsWrite(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "service unhealthy", data)
}

// OpsVersion 是 GET /version 的统一版本接口。
func (s *Services) OpsVersion(c *app.RequestContext) {
	info := version.Get()
	start, uptime := opsRuntimeInfo()
	opsWrite(c, http.StatusOK, 0, "ok", opsVersionData{
		Service:   "kubuddy-service",
		Version:   info.Version,
		Commit:    info.Commit,
		BuildTime: info.BuildTime,
		GoVersion: runtime.Version(),
		StartTime: start,
		Uptime:    uptime,
	})
}

// OpsStatus 是 GET /status 的统一状态接口。
func (s *Services) OpsStatus(c *app.RequestContext) {
	checks, ok := s.opsChecks(context.Background())
	status := "ok"
	if !ok {
		status = "error"
	}
	start, uptime := opsRuntimeInfo()
	data := opsStatusData{
		Service:   "kubuddy-service",
		Status:    status,
		Version:   version.Version(),
		StartTime: start,
		Uptime:    uptime,
		Checks:    checks,
	}
	if ok {
		opsWrite(c, http.StatusOK, 0, "ok", data)
		return
	}
	opsWrite(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "service unhealthy", data)
}

// OpsMetrics 是 GET /metrics 的统一 Prometheus 抓取入口（与业务接口同端口 8080）。
func (s *Services) OpsMetrics(c *app.RequestContext) {
	rec := httptest.NewRecorder()
	s.handleMetrics(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	ct := rec.Header().Get("Content-Type")
	if ct == "" {
		ct = "text/plain; version=0.0.4; charset=utf-8"
	}
	c.Data(rec.Code, ct, rec.Body.Bytes())
}

func (s *Services) opsChecks(ctx context.Context) ([]opsCheck, bool) {
	raw, ok := s.dependencyReadiness(ctx)
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
	checks := make([]opsCheck, 0, len(names))
	for _, name := range names {
		value := raw[name]
		check := opsCheck{Name: name, Status: "ok"}
		if value != "ok" {
			check.Status = "error"
			check.Error = value
		}
		checks = append(checks, check)
	}
	return checks, ok
}

func opsRuntimeInfo() (string, string) {
	return opsStartTime.UTC().Format(time.RFC3339), time.Since(opsStartTime).Truncate(time.Second).String()
}

func opsWrite(c *app.RequestContext, httpStatus, code int, message string, data any) {
	traceID := ""
	if v, ok := c.Get("Kb-Request-Id"); ok {
		if s, ok := v.(string); ok {
			traceID = s
		}
	}
	c.JSON(httpStatus, opsEnvelope{Code: code, Data: data, Message: message, TraceID: traceID})
}
