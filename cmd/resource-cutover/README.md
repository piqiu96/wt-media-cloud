# 历史存储引用清理工具（`resource-cutover`）

在获准清理旧桶遗留数据库记录时使用的一次性维护工具（仅清理数据库旧引用与已退役模板记录，从不删除远端存储对象）：

```bash
# 仅盘点并导出待清理快照（备份文件权限 0600，禁止覆盖已有文件）
go run ./cmd/resource-cutover -backup /private/new-inventory.json

# 单事务锁定、写出完整备份并删除旧记录（行数不符或存在在途合成/传输任务时自动回滚）
go run ./cmd/resource-cutover -apply -backup /private/new-before-delete.json
```

跨环境操作前，先在本地执行回滚与现网资产保护回归测试：

```bash
WT_MEDIA_TEST_LIVE_CUTOVER=1 go test ./internal/modules/production/repository \
  -run TestLiveLegacyCutoverRollbackAndCurrentAssetProtection -count=1
```
