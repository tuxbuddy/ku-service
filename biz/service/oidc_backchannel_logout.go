package service

// OIDC back-channel logout verifies the signed logout_token before revoking
// sessions matched by the indexed provider subject and optional session ID.

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/oekit/logx"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/tuxbuddy/kubuddy-service/model/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
)

const (
	// oidcBackchannelEvent 是 OIDC 规范要求的 logout_token 事件名。
	oidcBackchannelEvent = "http://schemas.openid.net/event/backchannel-logout"
	// oidcLogoutTokenMaxAge 对齐上游 MAX_LOGOUT_TOKEN_AGE_SECONDS = 1800。
	oidcLogoutTokenMaxAge = 1800 * time.Second
	// oidcLogoutClockSkew 对齐上游 CLOCK_SKEW_SECONDS = 300。
	oidcLogoutClockSkew = 300 * time.Second
	// oidcBackchannelLogoutPath 是上游记审计事件时用的 requestUri。
	oidcBackchannelLogoutPath = "/api/anonymous.kubuddy.cn/v4/oidc/backchannel-logout"
)

func init() {
	Register("OidcBackchannelLogoutController.backchannelLogout", func(ctx context.Context, c *app.RequestContext, req any) {
		Current().oidcBackchannelLogout(ctx, c, req)
	})
}

// oidcBackchannelLogout 实现 POST /api/anonymous.kubuddy.cn/v4/oidc/backchannel-logout。
func (s *Services) oidcBackchannelLogout(ctx context.Context, c *app.RequestContext, req any) {
	if _, ok := req.(*auth.OidcBackchannelLogoutControllerBackchannelLogoutReq); !ok {
		response.Fail(c, http.StatusBadRequest, "请求参数缺失")
		return
	}
	cfg := s.Conf.LoadConfigLogin()
	// 上游 OidcBackchannelLogoutService.logout 的第一道门：开关未开 ⇒ 404。
	if cfg == nil || !cfg.OidcBackchannelLogoutEnabled {
		response.Fail(c, http.StatusNotFound, "OIDC backchannel logout is not enabled")
		return
	}
	// 第二道门：没有 provider（未启用 OIDC 或 issuer 为空）⇒ 503。
	if !s.oidcProviderConfigured() {
		response.Fail(c, http.StatusServiceUnavailable, "OIDC is not configured")
		return
	}

	logoutToken, err := s.oidcVerifyLogoutToken(oidcBackchannelLogoutToken(c))
	if err != nil {
		if ve, ok := errors.AsType[*oidcLogoutError](err); ok {
			response.Fail(c, ve.status, ve.message)
			return
		}
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}

	revoked := s.oidcRevokeSessions(logoutToken)
	if revoked == 0 && logoutToken.sessionID == "" {
		// #113：没杀到任何会话要可见（运维曾把「成功撤销 0 条」误读为已全端登出）。
		logx.Warn("OIDC backchannel logout: 未撤销任何会话", "jti", logoutToken.tokenID)
	}
	response.OK(c, map[string]any{"revokedSessions": revoked})
}

// oidcBackchannelLogoutToken 取 logout_token（OIDC Back-Channel Logout §2.4 参数名是下划线）。
// 已移除 logoutToken 驼峰参数兜底：只认规范字段 logout_token。
func oidcBackchannelLogoutToken(c *app.RequestContext) string {
	return strings.TrimSpace(c.Query("logout_token"))
}

// oidcLogoutError 带 HTTP 状态码的校验错误（对齐上游各自的 400/502）。
type oidcLogoutError struct {
	status  int
	message string
}

func (e *oidcLogoutError) Error() string { return e.message }

// oidcLogoutToken 是校验通过的 logout_token 关键 claim。
type oidcLogoutToken struct {
	issuer    string
	subject   string
	sessionID string
	tokenID   string
}

// oidcVerifyLogoutToken 校验 logout_token（对齐上游 OidcLogoutTokenVerifier）。
func (s *Services) oidcVerifyLogoutToken(token string) (*oidcLogoutToken, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is required"}
	}
	cfg := s.Conf.LoadConfigLogin()

	discovery, err := s.oidcDiscover()
	if err != nil {
		// 上游：验签失败且原因是 502/503 ⇒ "provider 暂时不可用"。
		return nil, &oidcLogoutError{status: http.StatusBadGateway, message: "OIDC provider is temporarily unavailable"}
	}

	parts := strings.Split(trimmed, ".")
	if len(parts) != 3 {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}
	var header map[string]any
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}
	kid, _ := header["kid"].(string)
	alg, _ := header["alg"].(string)
	// 上游只接受 RS256/384/512 与 ES256/384/512；其余算法 ⇒ 401 ⇒ 被上层
	// 归一成 400 "logout_token is invalid"。ES 系列复刻端不支持，同样归一。
	hash, ok := oidcLogoutRSHash(alg)
	if !ok {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}

	jwks, err := oidcFetchJWKS(discovery.JwksURI)
	if err != nil {
		return nil, &oidcLogoutError{status: http.StatusBadGateway, message: "OIDC provider is temporarily unavailable"}
	}
	var pub *rsa.PublicKey
	for _, jwk := range jwks.Keys {
		if jwk.Kid == kid {
			if p, kerr := oidcJWKToRSAPublicKey(jwk); kerr == nil {
				pub = p
			}
			break
		}
	}
	if pub == nil {
		// 上游：kid 不在 JWKS ⇒ 401 ⇒ 归一成 400 "logout_token is invalid"。
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}
	signed := parts[0] + "." + parts[1]
	switch hash {
	case crypto.SHA256:
		digest := sha256.Sum256([]byte(signed))
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
			return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
		}
	case crypto.SHA384:
		digest := sha512.Sum384([]byte(signed))
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA384, digest[:], sig); err != nil {
			return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
		}
	default:
		digest := sha512.Sum512([]byte(signed))
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA512, digest[:], sig); err != nil {
			return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
		}
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is invalid"}
	}

	// iss 校验（上游 provider.matchesIssuer：拿 iss 与「去掉尾斜杠的配置 issuer」
	// 逐字比；配置侧两个 issuer 都认）。
	iss, _ := claims["iss"].(string)
	if !oidcIssuerMatches(iss, cfg.OidcIssuerURI, cfg.OidcIssuerExternalURI) {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token issuer mismatch"}
	}

	// aud 校验：必须含 clientId；多 aud 时 azp 必须等于 clientId。
	auds := oidcAudienceList(claims["aud"])
	if !slices.Contains(auds, cfg.OidcClientID) {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token audience mismatch"}
	}
	if len(auds) > 1 {
		azp, _ := claims["azp"].(string)
		if azp != cfg.OidcClientID {
			return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token audience mismatch"}
		}
	}

	now := time.Now()

	// iat：必须存在；不能太老（30min）；不能超前太多（5min）。
	iat, ok := oidcEpochSeconds(claims["iat"])
	if !ok {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token issued-at is missing"}
	}
	if now.Sub(iat) > oidcLogoutTokenMaxAge {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is expired"}
	}
	if iat.Sub(now) > oidcLogoutClockSkew {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token issued-at is invalid"}
	}

	// jti：必须存在。
	jti, _ := claims["jti"].(string)
	if strings.TrimSpace(jti) == "" {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token jti is missing"}
	}

	// events：必须是对象，且含 backchannel-logout 事件。
	// 上游区分两种错法：claim **缺失** ⇒ "events claim is missing"；
	// claim 存在但不是 JSON 对象（解析抛错）⇒ "events claim is invalid"。
	rawEvents, hasEvents := claims["events"]
	if !hasEvents || rawEvents == nil {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token events claim is missing"}
	}
	events, ok := rawEvents.(map[string]any)
	if !ok {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token events claim is invalid"}
	}
	if _, ok := events[oidcBackchannelEvent]; !ok {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token events claim is missing"}
	}

	// 不允许带 nonce。
	if _, hasNonce := claims["nonce"]; hasNonce {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token must not contain a nonce claim"}
	}

	// exp：容差 5min（上游：exp <= now-300s 即过期）。
	if exp, ok := oidcEpochSeconds(claims["exp"]); ok {
		if !exp.After(now.Add(-oidcLogoutClockSkew)) {
			return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token is expired"}
		}
	}

	sub, _ := claims["sub"].(string)
	if strings.TrimSpace(sub) == "" {
		return nil, &oidcLogoutError{status: http.StatusBadRequest, message: "logout_token subject is missing"}
	}
	sid, _ := claims["sid"].(string)
	sid = strings.TrimSpace(sid)

	return &oidcLogoutToken{
		issuer:    iss,
		subject:   sub,
		sessionID: sid,
		tokenID:   jti,
	}, nil
}

// oidcLogoutRSHash 把 alg 映射到 RSA 校验用的哈希（上游只接受 RS256/384/512）。
func oidcLogoutRSHash(alg string) (crypto.Hash, bool) {
	switch alg {
	case "RS256":
		return crypto.SHA256, true
	case "RS384":
		return crypto.SHA384, true
	case "RS512":
		return crypto.SHA512, true
	default:
		return 0, false
	}
}

// oidcSessionSubjectRow 只读取当前会话表的索引字段。
type oidcSessionSubjectRow struct {
	ID     string  `gorm:"column:id"`
	UserID string  `gorm:"column:user_id"`
	IDPSub *string `gorm:"column:idp_sub"`
	IDPSid *string `gorm:"column:idp_sid"`
}

// oidcRevokeSessions 按 subject（可再按 sid）撤销会话，返回撤销条数。
//
// 会话匹配规则
//   - 传入 sid 时必须同时匹配 subject 和 sid；
//   - 每条会话：删库 + 拉黑 JWT + 记一条「会话被丢弃」审计事件。
func (s *Services) oidcRevokeSessions(token *oidcLogoutToken) int {
	rows := s.oidcSessionRowsBySubject(token.subject)
	matched := make([]oidcSessionSubjectRow, 0, len(rows))
	for i := range rows {
		sub, sid := s.oidcSessionSubjectOf(&rows[i])
		// MySQL may use a case-insensitive collation. OIDC subject IDs are exact.
		if sub != token.subject || (token.sessionID != "" && sid != token.sessionID) {
			continue
		}
		matched = append(matched, rows[i])
	}
	if len(matched) == 0 {
		return 0
	}

	expiresAt := time.Now().Add(time.Duration(s.oidcSessionTimeoutSeconds()*60+300) * time.Second)
	revoked := 0
	for i := range matched {
		row := &matched[i]
		if err := s.DB.Where("id = ?", row.ID).Delete(&db.TableOidcSession{}).Error; err != nil {
			logx.Warn("OIDC backchannel logout: 删除会话失败", "jti", row.ID, "err", err)
			continue
		}
		if err := s.DB.Create(&db.TableJwtBlacklist{
			JTI:       row.ID,
			UserID:    row.UserID,
			ExpiresAt: expiresAt,
		}).Error; err != nil {
			logx.Warn("OIDC backchannel logout: 写 JWT 黑名单失败", "jti", row.ID, "err", err)
		}
		s.oidcAuditSessionDropped(row.UserID, row.ID)
		revoked++
	}
	return revoked
}

// oidcSessionRowsBySubject 只按登录时持久化的身份标识查询。
func (s *Services) oidcSessionRowsBySubject(subject string) []oidcSessionSubjectRow {
	if subject == "" {
		return nil
	}
	var rows []oidcSessionSubjectRow
	if err := s.DB.Table("kb_u_oidc_session").
		Select("id", "user_id", "idp_sub", "idp_sid").
		Where("idp_sub = ?", subject).
		Find(&rows).Error; err != nil {
		logx.Warn("OIDC backchannel logout: 读会话行失败", "err", err)
		return nil
	}
	return rows
}

// oidcSessionSubjectOf 取会话行对应的 (sub, sid)。
func (s *Services) oidcSessionSubjectOf(row *oidcSessionSubjectRow) (string, string) {
	sub := ""
	sid := ""
	if row.IDPSub != nil {
		sub = strings.TrimSpace(*row.IDPSub)
	}
	if row.IDPSid != nil {
		sid = strings.TrimSpace(*row.IDPSid)
	}
	return sub, sid
}

// oidcAuditSessionDropped 记一条「OIDC 会话被丢弃」审计事件
// （对齐上游 OidcAuditService.recordSessionDropped）。
func (s *Services) oidcAuditSessionDropped(userID, jti string) {
	now := time.Now()
	status := 200
	duration := int64(0)
	e := &db.TableAuditEvent{
		ID:         fmtRandomToken(16),
		RequestID:  fmtRandomToken(16),
		AppName:    "kubuddy-server",
		HostName:   strPtr("oidc-backchannel-logout"),
		UserID:     strPtr(userID),
		UserSource: strPtr("oidc"),
		ScopeType:  strPtr("kubuddy"),
		APIGroup:   strPtr("auth.kubuddy.cn"),
		Resource:   strPtr("oidc-session"),
		Verb:       strPtr("delete"),
		RequestURI: strPtr(oidcBackchannelLogoutPath),
		Method:     strPtr("POST"),
		Instance:   strPtr(jti),
		Status:     &status,
		ReqTime:    &now,
		RespTime:   &now,
		Duration:   &duration,
		RespBody:   []byte("backchannel_logout"),
	}
	if err := s.auditInsert(e); err != nil {
		logx.Warn("OIDC backchannel logout: 写审计事件失败", "jti", jti, "err", err)
	}
}

// oidcSessionTimeoutSeconds 取会话超时（分钟），黑名单 TTL = 会话时长 + 300s。
func (s *Services) oidcSessionTimeoutSeconds() int64 {
	cfg := s.Conf.LoadConfigLogin()
	if cfg == nil || cfg.SessionTimeoutInMinutes <= 0 {
		return 30
	}
	return int64(cfg.SessionTimeoutInMinutes)
}

// oidcIssuerMatches 判断 issuer 是否匹配（对齐上游 OidcProviderConfig.matchesIssuer：
// 配置侧去掉尾斜杠后与 iss **逐字**比较，外部 issuer 也认）。
func oidcIssuerMatches(iss, internal, external string) bool {
	if iss == "" {
		return false
	}
	trim := func(v string) string { return strings.TrimSuffix(strings.TrimSpace(v), "/") }
	if trim(internal) != "" && iss == trim(internal) {
		return true
	}
	if trim(external) != "" && iss == trim(external) {
		return true
	}
	return false
}

// oidcAudienceList 把 aud claim 归一成字符串列表。
func oidcAudienceList(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// oidcEpochSeconds 把 epoch 秒 claim 读成时间。
func oidcEpochSeconds(v any) (time.Time, bool) {
	switch t := v.(type) {
	case float64:
		return time.Unix(int64(t), 0), true
	case int64:
		return time.Unix(t, 0), true
	case json.Number:
		n, err := t.Int64()
		if err != nil {
			return time.Time{}, false
		}
		return time.Unix(n, 0), true
	default:
		return time.Time{}, false
	}
}
