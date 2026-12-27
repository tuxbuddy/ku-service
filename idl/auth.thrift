// KuBuddy HTTP API — auth. Regenerate Go bindings with tools/gen.sh.

include "model.thrift"

// cn.kubuddy.auth.AdminResetMfaRequest
struct AdminResetMfaRequest {
  1: required string reason (api.desc = "重置原因（必填，≤500 字符）", api.constraint_maxLength = "500", api.constraint_minLength = "0"),
  2: required bool issueRecoveryCodes (api.desc = "是否同时生成 10 个一次性紧急恢复码"),
}

// cn.kubuddy.auth.AdminResetMfaResult
struct AdminResetMfaResult {
  1: list<string> emergencyCodes (api.desc = "紧急恢复码列表（仅当 issueRecoveryCodes=true 时返回，明文一次性）"),
  2: i32 emergencyCodesCount (api.desc = "紧急恢复码数量"),
}

// cn.kubuddy.auth.mfa.MfaEnrollmentResponse
struct MfaEnrollmentResponse {
  1: string secret (api.desc = "16 字符 Base32 secret（不含 padding）"),
  2: string otpauthUri (api.desc = "otpauth:// URI（用于 Google Authenticator 等扫码）"),
  3: list<string> recoveryCodes (api.desc = "10 个 16 字符 Base32 恢复码（仅当启用恢复码时返回）"),
  4: i32 recoveryCodesRemaining (api.desc = "剩余恢复码数量"),
}

// cn.kubuddy.auth.mfa.MfaRecoveryCodesResponse
struct MfaRecoveryCodesResponse {
  1: list<string> recoveryCodes (api.desc = "10 个 16 字符 Base32 新恢复码"),
  2: i32 remaining (api.desc = "剩余恢复码数量"),
}

// cn.kubuddy.auth.mfa.RegenerateRecoveryCodesRequest
struct RegenerateRecoveryCodesRequest {
  1: required string authCode (api.desc = "6 位 TOTP 码或 16 字符现有恢复码", api.constraint_minLength = "1"),
}

// cn.kubuddy.auth.model.KubuddyAuthAccessRules
struct KubuddyAuthAccessRules {
  1: required string scopeType (api.desc = "授权作用域，取值说明：kubuddy - Kubuddy 级别，cluster - Kubernetes 集群级别，namespace - Kubernetes 名称空间级别", api.enum = "kubuddy|cluster|namespace"),
  2: string scopeCluster,
  3: string scopeClusterName,
  4: string scopeNamespace,
  5: required list<string> derivedFromGroup,
  6: required list<string> derivedFromRole,
  7: required list<KubuddyRoleSpecRule> rules,
}

// cn.kubuddy.auth.model.KubuddyAuthorityCatalogNode
struct KubuddyAuthorityCatalogNode {
  1: string key (api.desc = "节点唯一 key：分组节点为菜单 path；资源节点为 scopeType->apiGroup->resource"),
  2: string title (api.desc = "显示标题（中文）"),
  3: string titleEn (api.desc = "显示标题（英文）"),
  4: string icon (api.desc = "Element Plus 图标名"),
  5: string svgicon (api.desc = "自定义 SVG 图标名"),
  6: string scopeType (api.desc = "资源节点：作用域类型 kubuddy/cluster/namespace；分组节点为 null"),
  7: string apiGroup (api.desc = "资源节点：API group（core 组为 \"api\"）；分组节点为 null"),
  8: string resource (api.desc = "资源节点：资源名；分组节点为 null"),
  9: list<string> verbs (api.desc = "资源节点：可授权动词子集（list/get/create/update/delete 的子集，按此顺序）；分组节点为 null"),
  10: list<KubuddyAuthorityCatalogNode> children (api.desc = "子节点"),
} (api.desc = "角色授权业务视图目录节点")

// cn.kubuddy.auth.model.KubuddyAuthorityOption
struct KubuddyAuthorityOption {
  1: required string group,
  2: required string groupVersion,
  3: required list<KubuddyAuthorityOptionResource> resources,
}

// cn.kubuddy.auth.model.KubuddyAuthorityOptionResource
struct KubuddyAuthorityOptionResource {
  1: required string groupName,
  2: required string name,
  3: string singularName,
  4: bool namespaced,
  5: string kind,
  6: list<string> verbs,
  7: string storageVersionHash,
  8: list<string> shortNames,
  9: list<string> categories,
}

// cn.kubuddy.auth.model.KubuddyGroup
struct KubuddyGroup {
  1: required KubuddyGroupSpec spec,
  2: required KubuddyGroupStatus status,
  3: required model.KubuddyMetadata metadata,
  4: string apiVersion,
  5: string kind,
}

// cn.kubuddy.auth.model.KubuddyGroupRole
struct KubuddyGroupRole {
  1: string id,
  2: string kbGroupId,
  3: string kbRoleId,
  4: string scopeCluster,
  5: string scopeClusterName,
  6: string scopeNamespace,
  7: string createTime (api.format = "date-time"),
  8: string groupName,
  9: string groupStatus,
  10: string roleName,
  11: string scopeType (api.desc = "授权作用域，取值说明：kubuddy - Kubuddy 级别，cluster - Kubernetes 集群级别，namespace - Kubernetes 名称空间级别", api.enum = "kubuddy|cluster|namespace"),
  12: string roleRules,
}

// cn.kubuddy.auth.model.KubuddyGroupRoleCreate
struct KubuddyGroupRoleCreate {
  1: required string roleId,
  2: required string groupId,
  3: string scopeCluster,
  4: string scopeNamespace,
}

// cn.kubuddy.auth.model.KubuddyGroupSpec
struct KubuddyGroupSpec {
  1: string description (api.desc = "用户组描述信息，应该以描述性的文字说明该用户组包含的用户特点或者具备的权限范围"),
}

// cn.kubuddy.auth.model.KubuddyGroupStatus
struct KubuddyGroupStatus {
  1: required string status (api.desc = "用户分组状态： enabled - 已启用，disabled - 已禁用", api.enum = "enabled|disabled"),
}

// cn.kubuddy.auth.model.KubuddyLoginRequest
struct KubuddyLoginRequest {
  1: required string password (api.desc = "密码，不能为空，不能传递明文密码，必须为 base64 编码", api.constraint_minLength = "1"),
  2: required string username (api.desc = "用户名", api.constraint_minLength = "1"),
  3: string totpCode (api.desc = "TOTP 验证码（6 位数字），启用 MFA 时必填"),
  4: string userSource (api.desc = "用户库来源", api.enum = "dao|webhook", api.constraint_default = "dao"),
}

// cn.kubuddy.auth.model.KubuddyLoginResponse
struct KubuddyLoginResponse {
  1: required string accessToken,
  2: string tokenId (api.desc = "Kubuddy JWT 的 jti（= OIDC 会话表主键，M2 silent refresh 用）"),
  4: bool mfaBindRequired (api.desc = "是否强制绑定 MFA（true = 强制跳转到绑定页）"),
  5: i32 mfaRecoveryCodesRemaining (api.desc = "剩余恢复码数量"),
  6: bool mfaVerified (api.desc = "MFA 校验是否已通过（JWT claims 中写入）"),
}

// cn.kubuddy.auth.model.KubuddyOidcPrebindRequest
struct KubuddyOidcPrebindRequest {
  1: required string email (api.format = "email", api.desc = "用户 email，必须与 IdP 中该用户的 email claim 完全一致（含大小写归一后）。后端会自动 trim + lower-case 归一化。", api.constraint_example = "user@example.com", api.constraint_maxLength = "180", api.constraint_minLength = "0"),
  2: string fullName (api.desc = "可选显示名（fullName），仅用于 Kubuddy 用户列表展示。用户首次 OIDC 登录后会被 IdP claims 中的 name 字段覆盖。", api.constraint_example = "Alice Wang", api.constraint_maxLength = "120", api.constraint_minLength = "0"),
} (api.desc = "预创建 OIDC 占位用户请求体。admin 在 OIDC 用户首次登录前录入与 IdP email claim 一致的 email，Kubuddy 在 kb_u_user 提前创建占位行（source='oidc', username=NULL, status='enabled'）。用户首次 OIDC 登录后由 OidcUserProvisioningService 按 email 合并规则命中占位行，KbUid 不变，已绑定的 kb_u_user_group 关系无缝生效。")

// cn.kubuddy.auth.model.KubuddyRole
struct KubuddyRole {
  1: required KubuddyRoleSpec spec,
  2: required model.KubuddyStatusString status,
  3: required model.KubuddyMetadata metadata,
  4: string apiVersion,
  5: string kind,
}

// cn.kubuddy.auth.model.KubuddyRoleSpec
struct KubuddyRoleSpec {
  1: required string description,
  2: required string scopeType (api.desc = "授权作用域，取值说明：kubuddy - Kubuddy 级别，cluster - Kubernetes 集群级别，namespace - Kubernetes 名称空间级别", api.enum = "kubuddy|cluster|namespace"),
  3: required list<KubuddyRoleSpecRule> rules,
}

// cn.kubuddy.auth.model.KubuddyRoleSpecRule
struct KubuddyRoleSpecRule {
  1: required string apiGroup,
  2: required string resource,
  3: required list<string> verbs,
}

// cn.kubuddy.auth.model.KubuddyTodo
struct KubuddyTodo {
  1: string type (api.desc = "待办任务类型： modifyPassword - 修改密码, bindMfa - 绑定 MFA, configBackup - 执行配置备份, syncDegraded - 受限同步, syncFailed - 同步失败", api.enum = "modifyPassword|bindMfa|configBackup|syncDegraded|syncFailed"),
  2: string description,
  3: bool actionable,
  4: string actionPath,
}

// cn.kubuddy.auth.model.KubuddyUser
struct KubuddyUser {
  1: required KubuddyUserSpec spec,
  2: required KubuddyUserStatus status,
  3: required model.KubuddyMetadata metadata,
  4: string apiVersion,
  5: string kind,
}

// cn.kubuddy.auth.model.KubuddyUserAccessStateDetail
struct KubuddyUserAccessStateDetail {
  1: string expiredAt (api.format = "date-time"),
  2: string passwordExpiredAt (api.format = "date-time"),
  3: string lockUntil (api.format = "date-time"),
  4: i32 failedAttempts,
  5: i32 maxAttempts,
}

// cn.kubuddy.auth.model.KubuddyUserGroup
struct KubuddyUserGroup {
  1: required string id,
  2: required string kbUserSource (api.desc = "* dao - 内建用户库 * webhook - Webhook 用户库 * oidc - OIDC SSO 用户库", api.enum = "dao|webhook|oidc"),
  3: required string kbUserId,
  4: required string kbGroupId,
  5: required string status (api.enum = "enabled|disabled"),
  6: required string createTime (api.format = "date-time"),
  7: required string updateTime (api.format = "date-time"),
  8: required string expiryDate (api.format = "date-time"),
  9: i64 resourceVersion,
  10: required string username,
  11: string userFullName,
  12: string userEmail,
  13: required string groupName,
  14: required string userStatus (api.enum = "enabled|disabled"),
  15: required string groupStatus (api.desc = "用户分组状态： enabled - 已启用，disabled - 已禁用", api.enum = "enabled|disabled"),
}

// cn.kubuddy.auth.model.KubuddyUserGroupCreate
struct KubuddyUserGroupCreate {
  1: required string userSource (api.desc = "* dao - 内建用户库 * webhook - Webhook 用户库 * oidc - OIDC SSO 用户库", api.enum = "dao|webhook|oidc"),
  2: required string userId,
  3: required string groupId,
  4: required string expiryDate (api.format = "date-time"),
}

// cn.kubuddy.auth.model.KubuddyUserSpec
struct KubuddyUserSpec {
  1: required string fullName,
  2: required string email,
  3: string password,
  4: required string source (api.desc = "* dao - 内建用户库 * webhook - Webhook 用户库 * oidc - OIDC SSO 用户库", api.enum = "dao|webhook|oidc"),
  5: required string userExpiryDate (api.format = "date-time"),
  6: string terminalTheme,
}

// cn.kubuddy.auth.model.KubuddyUserStatus
struct KubuddyUserStatus {
  1: required string status (api.enum = "enabled|disabled"),
  2: list<string> externalGroups,
  3: string passwordExpiryDate (api.format = "date-time"),
  4: i32 passwordTryCount,
  5: bool accountLocked,
  6: string passwordTryTime (api.format = "date-time"),
  7: string lastLoginTime (api.format = "date-time"),
  8: string lastLoginIp,
  9: bool mfaEnabled,
  10: string mfaBoundAt,
  11: i32 mfaRecoveryCodesRemaining,
  12: i32 mfaEmergencyCodesRemaining,
  13: string accessState (api.enum = "enabled|disabled|expired|locked|passwordExpired"),
  14: KubuddyUserAccessStateDetail accessStateDetail,
}

// KubuddyPage<KubuddyGroup> 具体化
struct KubuddyPage_KubuddyGroup {
  1: list<KubuddyGroup> list,
  2: i64 pageNum,
  3: i64 pageSize,
  4: i64 total,
}

// KubuddyPage<KubuddyGroupRole> 具体化
struct KubuddyPage_KubuddyGroupRole {
  1: list<KubuddyGroupRole> list,
  2: i64 pageNum,
  3: i64 pageSize,
  4: i64 total,
}

// KubuddyPage<KubuddyRole> 具体化
struct KubuddyPage_KubuddyRole {
  1: list<KubuddyRole> list,
  2: i64 pageNum,
  3: i64 pageSize,
  4: i64 total,
}

// KubuddyPage<KubuddyUser> 具体化
struct KubuddyPage_KubuddyUser {
  1: list<KubuddyUser> list,
  2: i64 pageNum,
  3: i64 pageSize,
  4: i64 total,
}

// KubuddyPage<KubuddyUserGroup> 具体化
struct KubuddyPage_KubuddyUserGroup {
  1: list<KubuddyUserGroup> list,
  2: i64 pageNum,
  3: i64 pageSize,
  4: i64 total,
}

// AuthorityOptionController.getAuthorityOptions
struct AuthorityOptionController_getAuthorityOptions_req {
  1: string type (api.query = "type");
  2: list<string> clusterIds (api.query = "clusterIds");
  3: bool hideItemsForAllUser (api.query = "hideItemsForAllUser");
}

// AuthorityOptionController.getAuthorityCatalog
struct AuthorityOptionController_getAuthorityCatalog_req {
  1: string type (api.query = "type");
  2: list<string> clusterIds (api.query = "clusterIds");
  3: bool hideItemsForAllUser (api.query = "hideItemsForAllUser");
}

service AuthorityOptionController {
  list<KubuddyAuthorityOption> AuthorityOptionControllerGetAuthorityOptions(1: AuthorityOptionController_getAuthorityOptions_req req) (api.get = "/api/auth.kubuddy.cn/v4/authority-option");
  list<KubuddyAuthorityCatalogNode> AuthorityOptionControllerGetAuthorityCatalog(1: AuthorityOptionController_getAuthorityCatalog_req req) (api.get = "/api/auth.kubuddy.cn/v4/authority-option/catalog");
}

// GroupController.createGroup
struct GroupController_createGroup_req {
  1: model.KubuddyMetadata metadata (api.body = "metadata");
  2: KubuddyGroupSpec spec (api.body = "spec");
  3: KubuddyGroupStatus status (api.body = "status");
  4: string apiVersion (api.body = "apiVersion");
  5: string kind (api.body = "kind");
}

// GroupController.listGroup
struct GroupController_listGroup_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: string uid (api.query = "uid");
  4: string name (api.query = "name");
  5: string status (api.query = "status");
  6: string excludeUser (api.query = "excludeUser");
  7: string excludeRole (api.query = "excludeRole");
  8: string startTime (api.query = "startTime");
  9: string endTime (api.query = "endTime");
  10: string sortBy (api.query = "sortBy");
  11: string sortOrder (api.query = "sortOrder");
}

// GroupController.getGroupByUid
struct GroupController_getGroupByUid_req {
  1: string uid (api.path = "uid");
}

// GroupController.updateGroup
struct GroupController_updateGroup_req {
  1: string uid (api.path = "uid");
  2: model.KubuddyMetadata metadata (api.body = "metadata");
  3: KubuddyGroupSpec spec (api.body = "spec");
  4: KubuddyGroupStatus status (api.body = "status");
  5: string apiVersion (api.body = "apiVersion");
  6: string kind (api.body = "kind");
}

// GroupController.reviewGroupAccessRule
struct GroupController_reviewGroupAccessRule_req {
  1: string uid (api.path = "uid");
}

// GroupController.deleteGroupByUid
struct GroupController_deleteGroupByUid_req {
  1: list<string> uid (api.query = "uid");
}

service GroupController {
  string GroupControllerCreateGroup(1: GroupController_createGroup_req req) (api.post = "/api/auth.kubuddy.cn/v4/group");
  KubuddyPage_KubuddyGroup GroupControllerListGroup(1: GroupController_listGroup_req req) (api.get = "/api/auth.kubuddy.cn/v4/group");
  KubuddyGroup GroupControllerGetGroupByUid(1: GroupController_getGroupByUid_req req) (api.get = "/api/auth.kubuddy.cn/v4/group/:uid");
  string GroupControllerUpdateGroup(1: GroupController_updateGroup_req req) (api.put = "/api/auth.kubuddy.cn/v4/group/:uid");
  list<KubuddyAuthAccessRules> GroupControllerReviewGroupAccessRule(1: GroupController_reviewGroupAccessRule_req req) (api.get = "/api/auth.kubuddy.cn/v4/group/:uid/review-access-rule");
  i32 GroupControllerDeleteGroupByUid(1: GroupController_deleteGroupByUid_req req) (api.delete = "/api/auth.kubuddy.cn/v4/group");
}

// GroupRoleController.createGroupRole
struct GroupRoleController_createGroupRole_req {
  1: list<KubuddyGroupRoleCreate> body (api.body = "body");
}

// GroupRoleController.listGroupRole
struct GroupRoleController_listGroupRole_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: string groupUid (api.query = "groupUid");
  4: string roleUid (api.query = "roleUid");
  5: string groupStatus (api.query = "groupStatus");
  6: string sortBy (api.query = "sortBy");
  7: string sortOrder (api.query = "sortOrder");
}

// GroupRoleController.deleteGroupRoleByUid
struct GroupRoleController_deleteGroupRoleByUid_req {
  1: list<string> uid (api.query = "uid");
}

service GroupRoleController {
  i32 GroupRoleControllerCreateGroupRole(1: GroupRoleController_createGroupRole_req req) (api.post = "/api/auth.kubuddy.cn/v4/group-role");
  KubuddyPage_KubuddyGroupRole GroupRoleControllerListGroupRole(1: GroupRoleController_listGroupRole_req req) (api.get = "/api/auth.kubuddy.cn/v4/group-role");
  i32 GroupRoleControllerDeleteGroupRoleByUid(1: GroupRoleController_deleteGroupRoleByUid_req req) (api.delete = "/api/auth.kubuddy.cn/v4/group-role");
}

// OidcBackchannelLogoutController.backchannelLogout
struct OidcBackchannelLogoutController_backchannelLogout_req {
  1: string logoutToken (api.query = "logout_token");
}

service OidcBackchannelLogoutController {
  string OidcBackchannelLogoutControllerBackchannelLogout(1: OidcBackchannelLogoutController_backchannelLogout_req req) (api.post = "/api/anonymous.kubuddy.cn/v4/oidc/backchannel-logout");
}

// OidcLoginController.loginStart
struct OidcLoginController_loginStart_req {
  1: string originParam (api.query = "origin");
  2: bool requireMfa (api.query = "requireMfa");
}

// OidcLoginController.callback
struct OidcLoginController_callback_req {
  1: string code (api.query = "code");
  2: string state (api.query = "state");
  3: string error (api.query = "error");
}

// OidcLoginController.finish
struct OidcLoginController_finish_req {
  1: string code (api.query = "code");
  2: string state (api.query = "state");
}

service OidcLoginController {
  string OidcLoginControllerLoginStart(1: OidcLoginController_loginStart_req req) (api.get = "/api/anonymous.kubuddy.cn/v4/oidc/login-start");
  string OidcLoginControllerCallback(1: OidcLoginController_callback_req req) (api.get = "/api/anonymous.kubuddy.cn/v4/oidc/callback");
  KubuddyLoginResponse OidcLoginControllerFinish(1: OidcLoginController_finish_req req) (api.post = "/api/anonymous.kubuddy.cn/v4/oidc/finish");
}

// OidcSilentRefreshController.silentRefresh
struct OidcSilentRefreshController_silentRefresh_req {
}

// OidcSilentRefreshController.logout
struct OidcSilentRefreshController_logout_req {
}

service OidcSilentRefreshController {
  KubuddyLoginResponse OidcSilentRefreshControllerSilentRefresh(1: OidcSilentRefreshController_silentRefresh_req req) (api.post = "/api/auth.kubuddy.cn/v4/oidc/silent-refresh");
  string OidcSilentRefreshControllerLogout(1: OidcSilentRefreshController_logout_req req) (api.post = "/api/auth.kubuddy.cn/v4/oidc/logout");
}

// RoleController.createRole
struct RoleController_createRole_req {
  1: model.KubuddyMetadata metadata (api.body = "metadata");
  2: KubuddyRoleSpec spec (api.body = "spec");
  3: model.KubuddyStatusString status (api.body = "status");
  4: string apiVersion (api.body = "apiVersion");
  5: string kind (api.body = "kind");
}

// RoleController.listRole
struct RoleController_listRole_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: string uid (api.query = "uid");
  4: string name (api.query = "name");
  5: string excludeGroup (api.query = "excludeGroup");
  6: string scopeType (api.query = "scopeType");
  7: string startTime (api.query = "startTime");
  8: string endTime (api.query = "endTime");
  9: string sortBy (api.query = "sortBy");
  10: string sortOrder (api.query = "sortOrder");
}

// RoleController.getRoleByUid
struct RoleController_getRoleByUid_req {
  1: string uid (api.path = "uid");
}

// RoleController.deleteRoleByUid
struct RoleController_deleteRoleByUid_req {
  1: list<string> uid (api.query = "uid");
}

// RoleController.updateRole
struct RoleController_updateRole_req {
  1: string uid (api.path = "uid");
  2: model.KubuddyMetadata metadata (api.body = "metadata");
  3: KubuddyRoleSpec spec (api.body = "spec");
  4: model.KubuddyStatusString status (api.body = "status");
  5: string apiVersion (api.body = "apiVersion");
  6: string kind (api.body = "kind");
}

service RoleController {
  string RoleControllerCreateRole(1: RoleController_createRole_req req) (api.post = "/api/auth.kubuddy.cn/v4/role");
  KubuddyPage_KubuddyRole RoleControllerListRole(1: RoleController_listRole_req req) (api.get = "/api/auth.kubuddy.cn/v4/role");
  KubuddyRole RoleControllerGetRoleByUid(1: RoleController_getRoleByUid_req req) (api.get = "/api/auth.kubuddy.cn/v4/role/:uid");
  i32 RoleControllerDeleteRoleByUid(1: RoleController_deleteRoleByUid_req req) (api.delete = "/api/auth.kubuddy.cn/v4/role");
  string RoleControllerUpdateRole(1: RoleController_updateRole_req req) (api.put = "/api/auth.kubuddy.cn/v4/role/:uid");
}

// UserController.resetMfa
struct UserController_resetMfa_req {
  1: string uid (api.path = "uid");
  2: string reason (api.body = "reason");
  3: bool issueRecoveryCodes (api.body = "issueRecoveryCodes");
}

// UserController.createUser
struct UserController_createUser_req {
  1: model.KubuddyMetadata metadata (api.body = "metadata");
  2: KubuddyUserSpec spec (api.body = "spec");
  3: KubuddyUserStatus status (api.body = "status");
  4: string apiVersion (api.body = "apiVersion");
  5: string kind (api.body = "kind");
}

// UserController.prebindOidcUser
struct UserController_prebindOidcUser_req {
  1: string email (api.body = "email");
  2: string fullName (api.body = "fullName");
}

// UserController.listUser
struct UserController_listUser_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: string source (api.query = "source");
  4: string uid (api.query = "uid");
  5: string name (api.query = "name");
  6: string excludeGroup (api.query = "excludeGroup");
  7: string status (api.query = "status");
  8: string startTime (api.query = "startTime");
  9: string endTime (api.query = "endTime");
  10: string accessState (api.query = "accessState");
  11: string sortBy (api.query = "sortBy");
  12: string sortOrder (api.query = "sortOrder");
}

// UserController.getUserByUid
struct UserController_getUserByUid_req {
  1: string uid (api.path = "uid");
  2: string source (api.query = "source");
}

// UserController.updateUser
struct UserController_updateUser_req {
  1: string uid (api.path = "uid");
  2: model.KubuddyMetadata metadata (api.body = "metadata");
  3: KubuddyUserSpec spec (api.body = "spec");
  4: KubuddyUserStatus status (api.body = "status");
  5: string apiVersion (api.body = "apiVersion");
  6: string kind (api.body = "kind");
}

// UserController.unlock
struct UserController_unlock_req {
  1: string uid (api.path = "uid");
}

// UserController.resetUserPassword
struct UserController_resetUserPassword_req {
  1: string uid (api.path = "uid");
  2: string password (api.body = "password");
}

// UserController.deleteUserByUid
struct UserController_deleteUserByUid_req {
  1: list<string> uid (api.query = "uid");
}

// UserController.reviewUserAccessRule
struct UserController_reviewUserAccessRule_req {
  1: string uid (api.path = "uid");
  2: string userSource (api.query = "userSource");
}

service UserController {
  AdminResetMfaResult UserControllerResetMfa(1: UserController_resetMfa_req req) (api.post = "/api/auth.kubuddy.cn/v4/users/:uid/reset-mfa");
  string UserControllerCreateUser(1: UserController_createUser_req req) (api.post = "/api/auth.kubuddy.cn/v4/users");
  KubuddyUser UserControllerPrebindOidcUser(1: UserController_prebindOidcUser_req req) (api.post = "/api/auth.kubuddy.cn/v4/users/prebind-oidc");
  KubuddyPage_KubuddyUser UserControllerListUser(1: UserController_listUser_req req) (api.get = "/api/auth.kubuddy.cn/v4/users");
  KubuddyUser UserControllerGetUserByUid(1: UserController_getUserByUid_req req) (api.get = "/api/auth.kubuddy.cn/v4/users/:uid");
  string UserControllerUpdateUser(1: UserController_updateUser_req req) (api.put = "/api/auth.kubuddy.cn/v4/users/:uid");
  string UserControllerUnlock(1: UserController_unlock_req req) (api.post = "/api/auth.kubuddy.cn/v4/users/:uid/unlock");
  string UserControllerResetUserPassword(1: UserController_resetUserPassword_req req) (api.post = "/api/auth.kubuddy.cn/v4/users/:uid/reset-password");
  i32 UserControllerDeleteUserByUid(1: UserController_deleteUserByUid_req req) (api.delete = "/api/auth.kubuddy.cn/v4/users");
  list<KubuddyAuthAccessRules> UserControllerReviewUserAccessRule(1: UserController_reviewUserAccessRule_req req) (api.get = "/api/auth.kubuddy.cn/v4/users/:uid/review-access-rule");
}

// UserGroupController.createUserGroup
struct UserGroupController_createUserGroup_req {
  1: list<KubuddyUserGroupCreate> body (api.body = "body");
}

// UserGroupController.listUserGroup
struct UserGroupController_listUserGroup_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: string groupUid (api.query = "groupUid");
  4: string userUid (api.query = "userUid");
  5: string status (api.query = "status");
  6: string userStatus (api.query = "userStatus");
  7: string groupStatus (api.query = "groupStatus");
  8: string expiryStartDate (api.query = "expiryStartDate");
  9: string expiryEndDate (api.query = "expiryEndDate");
  10: string sortBy (api.query = "sortBy");
  11: string sortOrder (api.query = "sortOrder");
}

// UserGroupController.updateUserGroup
struct UserGroupController_updateUserGroup_req {
  1: string uid (api.path = "uid");
  2: string id (api.body = "id");
  3: string kbUserSource (api.body = "kbUserSource");
  4: string kbUserId (api.body = "kbUserId");
  5: string kbGroupId (api.body = "kbGroupId");
  6: string status (api.body = "status");
  7: string createTime (api.body = "createTime");
  8: string updateTime (api.body = "updateTime");
  9: string expiryDate (api.body = "expiryDate");
  10: i64 resourceVersion (api.body = "resourceVersion");
  11: string username (api.body = "username");
  12: string userFullName (api.body = "userFullName");
  13: string userEmail (api.body = "userEmail");
  14: string groupName (api.body = "groupName");
  15: string userStatus (api.body = "userStatus");
  16: string groupStatus (api.body = "groupStatus");
}

// UserGroupController.deleteUserGroupByUid
struct UserGroupController_deleteUserGroupByUid_req {
  1: list<string> uid (api.query = "uid");
}

service UserGroupController {
  i32 UserGroupControllerCreateUserGroup(1: UserGroupController_createUserGroup_req req) (api.post = "/api/auth.kubuddy.cn/v4/user-group");
  KubuddyPage_KubuddyUserGroup UserGroupControllerListUserGroup(1: UserGroupController_listUserGroup_req req) (api.get = "/api/auth.kubuddy.cn/v4/user-group");
  i32 UserGroupControllerUpdateUserGroup(1: UserGroupController_updateUserGroup_req req) (api.put = "/api/auth.kubuddy.cn/v4/user-group/:uid");
  i32 UserGroupControllerDeleteUserGroupByUid(1: UserGroupController_deleteUserGroupByUid_req req) (api.delete = "/api/auth.kubuddy.cn/v4/user-group");
}
