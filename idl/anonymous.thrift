// KuBuddy HTTP API — anonymous. Regenerate Go bindings with tools/gen.sh.

include "systemconfig.thrift"

// OidcBackchannelLogoutService.BackchannelLogoutResult
struct BackchannelLogoutResult {
  1: i32 revokedSessions,
}

// OidcLoginController.OidcLogoutResult
struct OidcLogoutResult {
  1: string jti,
  2: string idpLogoutUrl,
}

// AnonymousController.getConfigBranding
struct AnonymousController_getConfigBranding_req {
}

// AnonymousController.getLoginConfig
struct AnonymousController_getLoginConfig_req {
}

service AnonymousController {
  systemconfig.ConfigBranding AnonymousControllerGetConfigBranding(1: AnonymousController_getConfigBranding_req req) (api.get = "/api/anonymous.kubuddy.cn/v4/branding");
  map<string,string> AnonymousControllerGetLoginConfig(1: AnonymousController_getLoginConfig_req req) (api.get = "/api/anonymous.kubuddy.cn/v4/login-config");
}
