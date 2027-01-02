# 发布 KuBuddy 镜像

从 v0.11.0 起服务端独立构建，发版无需下载前端。请在通过测试的服务端提交上创建版本标签。二进制和镜像由两个独立的工作流发布，必须分别检查。

## 构建输入

- [Release](../.github/workflows/release.yml) 构建各平台二进制，发布 `kubuddy-checksums.txt` 和 `build-manifest.json`，核对 Release 的附件集合。
- [Release Image](../.github/workflows/release-image.yml) 将标签解析为固定提交，只打包服务端程序和配置。`public/` 从构建上下文排除。
- 工作流独立构建 Linux amd64 和 arm64，再发布 `ghcr.io/tuxbuddy/kubuddy-service:v0.11.0` 多架构索引。检查镜像标签、提交和 OCI 来源，下载 `kubuddy-image` 工作流附件中的 `image-manifest.json` 和部署清单。

## 发布验收

```sh
docker buildx imagetools inspect ghcr.io/tuxbuddy/kubuddy-service:v0.11.0
python3 scripts/check-image-manifest.py image-manifest.json
./scripts/render-deploy-manifest.sh v0.11.0 "$DIGEST" kubuddy-v0.11.0.yaml
```

`DIGEST` 为多架构索引的 `sha256:...` 摘要。核对清单中的镜像、命名空间、Secret 引用和端口。用未登录的客户端验证公开分发，检查服务端 `/readyz`、`/version` 和受保护接口。独立部署控制台后，通过同源网关检查登录、静态资源、代理和登出撤销。安装步骤见[部署说明](../deploy/k8s-home/README.md)。

发布失败时先核对产生失败的步骤、标签和已发布的资产。可重试同一提交的临时失败。修改源码后应发新标签，不改写已发布标签或已有附件。
