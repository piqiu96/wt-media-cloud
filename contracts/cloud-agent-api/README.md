# Cloud-Agent 协议契约

供 Local Agent 与 Cloud Agent 调用的 Cloud 侧协议定义（路由前缀统一使用单数 `/api/v1/cloud-agent/publication-task` 等 Agent 专用路径，与用户端业务 API 严格隔离）。

## 1. 鉴权双模式

通过 `/api/v1/local-agent/agent-token` 将桌面用户会话置换为签名 Agent Token，按操作阶段区分校验级别：

- **Strict（严格当前会话）**：用于领取新任务、申请提交许可、恢复人工现场及上报实时核验观察，要求 Token 仍绑定当前有效桌面会话。
- **ReportSafe（安全结算）**：用于已完成或中断的原尝试结果回传、已知预留释放与回放确认，桌面会话切换不会打断在途任务的收尾上报。

## 2. 现行契约文件

| 契约文件 | 职责说明 |
| :--- | :--- |
| `v1/compatibility.openapi.yaml` | Cloud 与 Agent 运行时协议版本兼容检查 |
| `v1/agent-token.openapi.yaml` | Desktop 会话置换签名 Agent Token |
| `v1/file-transfer.openapi.yaml` | `user_download` 文件下载任务的租约领取、心跳、进度、完成与取消确认 |
| `v1/publications.openapi.yaml` | 本人发布任务与到期原稿核验的准入领取、有序进度/活动/预提交上报及 `ReportSafe` 结算（百度最低消费修订 `2026.11.25.2`，B 站能力提供方修订 `2026.11.26.2`，无预留逻辑核验与关窗前回执修订 `2026.11.30.2`） |
| `v1/work-metrics.openapi.yaml` | 本人百度及 B 站作品指标采集（90 秒租约、Strict 领取、ReportSafe 回报；百度沿用授权账号的 Profile） |
| `v1/interaction.openapi.yaml` | 本人互动步骤、评论同步、同 Profile 交接与关窗结算（`2026.12.09.1`） |
| `v1/anonymous-proxies.openapi.yaml` | 本团队健康 `anonymous_pool` 匿名采集代理池拉取（`StrictMode`，与运营号 `profile_bound` 物理隔离，`2026.12.11.1`） |

## 3. 发布准入与幂等结算要点

- **平台定时与手动发布**：`2026.12.08.2` 提供平台定时和指定任务的手动准备。Agent 显式声明 `supports_scheduled_publish: true` 后可领预约任务，手动准备由独立的本人领取接口授权。
- **人工回执**（`2026.12.09.1`）：Agent 在原投稿页观察到可信平台回执后，在同一手动交接结果包外追加 `manual_receipt`，并附已确认的关窗事实。Cloud 保留原结果和哈希，幂等记录回执并进入平台待核验状态。
- **平台能力过滤**：领取请求通过 `supported_platforms` 声明能力（省略时视为仅支持百度/百家号）；仅显式支持 B 站的消费端会分到 B 站任务，并校验冻结的空间封面摘要。
- **Profile 互斥与未达响应结算**：发布与浏览器核验共用持久化的真实 Profile 占用锁。Agent 发送领取前先落盘请求键，开窗前落盘屏障、关窗后落盘证据；若网络中断导致响应未送达本地，Agent 带原请求键发送 `settle_unreceived: true` 完成幂等冲正或重放原回执。
- **数据库加锁顺序**：准入与结算事务按 `batch -> actual Profile -> task -> attempt` 固定顺序加锁，仅对未产生授权与外部动作的数据库竞争做重试。

## 4. 互动领取与回退

- 新建互动和评论同步领取需要原桌面会话和 SQLite 已持久的 `request_key`。应答丢失且未写入本机租约时，Agent 可使用相同请求键通过 `settle_unreceived` 原子结算。Agent 在打开窗口前以原租约取得严格会话授权。窗口尚未授权的过期占用可由 worker 回收。授权后通过原租约与已核实的关窗证明结算。
- `sconf/sconf.toml` 的 `interaction.enabled_platforms` 默认为空。获授权的人工真机复核通过后显式配置已验证的平台。关闭配置后仍保留 ReportSafe 结算和未收到领取的恢复路由。
- 回退 Cloud 或 Agent 前先关闭新领取，等待本机队列结算和原窗口关闭，再在部署目标库检查 `SELECT COUNT(*) FROM publication_profile_use WHERE kind IN ('interaction','comment_sync') AND released_at IS NULL` 为 0。保留互动记录供审计；稽核未关闭记录后再回退。
