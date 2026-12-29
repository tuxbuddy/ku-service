package service

import (
	"context"
	"net/http"
	"sync"

	"github.com/cloudwego/hertz/pkg/app"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/middleware"
	"github.com/tuxbuddy/kubuddy-service/pkg/orderedmap"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
)

// global 保存进程内的服务集合。
//
// 单实例部署（Kubuddy 本身是单实例形态，kb_instance_runtime 表做多实例检测），
// 因此用进程级单例最简单；handler 通过 Current() 取用。
var (
	globalMu sync.RWMutex
	global   *Services
)

// SetGlobal 设置进程级服务集合。
func SetGlobal(s *Services) {
	globalMu.Lock()
	defer globalMu.Unlock()
	global = s
	if s == nil {
		// Never keep a method value bound to a nil Services receiver.
		middleware.SetAuthTimeHooks(nil, nil)
		return
	}
	// 注册 Kb-Auth-Time 入站校验与响应签名（pkg/middleware 不能反向依赖
	// biz/service ⇒ 经回调注入；main.go 启动时已有本调用点，不新增装配）。
	middleware.SetAuthTimeHooks(s.ValidateAuthTime, s.SignAuthTime)
}

// Current 返回进程级服务集合。
func Current() *Services {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return global
}

// init 注册全部已实现的路由。
//
// key 必须是 "<Controller>.<原 Java 方法名>"，与 tools/patch_handlers.py
// 从 idl/routes.meta.json 生成的 key 完全一致。
func init() {
	Register("LoginController.login", func(ctx context.Context, c *app.RequestContext, req any) {
		Current().login(ctx, c, req)
	})
	Register("LoginController.loginRefreshToken", func(ctx context.Context, c *app.RequestContext, req any) {
		Current().loginRefreshToken(ctx, c)
	})
	Register("LoginController.logout", func(ctx context.Context, c *app.RequestContext, req any) {
		Current().logout(ctx, c)
	})
	Register("ClusterController.listClusters", func(ctx context.Context, c *app.RequestContext, req any) {
		Current().listClusters(ctx, c, req)
	})
	Register("ClusterController.importCluster", func(ctx context.Context, c *app.RequestContext, req any) {
		Current().importCluster(ctx, c)
	})
}

// loginRefreshToken 实现 POST /api/login.kubuddy.cn/v4/login-refresh-token。
//
// 对齐 LoginService.loginRefreshToken:257-304：
//   - 未认证 ⇒ 403 "Not Authorized"（Controller 层护栏；实际被中间件先拦）
//   - 用户不存在 ⇒ 401 "UserNotFound"；JWT source ≠ DB source ⇒ 401 "SourceMismatch"
//   - **复用当前 jti**（id(tokenId)）且 claims **不带 mfaVerified**（刷新即降级）
//   - 响应只有 accessToken/tokenId/mfaRecoveryCodesRemaining(0)（int 原语恒序列化）
func (s *Services) loginRefreshToken(ctx context.Context, c *app.RequestContext) {
	u := auth.FromContext(ctx)
	if u == nil {
		response.Fail(c, http.StatusForbidden, "Not Authorized")
		return
	}
	var user db.TableUser
	if err := s.DB.Where("id = ?", u.ID).First(&user).Error; err != nil {
		response.Fail(c, http.StatusUnauthorized, "UserNotFound")
		return
	}
	jwtSource := u.Source
	if jwtSource == "" {
		jwtSource = "dao"
	}
	dbSource := "dao"
	if user.Source != "" {
		dbSource = user.Source
	}
	if jwtSource != dbSource {
		response.Fail(c, http.StatusUnauthorized, "SourceMismatch")
		return
	}
	policy := s.Conf.LoadConfigLogin()
	// mfaVerified=false：原版刷新签发的 claims 不含 mfaVerified ⇒ 新令牌降级
	token, err := s.issueToken(u.ID, u.Username, dbSource, u.TokenID, false, policy)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "签发令牌失败")
		return
	}
	response.OK(c, orderedmap.New().
		Put("accessToken", token).
		Put("tokenId", u.TokenID).
		Put("mfaRecoveryCodesRemaining", int32(0)))
}

// logout revokes only the authenticated session. An OIDC provider logout may
// already have removed the refresh session, so deletion is idempotent.
func (s *Services) logout(ctx context.Context, c *app.RequestContext) {
	u := auth.FromContext(ctx)
	raw, _ := c.Get("kb-jwt-claims")
	claims, _ := raw.(*auth.Claims)
	if u == nil || u.ID == "" || u.TokenID == "" || claims == nil ||
		claims.ID != u.TokenID || claims.Subject != u.ID || claims.ExpiresAt == nil {
		response.Fail(c, http.StatusUnauthorized, "需要有效的登录会话")
		return
	}
	entry := db.TableJwtBlacklist{JTI: u.TokenID, UserID: u.ID, ExpiresAt: claims.ExpiresAt.Time}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry).Error; err != nil {
			return err
		}
		if u.Source == auth.SourceOIDC {
			return tx.Where("id = ? AND user_id = ?", u.TokenID, u.ID).Delete(&db.TableOidcSession{}).Error
		}
		return nil
	})
	if err != nil {
		response.Fail(c, http.StatusServiceUnavailable, "无法撤销会话")
		return
	}
	response.EmptyOK(c, "", false, response.ModeChunked)
}
