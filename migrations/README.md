# Cloud 数据库迁移

本目录存放 MySQL 前向 Schema 迁移文件，按文件名前缀字典序执行，已应用版本记录在 `schema_migrations` 表中，重复执行自动跳过。

## 本地执行

默认连接 `config/database/primary.toml` 配置的本地稳定库 `wt_media_cloud`（若库不存在会自动创建）：

```bash
scripts/migrate.sh
```

日常开发与验收直接在 `wt_media_cloud` 上叠加可重入迁移，不要按任务新建一次性数据库。

## 编写与变更准则

1. **前向演进**：迁移系统只执行前向 `.sql`，不放置会被加载器自动执行的 `down` 文件；回滚方案通过独立测试库验证逆向 DDL 并在文档/CHG 中写明。
2. **归属与兼容**：新增迁移需明确归属业务模块（Analytics 保持只读），先部署兼容新旧结构的迁移、再上线读写新字段的代码；应用回退须早于破坏性表结构回退。
3. **数据保护**：禁止在迁移中静默丢弃无法映射的历史关联或未完结任务；外键或唯一约束冲突应在预检阶段显式阻断并人工对账。
4. **隔离验证**：涉及外键、生成列、并发乐观锁（如 `publication_attempt.revision`）或批量结构的迁移，须在临时 MySQL Schema 中验证“全新建库重放 + 存量升级”两条路径。

## 线上割接核验：发布准入闸门（`publication_admission_cutover`）

在存量环境升级包含 `20261126_117` 发布准入迁移的版本时，若存在历史核验记录（`legacy_check_count > 0`），迁移会自动关闭全局新发布准入闸门（不影响在途原尝试通过 `ReportSafe` 结算）：

1. **停旧排空**：升级前先停旧版 Cloud 领取写入，排空旧版 Agent 发布/核验任务，确认受影响的真实 BitBrowser Profile 窗口均已安全关闭（仅凭超时或调度截止时间不能视为已关窗）。
2. **核验开闸**：确认旧进程与窗口全部收敛后，在目标库记录运维核验证据（禁止写入凭据或本机隐私路径）以放开新任务准入：
   ```sql
   SELECT id, legacy_check_count, verified_at, verification_reference
   FROM publication_admission_cutover;

   UPDATE publication_admission_cutover
   SET verified_at = UTC_TIMESTAMP(6),
       verification_reference = 'verified deployment evidence reference'
   WHERE id = 1 AND verified_at IS NULL;
   ```
3. **回退前提**：若新版本已产生 v2 Profile 占用记录而需回退旧代码，须先关闭准入、排空或结算全部活跃占用，并备份批次与尝试表后再执行回退。


## 线上割接核验：`work_metric_snapshot` 可空列迁移（`20261208_133`）

`20261208_133_work_metrics_decay.sql` 对时序快照表 `work_metric_snapshot` 修改了 5 列的可空属性（`NOT NULL -> NULL`）。在 MySQL 8.0 InnoDB 下修改列可空性会触发 `ALGORITHM=COPY` 重建表并阻塞写入：

- 上线前先评估 `work_metric_snapshot` 当前行数与磁盘余量；表体量较大时应在低峰维护窗口执行，或使用 `gh-ost` / `pt-online-schema-change` 在线变更后再标记对应迁移版本。

## 回退 137（复刻发布批次来源）

优先部署保留复刻发布保护的回退版本。回退版本须保留 `source_type` 和 `replication_accounts_json` 的读取、复刻批次账号与成片配对锁定、通过复刻任务按已审阅版本启动、软预占与正式占用交接，以及在途发布结果回写。上线前在隔离库用复刻批次验证通用编辑无法换配对、通用启动被拒绝、合法的复刻启动可完成占用交接。137 的两列、约束和迁移记录随回退保留。

若只有早于 137 的 Cloud 构建可用，按以下顺序回退。

1. 先冻结发布写入。关闭通用批次配置、启动、快速发布和 Agent 新领取入口，并停止复刻 HTTP 写入和编排调度。保留支持 137 的结果回写通道，让已派发任务结算；遇到结果不明、人工处理中或未关窗的 Profile 时继续冻结，依据平台实况核对，禁止重复派发。
2. 备份并逐批对账。以 `publication_batch.source_type='replication'` 和 `work_replication_task.publication_batch_id` 双向核对，纳入已创建但尚未挂回复刻单的批次。核对明细中的账号、成片、发布任务、软预占、正式占用及公开作品。用支持 137 的受保护操作完成或取消未启动批次、收尾正式任务并确认无剩余软预占、在途尝试或待补写结果，记录每批处置结果及备份位置。来源、配对和历史结果原样保留。
3. 隔离旧构建的发布写入。旧构建会将复刻批次按普通批次处理，仅停用复刻调度仍会开放通用编辑与启动路径。先在切流层验证旧 Cloud、Worker 和 Agent 无法写入受影响批次或成片（包括直调 API、复制和定时触发）。无法证明资源级隔离时，旧版发布保持只读，直到部署保留保护的版本并完成回读核验。
