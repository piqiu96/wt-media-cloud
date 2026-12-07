# WT Media Cloud Agent Index

本文件定义 Cloud 仓长期架构与协作规则，不记录临时任务状态或本机绝对路径。

## 1. 职责边界

- **业务事实中心**：负责用户权限、业务对象与状态机、HTTP API、MySQL 数据，以及云端内容发现与视频合成（Compose）调度执行。
- **跨端分工**：运营电脑上的浏览器、Profile、Cookie 与本地文件归 `wt-media-agent`；Tauri 原生壳与 Sidecar 生命周期归 `wt-media-desktop`。
- **前端唯一源**：`web/` 是 Cloud Web 与 Desktop 共用 Vue 业务源码的唯一维护处；`web/example/` 存放独立启动/构建的公共示例与业务原型，不进入正式构建产物。

## 2. 协作与上下文加载

- **L0 单仓小改**：直接定位目标模块修改并跑对应单测，不自动创建 CHG；若存在 `.ai/WORK_STATE.md` 按其交接指令执行。
- **L1 / L2 变更**：以 Workspace `delivery/active/<CHG>/change.md` 划定的范围和引用文档为准，完成后按交付规则回写 `change.md`。涉及跨仓契约或职责变更先回 Workspace 定稿。
- **按需加载**：位置不明先查 `DIRECTORY_MAP.md`，进入目标模块后再读直接依赖与测试；禁止默认全仓扫描或遍历构建/缓存目录。

## 3. 本仓工程约束

- **模块化单体与装配**：`internal/bootstrap/` 是唯一生产初始化入口，各进程按需装配资源并以只读 Getter（如 `database.DB()`）暴露，禁止全局可变业务状态。
- **分层边界**：Handler 负责协议收发，Service 负责业务规则，Repository 负责 `*gorm.DB` 显式 SQL 与事务；Handler/Service 不直接写 SQL，跨模块只调 Service，禁止直接访问其他模块的 Repository 或 Model。
- **数据库迁移**：统一放在 `migrations/`，须标明归属业务模块、向后兼容性与回滚方案；Analytics 查询保持只读。
- **配置与外部客户端**：运行期只读 `config/`，`config_online/` 为发布模板源（部署时经 `bin/config-check` 渲染校验）；外部 HTTP 调用收敛于 `internal/infra/client/`，业务代码不直接创建 `http.Client`。
- **协议与日志**：对外 HTTP 响应统一为 `{errcode, message, data, logid}`；日志分 `app / access / job / external / audit / panic` 六类（含 `.wf` 告警日志），严禁打印口令、密钥、Cookie 或模型提示词正文。
- **后台长任务**：定时与异步执行统一走 `internal/scheduler/` + `internal/jobs/`（`Only scheduler` 持有 Ticker），HTTP Server 不内嵌后台轮询。

## 4. 修改与验证

- 以当前代码、Schema 与 `contracts/` 为事实准绳，不修改 `web/src/generated/` 等生成产物，不覆盖他人工作区改动。
- 验证遵循最小范围原则：局部 Go 改动跑对应 package 单测（Repository 单测优先用 `go-sqlmock`）；改 `web/` 才跑前端测试；改 Schema 或契约须同步核验数据路径与跨仓消费方。
