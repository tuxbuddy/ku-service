package middleware

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/tuxbuddy/kubuddy-service/pkg/routemeta"
)

func TestRetiredAPIGroupsCannotReachHandlers(t *testing.T) {
	for _, path := range []string{"/api/anonymous.kuboard.cn/v4/login-config", "/api/login.kuboard.cn/v4/logout", "/api/auth.kuboard.cn/v4/users", "/api/health.kuboard.cn/v4/diagnostics", "/api/auth.kubuddy.cn.other/v4/users"} {
		if _, ok := routemeta.Match(path); ok {
			t.Fatalf("registered inactive path %s", path)
		}
		for _, method := range []string{"GET", "POST", "OPTIONS", "DELETE"} {
			c := app.NewContext(0)
			c.Request.SetRequestURI(path)
			c.Request.Header.SetMethod(method)
			c.SetHandlers(app.HandlersChain{Contract(nil, "", nil), func(context.Context, *app.RequestContext) { t.Fatal("handler called") }})
			c.Next(context.Background())
			if c.Response.StatusCode() != 404 {
				t.Errorf("%s %s status %d", method, path, c.Response.StatusCode())
			}
		}
	}
	for _, path := range []string{"/api/anonymous.kubuddy.cn/v4/login-config", "/api/login.kubuddy.cn/v4/logout", "/api/auth.kubuddy.cn/v4/users", "/api/health.kubuddy.cn/v4/diagnostics"} {
		if _, ok := routemeta.Match(path); !ok {
			t.Errorf("missing path %s", path)
		}
	}
}
