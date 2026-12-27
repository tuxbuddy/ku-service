// KuBuddy HTTP API — k8s. Regenerate Go bindings with tools/gen.sh.

// cn.kubuddy.k8s.cd.model.CdRequest
struct CdRequest {
  1: required string cluster (api.constraint_minLength = "1"),
  2: required string kind (api.enum = "deployments|statefulsets|daemonsets"),
  3: required string namespace (api.constraint_minLength = "1"),
  4: required string name (api.constraint_minLength = "1"),
  5: bool dryRun,
}

// cn.kubuddy.k8s.cd.model.RestartWorkloadRequest
struct RestartWorkloadRequest {
  1: required string cluster (api.constraint_minLength = "1"),
  2: required string kind (api.enum = "deployments|statefulsets|daemonsets"),
  3: required string namespace (api.constraint_minLength = "1"),
  4: required string name (api.constraint_minLength = "1"),
  5: bool dryRun,
}

// cn.kubuddy.k8s.cd.model.UpdateImageTagRequest
struct UpdateImageTagRequest {
  1: required string cluster (api.constraint_minLength = "1"),
  2: required string kind (api.enum = "deployments|statefulsets|daemonsets"),
  3: required string namespace (api.constraint_minLength = "1"),
  4: required string name (api.constraint_minLength = "1"),
  5: bool dryRun,
  6: map<string,string> images,
}

// cn.kubuddy.k8s.proxy.KubuddyProxyDiscoveryResult
struct KubuddyProxyDiscoveryResult {
  1: required string service (api.any = "1"),
  2: required string sign,
  3: required string cookieTTL,
  4: required string clusterIP,
  5: required string userHeader,
  6: required string groupsHeader,
  7: required string disableRebase,
  8: required string clusterName,
}

// cn.kubuddy.k8s.shell.model.DebugContainerRequest
struct DebugContainerRequest {
  1: string clusterId,
  2: string namespace,
  3: string podName,
  4: string containerName,
  5: string image,
  6: list<string> command,
  7: map<string,string> securityContext (api.anyvalue = "1"),
}

// cn.kubuddy.k8s.shell.model.NodeShellListItem
struct NodeShellListItem {
  1: string podName,
  2: string namespace,
  3: string nodeName,
  4: string image,
  5: i64 createdAt,
  6: i64 lastActiveAt,
  7: string createdBy,
  8: string status,
  9: string containerName,
}

// cn.kubuddy.k8s.shell.model.StartNodeShellRequest
struct StartNodeShellRequest {
  1: string clusterId,
  2: string nodeName,
  3: string namespace,
  4: string image,
  5: string containerName,
}

// cn.kubuddy.k8s.shell.model.StartNodeShellResult
struct StartNodeShellResult {
  1: string podName,
  2: string namespace,
  3: string nodeName,
  4: string image,
  5: string status,
  6: bool containerReady,
  7: string execUrl,
  8: i64 expiresAt,
  9: i64 createdAt,
  10: string containerName,
}

// CdController.updateImageTag
struct CdController_updateImageTag_req {
  1: string cluster (api.body = "cluster");
  2: string kind (api.body = "kind");
  3: string namespace (api.body = "namespace");
  4: string name (api.body = "name");
  5: bool dryRun (api.body = "dryRun");
  6: map<string,string> images (api.body = "images");
}

// CdController.restartWorkload
struct CdController_restartWorkload_req {
  1: string cluster (api.body = "cluster");
  2: string kind (api.body = "kind");
  3: string namespace (api.body = "namespace");
  4: string name (api.body = "name");
  5: bool dryRun (api.body = "dryRun");
}

service CdController {
  string CdControllerUpdateImageTag(1: CdController_updateImageTag_req req) (api.post = "/api/cd.kubuddy.cn/v4/update-image-tag");
  string CdControllerRestartWorkload(1: CdController_restartWorkload_req req) (api.post = "/api/cd.kubuddy.cn/v4/restart-workload");
}

// K8sFileDownloadController.download
struct K8sFileDownloadController_download_req {
  1: string clusterId (api.path = "clusterId");
  2: string namespace (api.path = "namespace");
  3: string pod (api.path = "pod");
  4: string container (api.query = "container");
  5: string path (api.query = "path");
}

// K8sFileDownloadController.probe
struct K8sFileDownloadController_probe_req {
  1: string clusterId (api.path = "clusterId");
  2: string namespace (api.path = "namespace");
  3: string pod (api.path = "pod");
}

service K8sFileDownloadController {
  string K8sFileDownloadControllerDownload(1: K8sFileDownloadController_download_req req) (api.get = "/k8s-download/:clusterId/api/v1/namespaces/:namespace/pods/:pod/files");
  string K8sFileDownloadControllerProbe(1: K8sFileDownloadController_probe_req req) (api.head = "/k8s-download/:clusterId/api/v1/namespaces/:namespace/pods/:pod/files");
}

// K8sFileUploadController.upload
struct K8sFileUploadController_upload_req {
  1: string clusterId (api.path = "clusterId");
  2: string namespace (api.path = "namespace");
  3: string pod (api.path = "pod");
  4: string container (api.query = "container");
  5: string path (api.query = "path");
  6: i64 offset (api.query = "offset");
  7: string resumePath (api.query = "resumePath");
}

// K8sFileUploadController.probe
struct K8sFileUploadController_probe_req {
  1: string clusterId (api.path = "clusterId");
  2: string namespace (api.path = "namespace");
  3: string pod (api.path = "pod");
}

service K8sFileUploadController {
  string K8sFileUploadControllerUpload(1: K8sFileUploadController_upload_req req) (api.post = "/k8s-upload/:clusterId/api/v1/namespaces/:namespace/pods/:pod/files");
  string K8sFileUploadControllerProbe(1: K8sFileUploadController_probe_req req) (api.head = "/k8s-upload/:clusterId/api/v1/namespaces/:namespace/pods/:pod/files");
}

// KubeApiController.get
struct KubeApiController_get_req {
  1: string clusterId (api.path = "clusterId");
}

// KubeApiController.delete
struct KubeApiController_delete_req {
  1: string clusterId (api.path = "clusterId");
}

// KubeApiController.post
struct KubeApiController_post_req {
  1: string clusterId (api.path = "clusterId");
  2: binary body (api.body = "body");
  3: string contentType (api.header = "Content-Type");
}

// KubeApiController.put
struct KubeApiController_put_req {
  1: string clusterId (api.path = "clusterId");
  2: binary body (api.body = "body");
  3: string contentType (api.header = "Content-Type");
}

// KubeApiController.patch
struct KubeApiController_patch_req {
  1: string clusterId (api.path = "clusterId");
  2: binary body (api.body = "body");
  3: string contentType (api.header = "Content-Type");
}

service KubeApiController {
  string KubeApiControllerGet(1: KubeApiController_get_req req) (api.get = "/k8s-api/:clusterId/*path");
  binary KubeApiControllerDelete(1: KubeApiController_delete_req req) (api.delete = "/k8s-api/:clusterId/*path");
  binary KubeApiControllerPost(1: KubeApiController_post_req req) (api.post = "/k8s-api/:clusterId/*path");
  binary KubeApiControllerPut(1: KubeApiController_put_req req) (api.put = "/k8s-api/:clusterId/*path");
  binary KubeApiControllerPatch(1: KubeApiController_patch_req req) (api.patch = "/k8s-api/:clusterId/*path");
}

// KubuddyProxyController.proxyDiscover
struct KubuddyProxyController_proxyDiscover_req {
  1: string clusterId (api.path = "clusterId");
  2: string namespace (api.path = "namespace");
  3: string resource (api.path = "resource");
  4: string name (api.path = "name");
  5: string port (api.path = "port");
}

// KubuddyProxyController.get
struct KubuddyProxyController_get_req {
  1: string protocol_name_port (api.path = "protocol_name_port");
  2: string clusterIdOrName (api.path = "clusterIdOrName");
  3: string namespace (api.path = "namespace");
  4: string resource (api.path = "resource");
  5: string path (api.path = "protocol");
  6: binary body (api.body = "body");
}

// KubuddyProxyController.post
struct KubuddyProxyController_post_req {
  1: string protocol_name_port (api.path = "protocol_name_port");
  2: string clusterIdOrName (api.path = "clusterIdOrName");
  3: string namespace (api.path = "namespace");
  4: string resource (api.path = "resource");
  5: string path (api.path = "protocol");
  6: binary body (api.body = "body");
}

// KubuddyProxyController.patch
struct KubuddyProxyController_patch_req {
  1: string protocol_name_port (api.path = "protocol_name_port");
  2: string clusterIdOrName (api.path = "clusterIdOrName");
  3: string namespace (api.path = "namespace");
  4: string resource (api.path = "resource");
  5: string path (api.path = "protocol");
  6: binary body (api.body = "body");
}

// KubuddyProxyController.delete
struct KubuddyProxyController_delete_req {
  1: string protocol_name_port (api.path = "protocol_name_port");
  2: string clusterIdOrName (api.path = "clusterIdOrName");
  3: string namespace (api.path = "namespace");
  4: string resource (api.path = "resource");
  5: string path (api.path = "protocol");
  6: binary body (api.body = "body");
}

// KubuddyProxyController.put
struct KubuddyProxyController_put_req {
  1: string protocol_name_port (api.path = "protocol_name_port");
  2: string clusterIdOrName (api.path = "clusterIdOrName");
  3: string namespace (api.path = "namespace");
  4: string resource (api.path = "resource");
  5: string path (api.path = "protocol");
  6: binary body (api.body = "body");
}

service KubuddyProxyController {
  KubuddyProxyDiscoveryResult KubuddyProxyControllerProxyDiscover(1: KubuddyProxyController_proxyDiscover_req req) (api.get = "/k8s-proxy/:clusterId/api/v1/namespaces/:namespace/:resource/:name/proxy-discover/:port");
  string KubuddyProxyControllerGet(1: KubuddyProxyController_get_req req) (api.get = "/k8s-proxy/:clusterIdOrName/api/v1/namespaces/:namespace/:resource/:protocol_name_port/proxy/*path");
  string KubuddyProxyControllerPost(1: KubuddyProxyController_post_req req) (api.post = "/k8s-proxy/:clusterIdOrName/api/v1/namespaces/:namespace/:resource/:protocol_name_port/proxy/*path");
  string KubuddyProxyControllerPatch(1: KubuddyProxyController_patch_req req) (api.patch = "/k8s-proxy/:clusterIdOrName/api/v1/namespaces/:namespace/:resource/:protocol_name_port/proxy/*path");
  string KubuddyProxyControllerDelete(1: KubuddyProxyController_delete_req req) (api.delete = "/k8s-proxy/:clusterIdOrName/api/v1/namespaces/:namespace/:resource/:protocol_name_port/proxy/*path");
  string KubuddyProxyControllerPut(1: KubuddyProxyController_put_req req) (api.put = "/k8s-proxy/:clusterIdOrName/api/v1/namespaces/:namespace/:resource/:protocol_name_port/proxy/*path");
}

// NodeInfoController.listNodes
struct NodeInfoController_listNodes_req {
  1: string clusterId (api.query = "clusterId");
  2: string namespace (api.query = "namespace");
  3: string apiGroup (api.query = "apiGroup");
  4: string resource (api.query = "resource");
  5: string resourceName (api.query = "resourceName");
}

service NodeInfoController {
  map<string,string> NodeInfoControllerListNodes(1: NodeInfoController_listNodes_req req) (api.get = "/api/k8s.kubuddy.cn/v4/list-nodes");
}

// NodeShellController.start
struct NodeShellController_start_req {
  1: string clusterId (api.body = "clusterId");
  2: string nodeName (api.body = "nodeName");
  3: string namespace (api.body = "namespace");
  4: string image (api.body = "image");
  5: string containerName (api.body = "containerName");
}

// NodeShellController.cleanup
struct NodeShellController_cleanup_req {
  1: string podName (api.path = "podName");
  2: string clusterId (api.query = "clusterId");
  3: string namespace (api.query = "namespace");
}

// NodeShellController.listActive
struct NodeShellController_listActive_req {
  1: string clusterId (api.query = "clusterId");
  2: string node (api.query = "node");
}

service NodeShellController {
  string NodeShellControllerStart(1: NodeShellController_start_req req) (api.post = "/api/cluster.kubuddy.cn/v4/node-shell/start");
  string NodeShellControllerCleanup(1: NodeShellController_cleanup_req req) (api.delete = "/api/cluster.kubuddy.cn/v4/node-shell/:podName");
  string NodeShellControllerListActive(1: NodeShellController_listActive_req req) (api.get = "/api/cluster.kubuddy.cn/v4/node-shell");
}

// PodDebugContainerController.injectDebugContainer
struct PodDebugContainerController_injectDebugContainer_req {
  1: string clusterId (api.body = "clusterId");
  2: string namespace (api.body = "namespace");
  3: string podName (api.body = "podName");
  4: string containerName (api.body = "containerName");
  5: string image (api.body = "image");
  6: list<string> command (api.body = "command");
  7: map<string,string> securityContext (api.body = "securityContext");
}

service PodDebugContainerController {
  string PodDebugContainerControllerInjectDebugContainer(1: PodDebugContainerController_injectDebugContainer_req req) (api.post = "/api/cluster.kubuddy.cn/v4/pods/ephemeral-containers");
}

// VueController.forwardK8sVue
struct VueController_forwardK8sVue_req {
}

// VueController.forwardAuthVue
struct VueController_forwardAuthVue_req {
}

service VueController {
  string VueControllerForwardK8sVue(1: VueController_forwardK8sVue_req req) (api.get = "/k8s/*path");
  string VueControllerForwardAuthVue(1: VueController_forwardAuthVue_req req) (api.get = "/auth/*path");
}
