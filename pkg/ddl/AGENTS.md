# KuBuddy 数据库结构维护

KuBuddy v0.6.1 使用独立空库初始化。所有 DDL 修改均需兼顾 MySQL 和 PostgreSQL，并通过真实的独立测试库验证。

1. 同步维护 `mysql/install/1-create-tables.sql` 与 `postgre/install/1-create-tables.sql`，确保字段、索引、默认值、主键和约束语义一致。避免使用裸保留字，例如角色规则列使用 `role_rules`。
2. 同步维护 `tables.txt`、`pkg/db` 对应模型和必要的 `seed.sql` 数据。安装时必须显式提供管理员密码，禁止在脚本内保存明文密码、固定密码摘要或访问令牌。
3. 数据库安装在排他锁内执行。所有表与初始化数据写入完成后才可写 `kb_schema_version`。已识别的实例只做校验，不能重复初始化、重写密码或自动回填。未知版本或部分安装必须提示错误并停止。
4. 任何版本变更必须明确升级路径及失败行为，更新相关测试与部署说明。禁止将真实环境用作测试库。
5. 执行 `go test ./pkg/ddl`、`make test-db` 和 `make check`。提交信息使用 `feat(ddl): <变更>` 或 `fix(ddl): <变更>`，在正文列出涉及的表。
