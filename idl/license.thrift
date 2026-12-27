// KuBuddy HTTP API — license. Regenerate Go bindings with tools/gen.sh.

include "model.thrift"

// cn.kubuddy.license.model.KubuddyLicense
struct KubuddyLicense {
  1: required KubuddyLicenseSpec spec,
  2: required KubuddyLicenseStatus status,
  3: required model.KubuddyMetadata metadata,
  4: required string apiVersion,
  5: required string kind,
}

// cn.kubuddy.license.model.KubuddyLicenseContent
struct KubuddyLicenseContent {
  1: string productId,
  2: string orderId,
  3: string orderItemId,
  4: string companyName,
  5: string productName,
  6: string issuer,
  7: list<string> features,
  8: string companyId,
  9: string productVersion,
  10: string companyIcpCode,
  11: string kubuddyAccessEndpoint,
  12: string validUntil (api.format = "date-time"),
  13: string issueDate (api.format = "date-time"),
  14: string licenseId,
  15: map<string,list<KubuddyLicenseFeature>> metadata,
}

// cn.kubuddy.license.model.KubuddyLicenseFeature
struct KubuddyLicenseFeature {
  1: string description,
  2: string color,
}

// cn.kubuddy.license.model.KubuddyLicenseSpec
struct KubuddyLicenseSpec {
  1: string content,
  2: string signData,
}

// cn.kubuddy.license.model.KubuddyLicenseStatus
struct KubuddyLicenseStatus {
  1: required string status (api.enum = "valid|expired|invalid"),
  2: KubuddyLicenseContent content,
}

// KubuddyPage<KubuddyLicense> 具体化
struct KubuddyPage_KubuddyLicense {
  1: list<KubuddyLicense> list,
  2: i64 pageNum,
  3: i64 pageSize,
  4: i64 total,
}

// LicenseController.listLicenses
struct LicenseController_listLicenses_req {
  1: i32 pageNum (api.query = "pageNum");
  2: i32 pageSize (api.query = "pageSize");
  3: list<string> statuses (api.query = "statuses");
  4: string sortBy (api.query = "sortBy");
  5: string sortOrder (api.query = "sortOrder");
}

// LicenseController.getLicenseById
struct LicenseController_getLicenseById_req {
  1: string uid (api.path = "uid");
}

// LicenseController.importLicense
struct LicenseController_importLicense_req {
  1: model.KubuddyMetadata metadata (api.body = "metadata");
  2: KubuddyLicenseSpec spec (api.body = "spec");
  3: KubuddyLicenseStatus status (api.body = "status");
  4: string apiVersion (api.body = "apiVersion");
  5: string kind (api.body = "kind");
}

// LicenseController.deleteLicenseById
struct LicenseController_deleteLicenseById_req {
  1: string uid (api.path = "uid");
}

service LicenseController {
  KubuddyPage_KubuddyLicense LicenseControllerListLicenses(1: LicenseController_listLicenses_req req) (api.get = "/api/license.kubuddy.cn/v4/license");
  KubuddyLicense LicenseControllerGetLicenseById(1: LicenseController_getLicenseById_req req) (api.get = "/api/license.kubuddy.cn/v4/license/:uid");
  KubuddyLicense LicenseControllerImportLicense(1: LicenseController_importLicense_req req) (api.post = "/api/license.kubuddy.cn/v4/license");
  string LicenseControllerDeleteLicenseById(1: LicenseController_deleteLicenseById_req req) (api.delete = "/api/license.kubuddy.cn/v4/license/:uid");
}
