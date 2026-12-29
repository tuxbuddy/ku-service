# 维护 KuBuddy HTTP 接口

接口定义、绑定、路由测试和 SDK 描述必须同步。运行代码不依赖外部源码树。

1. 在 `idl/<domain>.thrift` 中声明请求、路径变量和请求体。业务路径使用 `/api/<group>.kubuddy.cn/v4/...`，每个方法和路径组合只保留一个定义。敏感参数只允许放入请求体。
2. 同步 `idl/routes.meta.json` 与 `analysis/api-map.json` 中的路径、操作名称、权限边界和参数描述。需要查询参数校验时维护 `idl/query-spec.json`。如需修改启动或顶层路由，先更新 `tools/templates/`。
3. 安装 `hz`、`goimports`、Go 工具链和 Python 3。在仓库根目录运行 `bash tools/gen.sh`。工具在临时目录中构建完整的模型、路由和处理函数，再比较和写回生成文件。检查生成差异，确保每个入口只注册一次。不要手工改动生成文件。
4. 在 `biz/service` 用元数据中的控制器与方法名注册实现。核对 `pkg/middleware`、`pkg/authz`、审计和指标中该路径的行为。默认拒绝未识别的权限组。写操作需要验证身份、目标、并发更新和错误响应，敏感输入不得写入审计。
5. 更新 `router/routes.golden.txt` 和对应请求测试，覆盖正常路径、缺失输入、未登录、拒绝访问、错误分组，以及服务依赖失败。若影响数据库，使用两个独立的测试库运行 `make test-db`。
6. 执行 `make check`、`bash tools/gen.sh --check` 和 `./scripts/release-smoke.sh`。在 [SDK 仓库](https://github.com/tuxbuddy/kubuddy-sdk)执行 `python3 tools/sync-spec.py --service ../kubuddy-service` 并检查输出，随后带 `--check` 再执行一次。控制台应同步更新客户端与测试。

路由表以 `METHOD path` 排序。静态资源和页面兜底路径在 Hertz 中以 GET 注册。任何新操作都要在源码、路由清单和 SDK 中使用相同的绑定方式。
