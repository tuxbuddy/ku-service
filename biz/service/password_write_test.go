package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/tuxbuddy/kubuddy-service/model/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

func TestResetRequiresNewPasswordInJSON(t *testing.T) {
	s := newLoginTestServices(t, &db.TableUser{})
	const initial = "Initial9!Pass"
	const next = "Next9!Pass"
	insertLoginTestUser(t, s, "alice", "alice", initial)
	const path = "/api/auth.kubuddy.cn/v4/users/alice/reset-password"
	encode := func(password string) string { return base64.StdEncoding.EncodeToString([]byte(password)) }
	reset := func(encoded, body, query string, want int) {
		t.Helper()
		c := newFixCtx(http.MethodPost, path+query)
		fixJSONBody(c, body)
		s.resetUserPassword(context.Background(), c, &auth.UserControllerResetUserPasswordReq{UID: "alice", Password: encoded})
		if c.Response.StatusCode() != want {
			t.Fatalf("reset status=%d, want %d", c.Response.StatusCode(), want)
		}
		if encoded != "" && len(encoded) > 5 && bytes.Contains(c.Response.Body(), []byte(encoded)) {
			t.Fatal("response contains password")
		}
	}
	jsonBody := func(value string) string { return `{"password":"` + value + `"}` }
	reset("", "{}", "", 400)
	reset("!", jsonBody("!"), "", 400)
	reset(encode("weak"), jsonBody(encode("weak")), "", 400)
	reset(encode(next), "{}", "?password="+encode(next), 400)
	reset(encode(next), jsonBody(encode(next)), "?password=old", 400)
	reset(encode(next), jsonBody(encode(initial)), "", 400)
	reset(encode(initial), jsonBody(encode(initial)), "", 400)
	reset(encode(next), jsonBody(encode(next)), "", 200)
	reset(encode(initial), jsonBody(encode(initial)), "", 400)
	var user db.TableUser
	if err := s.DB.First(&user, "id = ?", "alice").Error; err != nil || user.Password == nil {
		t.Fatalf("read user: %v", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(*user.Password), []byte(next)) != nil || user.ResourceVer != 1 {
		t.Fatal("password or revision did not change exactly once")
	}
}

func TestPasswordWriteRedaction(t *testing.T) {
	for _, path := range []string{"/api/auth.kubuddy.cn/v4/users/alice/reset-password", "/api/login.kubuddy.cn/v4/login-update-password"} {
		for _, body := range []string{`{"password":"do-not-log"}`, `{"password":"do-not-log"`} {
			c := newFixCtx(http.MethodPost, path+"?password=do-not-log")
			fixJSONBody(c, body)
			b, _ := (&Services{}).auditBodies(c, path, "", "", "", "")
			if strings.Contains(string(b)+auditFullURL(c, path), "do-not-log") {
				t.Fatal("password written to audit")
			}
		}
	}
}
