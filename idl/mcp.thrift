// KuBuddy HTTP API — mcp. Regenerate Go bindings with tools/gen.sh.

// cn.kubuddy.mcp.plan.ChangePlanController.ApproveRequest
struct ApproveRequest {
  1: list<string> stepIds,
}

// cn.kubuddy.mcp.plan.ChangePlanController.RejectRequest
struct RejectRequest {
  1: required string reason (api.constraint_minLength = "1"),
}

// ChangePlanController.listPlans
struct ChangePlanController_listPlans_req {
  1: string status (api.query = "status");
  2: string planId (api.query = "planId");
  3: string clientName (api.query = "clientName");
  4: string taskId (api.query = "taskId");
  5: string clusterId (api.query = "clusterId");
  6: string namespace (api.query = "namespace");
  7: string dangerLevel (api.query = "dangerLevel");
  8: string keyword (api.query = "keyword");
  9: i32 expiresWithinMinutes (api.query = "expiresWithinMinutes");
  10: i32 pageNum (api.query = "pageNum");
  11: i32 pageSize (api.query = "pageSize");
  12: string sortBy (api.query = "sortBy");
  13: string sortOrder (api.query = "sortOrder");
}

// ChangePlanController.taskSummary
struct ChangePlanController_taskSummary_req {
  1: string status (api.query = "status");
}

// ChangePlanController.getPlan
struct ChangePlanController_getPlan_req {
  1: string planId (api.path = "planId");
}

// ChangePlanController.approvePlan
struct ChangePlanController_approvePlan_req {
  1: string planId (api.path = "planId");
  2: list<string> stepIds (api.body = "stepIds");
}

// ChangePlanController.rejectPlan
struct ChangePlanController_rejectPlan_req {
  1: string planId (api.path = "planId");
  2: string reason (api.body = "reason");
}

// ChangePlanController.deletePlan
struct ChangePlanController_deletePlan_req {
  1: string planId (api.path = "planId");
}

// ChangePlanController.rollbackPlan
struct ChangePlanController_rollbackPlan_req {
  1: string planId (api.path = "planId");
}

service ChangePlanController {
  map<string,string> ChangePlanControllerListPlans(1: ChangePlanController_listPlans_req req) (api.get = "/api/mcp.kubuddy.cn/v4/change-plans");
  list<map<string,string>> ChangePlanControllerTaskSummary(1: ChangePlanController_taskSummary_req req) (api.get = "/api/mcp.kubuddy.cn/v4/change-plans/task-summary");
  map<string,string> ChangePlanControllerGetPlan(1: ChangePlanController_getPlan_req req) (api.get = "/api/mcp.kubuddy.cn/v4/change-plans/:planId");
  map<string,string> ChangePlanControllerApprovePlan(1: ChangePlanController_approvePlan_req req) (api.post = "/api/mcp.kubuddy.cn/v4/change-plans/:planId/approve");
  map<string,string> ChangePlanControllerRejectPlan(1: ChangePlanController_rejectPlan_req req) (api.post = "/api/mcp.kubuddy.cn/v4/change-plans/:planId/reject");
  map<string,string> ChangePlanControllerDeletePlan(1: ChangePlanController_deletePlan_req req) (api.delete = "/api/mcp.kubuddy.cn/v4/change-plans/:planId");
  map<string,string> ChangePlanControllerRollbackPlan(1: ChangePlanController_rollbackPlan_req req) (api.post = "/api/mcp.kubuddy.cn/v4/change-plans/:planId/rollback");
}

// McpResourceSubscriptionSseController.subscribeSse
struct McpResourceSubscriptionSseController_subscribeSse_req {
  1: string subscriptionId (api.path = "subscriptionId");
  2: string sessionId (api.query = "sessionId");
}

service McpResourceSubscriptionSseController {
  string McpResourceSubscriptionSseControllerSubscribeSse(1: McpResourceSubscriptionSseController_subscribeSse_req req) (api.get = "/mcp-subscriptions/:subscriptionId");
}
