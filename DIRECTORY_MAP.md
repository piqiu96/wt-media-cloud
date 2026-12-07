# WT Media Cloud：目录地图

用于代码定位、验证入口与默认忽略边界；工程约束见 `AGENT-INDEX.md`。

## Go 后端

| 目录 | 职责 | 适用场景 |
| :--- | :--- | :--- |
| `cmd/server/`、`internal/bootstrap/` | HTTP 进程入口、路由注册、资源初始化与优雅关闭 | 启动链路、依赖装配 |
| `cmd/discovery-*`、`cmd/compose-*`、`internal/scheduler/`、`internal/jobs/` | 内容发现与视频合成的 Scheduler / Worker 进程及任务实现 | 定时调度、异步 Worker、合成与抓取任务 |
| `cmd/migrate/`、`migrations/` | 数据库迁移命令与前向 SQL 文件 | 表结构、索引变更 |
| `cmd/wtmctl/`、`internal/deploy/`、`deploy/` | Linux 宝塔部署控制、模板渲染、预检与回滚 | 发布包安装、环境校验、运维割接 |
| `cmd/slice-video/`、`cmd/storage-migrate/`、`cmd/resource-cutover/` | 切片库管理与对象存储迁移维护 CLI | 离线媒体切片、存储割接 |
| `internal/config/`、`cmd/config-check/`、`config/`、`config_online/` | 配置 Schema、运行配置、线上模板与校验工具 | 新增配置项、默认值与发布变量 |
| `internal/infra/`、`pkg/` | 数据库、日志、外部客户端（Agent/Douyin/DeepSeek）、对象存储、可观测性及通用基础库 | 基础设施与第三方集成 |
| `internal/modules/` | 按业务域划分的 `router / handler / dto / service / repository / model` | 业务 API、规则、状态机与持久化 |
| `internal/shared/`、`internal/middleware/` | 统一响应信封、ID/身份共享类型、错误码与 HTTP 中间件 | 跨模块协议辅助、鉴权与请求上下文 |
| `contracts/` | Cloud 维护的 OpenAPI、业务 Schema/枚举与错误码契约 | API 变更、跨仓协议对齐 |

## Vue 前端（`web/`）

| 目录 | 职责 | 适用场景 |
| :--- | :--- | :--- |
| `web/src/apps/cloud/` | Cloud Web 入口与专属页面 | Web 端路由与应用壳 |
| `web/src/apps/desktop/` | Desktop Vue 入口、专属页与 Tauri 适配层 | 桌面端页面与原生桥调用 |
| `web/src/modules/` | Cloud 与 Desktop 共用业务模块 | 业务页面、Store、领域组件 |
| `web/src/shared/` | 通用 API、Runtime、UI 组件、布局与样式 | 跨业务公共能力 |
| `web/example/` | 独立预览的公共视觉参考（`common/`）与业务原型（`proto/`） | 原型评审与交互复核 |
| `web/src/generated/` | 自动生成代码 | 只读核对，禁止手改 |

## 验证与工具入口

- **Go 验证**：`go test ./internal/modules/<target>/...` 或 `scripts/test.sh`；架构边界检查位于 `internal/architecture`。
- **前端验证**：`web/package.json` 对应脚本（`npm test`、`npm run build`、`npm run test:example`）。
- **本地启停**：`bin/control.sh {start|status|stop|help}`；初始化与健康探针见 `scripts/README.md`。

## 默认跳过目录

日常检索默认跳过：`web/node_modules/`、`vendor/`、`web/dist-*/`、`build/`、`web/src/generated/`、`.cache/`、日志/覆盖率输出与 `.git/`。
