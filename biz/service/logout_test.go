package service

import (
	"context"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/middleware"
)

// Verify both middleware stages with real signed tokens and an isolated database.
func TestLogoutRevokesOnlyCurrentSession(t *testing.T) {
	previous := Current()
	t.Cleanup(func() { SetGlobal(previous) })
	SetGlobal(nil) // A detached service must also detach its middleware hooks.
	idp := newOidcFakeIdP(t)
	svc := newOidcSessionTestServices(t, oidcTestConfig(idp.server.URL, []string{oidcTestOrigin}))
	if err := svc.DB.AutoMigrate(&db.TableJwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	keys, err := svc.Keys.Keys()
	if err != nil {
		t.Fatal(err)
	}
	issue := func(jti string) string {
		token, err := keys.Issue("user01", "alice", auth.SourceOIDC, jti, true, time.Hour, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.DB.Create(&db.TableOidcSession{ID: jti, UserID: "user01"}).Error; err != nil {
			t.Fatal(err)
		}
		return token
	}
	token, other := issue("current"), issue("other")
	call := func(token string, revoke bool) int {
		c := app.NewContext(0)
		c.Request.SetRequestURI("/api/login.kubuddy.cn/v4/logout")
		c.Request.Header.SetMethod("POST")
		if token != "" {
			c.Request.Header.Set("Authorization", "Bearer "+token)
		}
		c.SetHandlers(app.HandlersChain{middleware.Contract(svc.Keys, "", svc.DB), middleware.NewAuth(svc.Keys, svc.DB).Handler(), func(ctx context.Context, c *app.RequestContext) {
			if revoke {
				svc.logout(ctx, c)
			} else {
				c.SetStatusCode(204)
			}
		}})
		c.Next(context.Background())
		return c.Response.StatusCode()
	}
	if status := call("invalid", true); status != 401 {
		t.Fatalf("malformed logout = %d", status)
	}
	if status := call("", true); status != 401 {
		t.Fatalf("anonymous logout = %d", status)
	}
	if status := call(token, true); status != 200 {
		t.Fatalf("logout = %d", status)
	}
	if status := call(token, false); status != 401 {
		t.Fatalf("revoked JWT reached handler = %d", status)
	}
	if status := call(other, false); status != 204 {
		t.Fatalf("other JWT blocked = %d", status)
	}
	if oidcCountSessionRows(t, svc, "current") != 0 || oidcCountSessionRows(t, svc, "other") != 1 {
		t.Fatal("wrong refresh session removed")
	}
	if err := svc.DB.Migrator().DropTable(&db.TableJwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	if status := call(other, false); status != 503 {
		t.Fatalf("missing revocation table status = %d", status)
	}
}
