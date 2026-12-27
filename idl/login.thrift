// KuBuddy HTTP API — login. Regenerate Go bindings with tools/gen.sh.

include "auth.thrift"
include "backup.thrift"
include "model.thrift"
include "systemconfig.thrift"

// cn.kubuddy.login.KubuddyMenu
struct KubuddyMenu {
  1: required list<KubuddyMenuItem> menus (api.desc = "当前用户的菜单条目"),
  2: required list<auth.KubuddyAuthAccessRules> accessRules (api.desc = "当前用户的授权规则，客户端使用此规则进行按钮授权"),
  3: required string authTimeAndSign (api.desc = "当前用户在服务器端缓存的授权信息的创建时间，后续请求均应该在 Kb-Auth-Time 请求头中添加此参数（参数格式为： 2024-02-14T09:30:08.000+08:00#{signData}#{hash}），以便在集群环境下，用户始终可以以最新的授权信息进行接口调用。"),
  4: required KubuddyGlobalSettings globalSettings (api.desc = "前端相关的系统设置"),
  5: required string extraData (api.desc = "附属信息"),
}

// cn.kubuddy.login.KubuddyMenu.KubuddyGlobalSettings
struct KubuddyGlobalSettings {
  1: bool enableUserRepositoryWebhook,
  2: bool enableMfa,
  3: bool mfaBindRequired,
  4: bool enableOidc,
}

// cn.kubuddy.login.KubuddyMenu.KubuddyMenuAuth
struct KubuddyMenuAuth {
  1: required string scopeType (api.desc = "授权作用域，取值说明：kubuddy - Kubuddy 级别，cluster - Kubernetes 集群级别，namespace - Kubernetes 名称空间级别", api.enum = "kubuddy|cluster|namespace"),
  2: string apiGroup,
  3: string resource,
  4: string verb (api.enum = "create|delete|get|list|patch|update|deletecollection|watch|install|upgrade|rollback|uninstall"),
}

// cn.kubuddy.login.KubuddyMenu.KubuddyMenuItem
struct KubuddyMenuItem {
  1: required string path,
  2: required string name,
  3: string component,
  4: string redirect,
  5: KubuddyMenuAuth auth,
  6: required KubuddyMenuMetaProps meta,
  7: list<KubuddyMenuItem> children,
}

// cn.kubuddy.login.KubuddyMenu.KubuddyMenuMetaProps
struct KubuddyMenuMetaProps {
  1: string icon,
  2: string svgicon,
  3: required string title,
  4: string titleEn,
  5: string activeMenu,
  6: string isLink,
  7: required bool isHide,
  8: required bool isFull,
  9: required bool isAffix,
  10: required bool isKeepAlive,
  11: required bool hasDetailsPage,
  12: required bool hasEditPage,
  13: required bool canCreateFromForm,
  14: required bool canCreateFromYaml,
  15: bool disableable,
  16: i32 level,
  17: string scope,
}

// cn.kubuddy.login.LoginControllerMfa.MfaEnrollRequest
struct MfaEnrollRequest {
  1: required string totpCode (api.constraint_minLength = "1"),
  2: string currentPassword,
}

// cn.kubuddy.login.LoginControllerMfa.MfaUnbindRequest
struct MfaUnbindRequest {
  1: required string currentPassword (api.constraint_minLength = "1"),
}

// cn.kubuddy.login.model.KubuddySyncFailedTodoStatus
struct KubuddySyncFailedTodoStatus {
  1: bool enabled (api.desc = "是否启用「同步失败」待办（配置 syncFailedTodoEnabled）"),
  2: string mutedUntil (api.format = "date-time", api.desc = "当前用户的静音截止时间；未静音时为 null"),
  3: bool muted (api.desc = "当前是否处于静音期内"),
  4: i32 failingResourceCount (api.desc = "当前用户可见的同步失败资源数（已过平台自愈窗口、不含受限同步）"),
  5: bool todoVisible (api.desc = "此刻是否会产出「同步失败」待办（enabled && !muted && count > 0）"),
}

// cn.kubuddy.login.model.KubuddyUserKeySecret
struct KubuddyUserKeySecret {
  1: required KubuddyUserKeySecretSpec spec,
  2: required KubuddyUserKeySecretStatus status,
  3: required model.KubuddyMetadata metadata,
  4: required string apiVersion,
  5: required string kind,
}

// cn.kubuddy.login.model.KubuddyUserKeySecretSpec
struct KubuddyUserKeySecretSpec {
  1: required string userId (api.constraint_minLength = "1"),
  2: string key,
  3: string secret,
  4: required string description (api.constraint_minLength = "1"),
  5: required string expiryDate (api.format = "date-time"),
}

// cn.kubuddy.login.model.KubuddyUserKeySecretStatus
struct KubuddyUserKeySecretStatus {
  1: required string status (api.enum = "expired|active|disabled"),
}

// KubuddyPage<KubuddyUserKeySecret> 具体化
struct KubuddyPage_KubuddyUserKeySecret {
  1: list<KubuddyUserKeySecret> list,
  2: i64 pageNum,
  3: i64 pageSize,
  4: i64 total,
}

// LoginController.login
struct LoginController_login_req {
  1: string password (api.body = "password");
  2: string username (api.body = "username");
  3: string totpCode (api.body = "totpCode");
  4: string userSource (api.body = "userSource");
}

// LoginController.loginRefreshToken
struct LoginController_loginRefreshToken_req {
}

// LoginController.logout
struct LoginController_logout_req {
}

// LoginController.getAuthorizedMenuList
struct LoginController_getAuthorizedMenuList_req {
}

// LoginController.getPasswordPolicy
struct LoginController_getPasswordPolicy_req {
}

// LoginController.updateUserPassword
struct LoginController_updateUserPassword_req {
  1: string password (api.body = "password");
}

// LoginController.updateUserProfile
struct LoginController_updateUserProfile_req {
  1: model.KubuddyMetadata metadata (api.body = "metadata");
  2: auth.KubuddyUserSpec spec (api.body = "spec");
  3: auth.KubuddyUserStatus status (api.body = "status");
  4: string apiVersion (api.body = "apiVersion");
  5: string kind (api.body = "kind");
}

// LoginController.getLoginUserProfile
struct LoginController_getLoginUserProfile_req {
}

// LoginController.listLoginUserUserGroup
struct LoginController_listLoginUserUserGroup_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: string status (api.query = "status");
  4: string groupStatus (api.query = "groupStatus");
  5: string expiryStartDate (api.query = "expiryStartDate");
  6: string expiryEndDate (api.query = "expiryEndDate");
  7: string sortBy (api.query = "sortBy");
  8: string sortOrder (api.query = "sortOrder");
}

// LoginController.listTodo
struct LoginController_listTodo_req {
}

// LoginController.muteBackupReminder
struct LoginController_muteBackupReminder_req {
}

// LoginController.getBackupReminderStatus
struct LoginController_getBackupReminderStatus_req {
}

// LoginController.muteSyncDegradedTodo
struct LoginController_muteSyncDegradedTodo_req {
}

// LoginController.muteSyncFailedTodo
struct LoginController_muteSyncFailedTodo_req {
}

// LoginController.getSyncFailedTodoStatus
struct LoginController_getSyncFailedTodoStatus_req {
}

service LoginController {
  auth.KubuddyLoginResponse LoginControllerLogin(1: LoginController_login_req req) (api.post = "/api/login.kubuddy.cn/v4/login");
  auth.KubuddyLoginResponse LoginControllerLoginRefreshToken(1: LoginController_loginRefreshToken_req req) (api.post = "/api/login.kubuddy.cn/v4/login-refresh-token");
  string LoginControllerLogout(1: LoginController_logout_req req) (api.post = "/api/login.kubuddy.cn/v4/logout");
  KubuddyMenu LoginControllerGetAuthorizedMenuList(1: LoginController_getAuthorizedMenuList_req req) (api.get = "/api/login.kubuddy.cn/v4/login-menu");
  systemconfig.ConfigLoginPasswordPolicy LoginControllerGetPasswordPolicy(1: LoginController_getPasswordPolicy_req req) (api.get = "/api/login.kubuddy.cn/v4/login-password-policy");
  string LoginControllerUpdateUserPassword(1: LoginController_updateUserPassword_req req) (api.post = "/api/login.kubuddy.cn/v4/login-update-password");
  string LoginControllerUpdateUserProfile(1: LoginController_updateUserProfile_req req) (api.post = "/api/login.kubuddy.cn/v4/login-update-profile");
  auth.KubuddyUser LoginControllerGetLoginUserProfile(1: LoginController_getLoginUserProfile_req req) (api.get = "/api/login.kubuddy.cn/v4/login-get-profile");
  auth.KubuddyPage_KubuddyUserGroup LoginControllerListLoginUserUserGroup(1: LoginController_listLoginUserUserGroup_req req) (api.get = "/api/login.kubuddy.cn/v4/login-list-user-group");
  list<auth.KubuddyTodo> LoginControllerListTodo(1: LoginController_listTodo_req req) (api.get = "/api/login.kubuddy.cn/v4/login-todo-list");
  string LoginControllerMuteBackupReminder(1: LoginController_muteBackupReminder_req req) (api.post = "/api/login.kubuddy.cn/v4/login-backup-reminder/mute");
  backup.KubuddyBackupReminderStatus LoginControllerGetBackupReminderStatus(1: LoginController_getBackupReminderStatus_req req) (api.get = "/api/login.kubuddy.cn/v4/login-backup-reminder/status");
  string LoginControllerMuteSyncDegradedTodo(1: LoginController_muteSyncDegradedTodo_req req) (api.post = "/api/login.kubuddy.cn/v4/login-sync-degraded/mute");
  string LoginControllerMuteSyncFailedTodo(1: LoginController_muteSyncFailedTodo_req req) (api.post = "/api/login.kubuddy.cn/v4/login-sync-failed/mute");
  KubuddySyncFailedTodoStatus LoginControllerGetSyncFailedTodoStatus(1: LoginController_getSyncFailedTodoStatus_req req) (api.get = "/api/login.kubuddy.cn/v4/login-sync-failed/status");
}

// LoginControllerMfa.getEnroll
struct LoginControllerMfa_getEnroll_req {
}

// LoginControllerMfa.postEnroll
struct LoginControllerMfa_postEnroll_req {
  1: string totpCode (api.body = "totpCode");
  2: string currentPassword (api.body = "currentPassword");
}

// LoginControllerMfa.deleteEnroll
struct LoginControllerMfa_deleteEnroll_req {
  1: string currentPassword (api.body = "currentPassword");
}

// LoginControllerMfa.postLoginMfaRecoveryCodesRegenerate
struct LoginControllerMfa_postLoginMfaRecoveryCodesRegenerate_req {
  1: string authCode (api.body = "authCode");
}

service LoginControllerMfa {
  auth.MfaEnrollmentResponse LoginControllerMfaGetEnroll(1: LoginControllerMfa_getEnroll_req req) (api.get = "/api/login.kubuddy.cn/v4/login-mfa/enroll");
  auth.MfaEnrollmentResponse LoginControllerMfaPostEnroll(1: LoginControllerMfa_postEnroll_req req) (api.post = "/api/login.kubuddy.cn/v4/login-mfa/enroll");
  string LoginControllerMfaDeleteEnroll(1: LoginControllerMfa_deleteEnroll_req req) (api.delete = "/api/login.kubuddy.cn/v4/login-mfa/enroll");
  auth.MfaRecoveryCodesResponse LoginControllerMfaPostLoginMfaRecoveryCodesRegenerate(1: LoginControllerMfa_postLoginMfaRecoveryCodesRegenerate_req req) (api.post = "/api/login.kubuddy.cn/v4/login-mfa/recovery-codes/regenerate");
}

// UserKeySecretController.createUserKeySecret
struct UserKeySecretController_createUserKeySecret_req {
  1: model.KubuddyMetadata metadata (api.body = "metadata");
  2: KubuddyUserKeySecretSpec spec (api.body = "spec");
  3: KubuddyUserKeySecretStatus status (api.body = "status");
  4: string apiVersion (api.body = "apiVersion");
  5: string kind (api.body = "kind");
}

// UserKeySecretController.listUserKeySecret
struct UserKeySecretController_listUserKeySecret_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: string uid (api.query = "uid");
  4: string description (api.query = "description");
  5: string status (api.query = "status");
  6: string sortBy (api.query = "sortBy");
  7: string sortOrder (api.query = "sortOrder");
}

// UserKeySecretController.getUserKeySecretByUid
struct UserKeySecretController_getUserKeySecretByUid_req {
  1: string uid (api.path = "uid");
}

// UserKeySecretController.updateUserKeySecret
struct UserKeySecretController_updateUserKeySecret_req {
  1: string uid (api.path = "uid");
  2: model.KubuddyMetadata metadata (api.body = "metadata");
  3: KubuddyUserKeySecretSpec spec (api.body = "spec");
  4: KubuddyUserKeySecretStatus status (api.body = "status");
  5: string apiVersion (api.body = "apiVersion");
  6: string kind (api.body = "kind");
}

// UserKeySecretController.updateUserKeySecretStatus
struct UserKeySecretController_updateUserKeySecretStatus_req {
  1: string uid (api.path = "uid");
  2: string status (api.body = "status");
}

// UserKeySecretController.deleteUserKeySecretByUid
struct UserKeySecretController_deleteUserKeySecretByUid_req {
  1: list<string> uid (api.query = "uid");
}

service UserKeySecretController {
  string UserKeySecretControllerCreateUserKeySecret(1: UserKeySecretController_createUserKeySecret_req req) (api.post = "/api/login.kubuddy.cn/v4/user-key-secret");
  KubuddyPage_KubuddyUserKeySecret UserKeySecretControllerListUserKeySecret(1: UserKeySecretController_listUserKeySecret_req req) (api.get = "/api/login.kubuddy.cn/v4/user-key-secret");
  KubuddyUserKeySecret UserKeySecretControllerGetUserKeySecretByUid(1: UserKeySecretController_getUserKeySecretByUid_req req) (api.get = "/api/login.kubuddy.cn/v4/user-key-secret/:uid");
  string UserKeySecretControllerUpdateUserKeySecret(1: UserKeySecretController_updateUserKeySecret_req req) (api.put = "/api/login.kubuddy.cn/v4/user-key-secret/:uid");
  string UserKeySecretControllerUpdateUserKeySecretStatus(1: UserKeySecretController_updateUserKeySecretStatus_req req) (api.put = "/api/login.kubuddy.cn/v4/user-key-secret/:uid/status");
  i32 UserKeySecretControllerDeleteUserKeySecretByUid(1: UserKeySecretController_deleteUserKeySecretByUid_req req) (api.delete = "/api/login.kubuddy.cn/v4/user-key-secret");
}
