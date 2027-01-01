package service

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
)

type opsTestEnvelope struct {
	Code    int            `json:"code"`
	Data    map[string]any `json:"data"`
	Message string         `json:"message"`
	TraceID string         `json:"trace_id"`
}

func TestOpsReadyzUnifiedEnvelope(t *testing.T) {
	d := newFixTestDB(t)
	s := &Services{DB: d}
	c := app.NewContext(0)
	c.Request.SetMethod(http.MethodGet)
	c.Request.SetRequestURI("/readyz")
	s.OpsReadyz(c)
	if got := c.Response.StatusCode(); got != http.StatusOK {
		t.Fatalf("status=%d, want 200", got)
	}
	var env opsTestEnvelope
	if err := json.Unmarshal(c.Response.Body(), &env); err != nil {
		t.Fatalf("invalid json: %v (%s)", err, c.Response.Body())
	}
	if env.Code != 0 || env.Message != "ok" || env.Data["status"] != "ok" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	checks, ok := env.Data["checks"].([]any)
	if !ok || len(checks) == 0 {
		t.Fatalf("checks missing: %+v", env.Data)
	}
}

func TestOpsReadyzUnavailable(t *testing.T) {
	s := &Services{}
	c := app.NewContext(0)
	c.Request.SetMethod(http.MethodGet)
	c.Request.SetRequestURI("/readyz")
	s.OpsReadyz(c)
	if got := c.Response.StatusCode(); got != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", got)
	}
	var env opsTestEnvelope
	if err := json.Unmarshal(c.Response.Body(), &env); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if env.Code != http.StatusServiceUnavailable || env.Data["status"] != "error" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
}

func TestOpsVersionEnvelope(t *testing.T) {
	s := &Services{}
	c := app.NewContext(0)
	c.Request.SetMethod(http.MethodGet)
	c.Request.SetRequestURI("/version")
	s.OpsVersion(c)
	if got := c.Response.StatusCode(); got != http.StatusOK {
		t.Fatalf("status=%d, want 200", got)
	}
	var env opsTestEnvelope
	if err := json.Unmarshal(c.Response.Body(), &env); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if env.Data["service"] != "kubuddy-service" || env.Data["version"] == "" {
		t.Fatalf("unexpected version data: %+v", env.Data)
	}
}
