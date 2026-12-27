package service

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

// oidcUnsignedIDToken 造一枚只用于 claim 解析的假 ID Token（不验签）。
func oidcUnsignedIDToken(t *testing.T, sub, sid string) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	claims := map[string]any{"sub": sub}
	if sid != "" {
		claims["sid"] = sid
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("序列化 claim 失败: %v", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	return header + "." + payload + ".sig"
}

// oidcInsertLegacySessionRow 插入一行 idp_sub / idp_sid 为 NULL 的存量会话
// （升级前创建的行形态：idp_id_token 已加密，但 sub/sid 列未回填）。
func oidcInsertLegacySessionRow(t *testing.T, svc *Services, jti, idToken string) {
	t.Helper()
	enc, err := sysconf.NewOidcFieldCipher(svc.Conf).Encrypt(idToken)
	if err != nil {
		t.Fatalf("加密 idp_id_token 失败: %v", err)
	}
	row := db.TableOidcSession{ID: jti, UserID: "user-legacy", IdpIDToken: &enc}
	if err := svc.DB.Create(&row).Error; err != nil {
		t.Fatalf("直插存量会话行失败: %v", err)
	}
}

func TestBackchannelRequiresIndexedSubject(t *testing.T) {
	idp := newOidcFakeIdP(t)
	svc := oidcBackchannelServices(t, idp, true)

	oidcInsertLegacySessionRow(t, svc, "jti-legacy-match", oidcUnsignedIDToken(t, "oidc-sub-1", ""))
	oidcInsertLegacySessionRow(t, svc, "jti-legacy-other", oidcUnsignedIDToken(t, "another-sub", ""))

	token := oidcBackchannelSign(t, idp, oidcBackchannelBaseClaims(idp))
	c := oidcBackchannelCall(svc, token)
	if c.Response.StatusCode() != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200 (body=%s)", c.Response.StatusCode(), string(c.Response.Body()))
	}
	var env map[string]any
	if err := json.Unmarshal(c.Response.Body(), &env); err != nil {
		t.Fatalf("解析响应体失败: %v", err)
	}
	data, _ := env["data"].(map[string]any)
	if data["revokedSessions"] != float64(0) {
		t.Fatalf("不应根据缺少身份索引的会话撤销用户，got %v", data["revokedSessions"])
	}
	var left int64
	if err := svc.DB.Model(&db.TableOidcSession{}).Where("user_id = ?", "user-legacy").Count(&left).Error; err != nil || left != 2 {
		t.Fatalf("无身份索引的会话不应被更改，剩余 %d, err=%v", left, err)
	}
	var count int64
	if err := svc.DB.Model(&db.TableJwtBlacklist{}).Where("user_id = ?", "user-legacy").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("不应拉黑无关凭据，got %d, err=%v", count, err)
	}
}

func TestBackchannelUnknownSessionDoesNotRevokeSubject(t *testing.T) {
	svc := oidcBackchannelServices(t, newOidcFakeIdP(t), true)
	sub, sid := "subject-1", "live"
	for _, row := range []db.TableOidcSession{
		{ID: "jti-live", UserID: "alice", IdpSub: &sub, IdpSid: &sid},
		{ID: "jti-nosid", UserID: "alice", IdpSub: &sub},
	} {
		if err := svc.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if got := svc.oidcRevokeSessions(&oidcLogoutToken{subject: sub, sessionID: "other"}); got != 0 {
		t.Fatalf("unmatched sid revoked %d", got)
	}
	if got := svc.oidcRevokeSessions(&oidcLogoutToken{subject: sub, sessionID: sid}); got != 1 {
		t.Fatalf("matched sid revoked %d", got)
	}
	if got := svc.oidcRevokeSessions(&oidcLogoutToken{subject: sub}); got != 1 {
		t.Fatalf("subject logout revoked %d", got)
	}
}
