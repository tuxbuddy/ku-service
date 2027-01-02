# 发布 KuBuddy 镜像

发布 v0.10.0 时先发布 [控制台 v0.10.0](https://github.com/tuxbuddy/kubuddy-frontend/releases/tag/v0.10.0)。在通过测试的服务端提交上创建相同的版本标签。二进制和镜像由两个独立的工作流发布，必须分别检查。

## 构建输入

- [Release](../.github/workflows/release.yml) 构建各平台二进制，发布 `kubuddy-checksums.txt` 和 `build-manifest.json`，核对 Release 的附件集合。
- [Release Image](../.github/workflows/release-image.yml) 将标签解析为固定提交，使用 [fetch-console.sh](../scripts/fetch-console.sh) 校验控制台 ZIP 文件名和 SHA-256，检查归档路径与首页。源码中已有 `public/` 时脚本拒绝覆盖。
- 工作流独立构建 Linux amd64 和 arm64，再发布 `ghcr.io/tuxbuddy/kubuddy-service:v0.10.0` 多架构索引。检查镜像标签、提交和 OCI 来源，下载 `kubuddy-image` 工作流附件中的 `image-manifest.json` 和部署清单。

## 发布验收

```sh
docker buildx imagetools inspect ghcr.io/tuxbuddy/kubuddy-service:v0.10.0
python3 scripts/check-image-manifest.py image-manifest.json
./scripts/render-deploy-manifest.sh v0.10.0 "$DIGEST" kubuddy-v0.10.0.yaml
```

`DIGEST` 为多架构索引的 `sha256:...` 摘要。核对清单中的镜像、命名空间、Secret 引用和端口。用未登录的客户端验证公开分发，随后在独立环境检查 `/readyz`、登录、控制台静态资源、受保护接口和登出撤销。安装步骤见[部署说明](../deploy/k8s-home/README.md)。

发布失败时先核对产生失败的步骤、标签和已发布的资产。可重试同一提交的临时失败。修改源码后应发新标签，不改写已发布标签或已有附件。
