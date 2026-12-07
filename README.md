# wt-media-cloud

WT Media 业务事实中心，基于 Go（CloudWeGo Hertz）模块化单体与 Vue 3 构建，统一承载业务 API、状态数据、云端发现/合成任务，以及 Cloud Web 与 Desktop 共用的前端源码。

## 核心目录

| 目录 | 说明 |
| :--- | :--- |
| `cmd/` | 进程与运维 CLI 入口（`server`、`discovery-*`、`compose-*`、`migrate`、`wtmctl`、`config-check` 等） |
| `internal/bootstrap/` | 各进程统一资源初始化与逆序关闭 |
| `internal/config/` | TOML 配置 Schema、校验与运行时路径解析 |
| `internal/infra/` | MySQL、六类日志、对象存储、外部客户端（Agent / Douyin / DeepSeek）与可观测性 |
| `internal/modules/` | 账号、内容池、生产合成、发布、作品、代理、浏览器 Profile 等业务模块 |
| `contracts/` | Cloud 维护的对外 API、Cloud-Agent 协议、共享 Schema/枚举与错误码 |
| `web/` | Cloud Web 与 Desktop WebView 共用的 Vue 3 业务源码及 `example/` 原型区 |

## 配置与数据库迁移

- **配置加载**：运行期固定读取 `config/`（详见 [config/README.md](config/README.md)）。`config_online/` 为发布模板源，打包后由 `bin/wtmctl` 渲染并通过 `bin/config-check` 校验，再原子替换对应版本的私有 `config/`。Go 进程直接读取 TOML，不从 `WT_MEDIA_MYSQL_DSN` 等环境变量读取业务连接串。
- **数据库迁移**：本地默认使用 `config/database/primary.toml` 指向的 `wt_media_cloud` 库，结构变更统一通过前向迁移执行（详见 [migrations/README.md](migrations/README.md)）：
  ```bash
  scripts/migrate.sh
  ```

## 本地开发与验证

需 Go 1.24.0+（当前推荐工具链 Go 1.26.5）与 Node.js：

```bash
scripts/bootstrap.sh      # 环境与依赖初始化
scripts/test.sh           # 运行 Go、前端与控制脚本测试
scripts/build.sh          # 编译服务端与前端产物
scripts/verify-health.sh  # 启动临时实例并验证健康探针
```

本地服务启停：

```bash
bin/control.sh start
bin/control.sh status
bin/control.sh stop
```

> `WT_MEDIA_CLOUD_HTTP_ADDR` 仅指定脚本探针地址；服务实际监听地址由 `config/app.toml` 的 `server.http_addr` 决定，本地开发请保持一致。

## Linux 宝塔部署概览

生产部署由 `bin/wtmctl` 完成预检、配置渲染、迁移与 `current` 软链切换；进程启停由宝塔面板管理（完整步骤见 [deploy/DEPLOYMENT.md](deploy/DEPLOYMENT.md)）：

| 进程 | 二进制 | 宝塔管理方式 |
| :--- | :--- | :--- |
| API Server | `bin/wt-media-cloud` | 宝塔 Go 项目 |
| Discovery Worker / Scheduler | `bin/discovery-worker`、`bin/discovery-scheduler` | 宝塔进程管理器 |
| Compose Worker / Scheduler | `bin/compose-worker`、`bin/compose-scheduler` | 宝塔进程管理器 |

运行根目录按 `WT_MEDIA_CLOUD_HOME`（须为绝对路径）$\rightarrow$ 可执行文件上级目录 `<home>/bin/<binary>` $\rightarrow$ 当前工作目录依次解析，默认派生 `<home>/{config,logs,web,migrations}`，可通过 `WT_MEDIA_CLOUD_{CONFIG,LOG,WEB}_PATH` 覆盖。
