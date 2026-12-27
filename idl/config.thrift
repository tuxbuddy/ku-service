// KuBuddy HTTP API — config. Regenerate Go bindings with tools/gen.sh.

// SpaController.redirect
struct SpaController_redirect_req {
  1: string path (api.path = "path");
}

// SpaController.redirectAuditEvent
struct SpaController_redirectAuditEvent_req {
}

// SpaController.redirectHelm
struct SpaController_redirectHelm_req {
}

service SpaController {
  string SpaControllerRedirect(1: SpaController_redirect_req req) (api.get = "/*path");
  string SpaControllerRedirectAuditEvent(1: SpaController_redirectAuditEvent_req req) (api.get = "/audit/event");
  string SpaControllerRedirectHelm(1: SpaController_redirectHelm_req req) (api.get = "/helm/*path");
}
