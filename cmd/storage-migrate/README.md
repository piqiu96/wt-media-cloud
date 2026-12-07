# 对象存储迁移工具（`storage-migrate`）

将历史桶中的存储引用校验并迁移至当前标准对象路径（复用 Cloud 配置与凭据，运行前需先执行数据库迁移）。

```bash
# 仅盘点数据库中的待迁移引用
go run ./cmd/storage-migrate -inventory -report /tmp/storage-inventory.json

# 校验源对象字节、大小与 SHA256（不上传、不改库）
go run ./cmd/storage-migrate -report /tmp/storage-check.json

# 执行迁移：下载至本地临时文件 -> 上传新路径 -> 读回比对 -> 切换业务引用
go run ./cmd/storage-migrate -apply -report /tmp/storage-migration.json
```

- **安全边界**：目标路径已存在不同字节内容时视为冲突并中止该条切换；迁移从不删除旧桶对象。
- **失败重试**：单条失败会导致非零退出码且不切换失败项，修复读取权限或冲突后可直接重跑；输出报告含内部存储路径，请仅保存在本机。
