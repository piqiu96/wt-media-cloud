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
