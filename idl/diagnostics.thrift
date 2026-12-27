// KuBuddy HTTP API — diagnostics. Regenerate Go bindings with tools/gen.sh.

include "cluster.thrift"

// cn.kubuddy.diagnostics.model.KubuddyDiagnostics
struct KubuddyDiagnostics {
  1: string timestamp (api.format = "date-time"),
  2: KubuddyDiagnosticsPlatform platform,
  3: list<KubuddyDiagnosticsCluster> clusters,
  4: list<KubuddyDiagnosticsCacheResource> cacheResources,
  5: KubuddyDiagnosticsLicense license,
  6: KubuddyDiagnosticsProxy proxy,
  7: KubuddyDiagnosticsWebSocket webSocket,
  8: KubuddyDiagnosticsProxyProbe proxyProbe,
  9: i64 maxRequestHeaderBytes,
  10: KubuddyDiagnosticsRequestSizeFormula requestSizeFormula,
  11: KubuddyDiagnosticsRequestSizeProbe requestSizeProbe,
  12: list<KubuddyDiagnosticsFinding> findings,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsAction
struct KubuddyDiagnosticsAction {
  1: string kind,
  2: map<string,string> params (api.anyvalue = "1"),
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsActionResult
struct KubuddyDiagnosticsActionResult {
  1: string action,
  2: bool success,
  3: string message,
  4: string scope,
  5: map<string,string> data (api.anyvalue = "1"),
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsCacheResource
struct KubuddyDiagnosticsCacheResource {
  1: string apiGroup,
  2: string resource,
  3: string syncType,
  4: i32 pollingIntervalInMinutes,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsCluster
struct KubuddyDiagnosticsCluster {
  1: string uid,
  2: string name,
  3: string k8sVersion,
  4: string importStatus,
  5: string healthStatus,
  6: string healthStatusReason,
  7: string healthStatusLastCheckTime (api.format = "date-time"),
  8: string cacheLastUpdateTime (api.format = "date-time"),
  9: string apiServerHost,
  10: i64 cachedObjectCount,
  11: string lastFullSyncEndTime (api.format = "date-time"),
  12: list<KubuddyDiagnosticsSyncTask> syncTasks,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsDatabase
struct KubuddyDiagnosticsDatabase {
  1: string driver,
  2: string host,
  3: i32 active,
  4: i32 idle,
  5: i32 max,
  6: i32 pending,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsFinding
struct KubuddyDiagnosticsFinding {
  1: string id,
  2: string severity (api.enum = "critical|warning|info|ok"),
  3: map<string,string> evidence (api.anyvalue = "1"),
  4: KubuddyDiagnosticsAction action,
  5: string message,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsLicense
struct KubuddyDiagnosticsLicense {
  1: string status,
  2: string validUntil (api.format = "date-time"),
  3: string issueDate (api.format = "date-time"),
  4: i32 countPerSite,
  5: map<string,i32> perSite,
  6: i32 clusterCount,
  7: string host,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsPlatform
struct KubuddyDiagnosticsPlatform {
  1: string version,
  2: string startedAt (api.format = "date-time"),
  3: i64 uptimeSeconds,
  4: string cacheProvider,
  5: bool schedulerLeader,
  6: string instanceId,
  7: i64 leaderLeaseTtlSeconds,
  8: i32 watchesHeld,
  9: KubuddyDiagnosticsDatabase database,
  10: i64 jvmHeapUsedBytes,
  11: i64 jvmHeapMaxBytes,
  12: i32 jvmThreadCount,
  13: i32 jvmProcessorCount,
  14: i32 sseConnections,
  15: i32 sseSubscriptions,
  16: i32 websocketConnections,
  17: i64 auditEventsWritten,
  18: i32 auditWritesInLastMinute,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsProxy
struct KubuddyDiagnosticsProxy {
  1: string host,
  2: string xforwardedHost,
  3: string xforwardedProto,
  4: string xforwardedFor,
  5: string clientIp,
  6: string remoteAddr,
  7: string scheme,
  8: bool behindProxy,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsProxyProbe
struct KubuddyDiagnosticsProxyProbe {
  1: string status,
  2: bool reachedBackend,
  3: bool upgradeForwarded,
  4: bool authForwarded,
  5: string path,
  6: string browserScheme,
  7: string timestamp (api.format = "date-time"),
  8: string message,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsRequestSizeFormula
struct KubuddyDiagnosticsRequestSizeFormula {
  1: i32 baseQueryBytes,
  2: i32 headerOverheadBytes,
  3: i32 bytesPerScope,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsRequestSizeProbe
struct KubuddyDiagnosticsRequestSizeProbe {
  1: string status,
  2: i32 acceptedBytes,
  3: i32 rejectedBytes,
  4: bool authIncluded,
  5: string path,
  6: string browserHost,
  7: string timestamp (api.format = "date-time"),
  8: string message,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsSyncTask
struct KubuddyDiagnosticsSyncTask {
  1: string id,
  2: string apiGroup,
  3: string resource,
  4: string kind,
  5: string syncType,
  6: string fullSyncStatus,
  7: string fullSyncStartTime (api.format = "date-time"),
  8: string fullSyncEndTime (api.format = "date-time"),
  9: string incrementalSyncStatus,
  10: string incrementalSyncStartTime (api.format = "date-time"),
  11: string incrementalSyncEndTime (api.format = "date-time"),
  12: i64 incrementalSyncCycleCount,
  13: i64 objectCount,
  14: string k8sResourceVersion,
  15: bool degraded,
  16: string degradedSince (api.format = "date-time"),
  17: string degradedReason,
  18: string lastFailureSyncType,
  19: i32 lastFailureResponseCode,
  20: string lastFailureAt (api.format = "date-time"),
  21: cluster.KubuddySyncDegradedInfo degradedInfo,
  22: cluster.KubuddySyncFailureInfo failureInfo,
}

// cn.kubuddy.diagnostics.model.KubuddyDiagnosticsWebSocket
struct KubuddyDiagnosticsWebSocket {
  1: i64 upgradeLostCount,
  2: string upgradeLostLastTime (api.format = "date-time"),
  3: string upgradeLostSamplePath,
  4: map<string,string> upgradeLostSampleHeaders,
  5: i64 handshakeRejectedCount,
  6: string handshakeRejectedLastTime (api.format = "date-time"),
  7: i32 handshakeRejectedLastStatus,
  8: i64 plainRequestCount,
}

// DiagnosticsController.getDiagnostics
struct DiagnosticsController_getDiagnostics_req {
}

// DiagnosticsController.executeAction
struct DiagnosticsController_executeAction_req {
  1: map<string,string> body (api.body = "body");
}

// DiagnosticsController.reportProxyProbe
struct DiagnosticsController_reportProxyProbe_req {
  1: string status (api.body = "status");
  2: bool reachedBackend (api.body = "reachedBackend");
  3: bool upgradeForwarded (api.body = "upgradeForwarded");
  4: bool authForwarded (api.body = "authForwarded");
  5: string path (api.body = "path");
  6: string browserScheme (api.body = "browserScheme");
  7: string timestamp (api.body = "timestamp");
  8: string message (api.body = "message");
}

// DiagnosticsController.reportRequestSizeProbe
struct DiagnosticsController_reportRequestSizeProbe_req {
  1: string status (api.body = "status");
  2: i32 acceptedBytes (api.body = "acceptedBytes");
  3: i32 rejectedBytes (api.body = "rejectedBytes");
  4: bool authIncluded (api.body = "authIncluded");
  5: string path (api.body = "path");
  6: string browserHost (api.body = "browserHost");
  7: string timestamp (api.body = "timestamp");
  8: string message (api.body = "message");
}

service DiagnosticsController {
  KubuddyDiagnostics DiagnosticsControllerGetDiagnostics(1: DiagnosticsController_getDiagnostics_req req) (api.get = "/api/health.kubuddy.cn/v4/diagnostics");
  KubuddyDiagnosticsActionResult DiagnosticsControllerExecuteAction(1: DiagnosticsController_executeAction_req req) (api.post = "/api/health.kubuddy.cn/v4/diagnostics/actions");
  map<string,string> DiagnosticsControllerReportProxyProbe(1: DiagnosticsController_reportProxyProbe_req req) (api.post = "/api/health.kubuddy.cn/v4/diagnostics/proxy-probe");
  map<string,string> DiagnosticsControllerReportRequestSizeProbe(1: DiagnosticsController_reportRequestSizeProbe_req req) (api.post = "/api/health.kubuddy.cn/v4/diagnostics/request-size-probe");
}

// ProxyProbeController.probeReachability
struct ProxyProbeController_probeReachability_req {
}

// ProxyProbeController.probeRequestSize
struct ProxyProbeController_probeRequestSize_req {
}

service ProxyProbeController {
  map<string,string> ProxyProbeControllerProbeReachability(1: ProxyProbeController_probeReachability_req req) (api.get = "/k8s-ws/reachability");
  map<string,string> ProxyProbeControllerProbeRequestSize(1: ProxyProbeController_probeRequestSize_req req) (api.get = "/k8s-ws/request-size");
}
