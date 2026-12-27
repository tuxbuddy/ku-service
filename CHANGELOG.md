# Changelog

## [v0.6.0] - 2026-12-27

### 全新安装

- 服务端与控制台一起升级到 v0.6.0。镜像地址为 `ghcr.io/tuxbuddy/kubuddy-service:v0.6.0`，Go 模块地址为 `github.com/tuxbuddy/kubuddy-service`。
- 本次包含破坏性变更。请为 KuBuddy 提供独立空库，首次启动前设置 `KUBUDDY_ADMIN_DEFAULT_PASSWORD`。已有部署请保留原库，另建实例。启动时检查数据库结构，不执行旧库升级、密码重置或会话回填。
- API、OIDC 回调、权限组和快照统一使用 `kubuddy.cn`。重新配置登录回调和授权，移除旧域名路由与兼容入口。
- 管理员重置密码须显式提供符合策略的新密码，个人改密与管理重置均通过 JSON 请求体传递。

### 服务接入

- Go 客户端使用 `github.com/tuxbuddy/kubuddy-sdk/go@v0.10.0`。观察策略只接受授权数组，每项资源必须明确包含 `deployments`。
- 工作负载树和事件通过对象 UID 关联。调用方需拒绝缺少归属信息的响应。
- [部署文档](https://tuxbuddy.github.io/kubuddy/) · [控制台](https://github.com/tuxbuddy/kubuddy-frontend/releases/tag/v0.6.0)
