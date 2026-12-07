# Cloud 契约总览

本目录维护 Cloud 对外提供的正式契约文件，按领域分目录存放于各自的 `v1/` 下：

| 子目录 | 职责与主要文件 |
| :--- | :--- |
| [`cloud-api/`](cloud-api/README.md) | 面向 Web 与 Desktop 的公开业务 HTTPS JSON API（OpenAPI） |
| [`cloud-agent-api/`](cloud-agent-api/README.md) | 面向 Local / Cloud Agent 的任务领取、进度上报与兼容握手契约（OpenAPI） |
| `business-schemas/` | 跨端共享业务对象 Schema（`identity`、`media-account`、`browser-profile`、`content-production`、`file-transfer`），不含密码、Cookie、本机路径或签名 URL |
| `business-enums/` | 跨端共享业务状态枚举（`identity`、`media-account`、`browser-profile`、`content-production`、`file-transfer`） |
| `cloud-error-codes/` | 业务与任务准入错误码定义（`identity`、`media-account`、`browser-profile`、`agent-runtime`、`proxy`、`content-production`、`file-transfer`、`publish`，Go 常量对应 `internal/shared/errcode/`） |
