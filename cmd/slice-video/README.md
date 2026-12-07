# 视频切片库 CLI（`slice-video`）

离线切片入库工具，复用 Cloud 配置与存储凭据（不启动发现或调度循环，运行前需先完成数据库迁移）。切片参数、超时与池前缀在 `config/media/slice_library.toml` 配置，下载源片、抽帧图、音频与审核 JSON 均保存在本地运行目录。

## 常用命令

```bash
# 1. 下载候选源片并生成抽帧图（frames.jpg）与音频（audio.wav）
bin/slice-video prepare --keyword '动漫舞蹈 配乐' --count 1 --offset 0 \
  --dir /abs/path/run --report /abs/path/run/prepare.json

# 2. 根据人工/Skill 审核结论切分并发布入库
bin/slice-video publish --candidate /abs/path/run/candidate-xxx/candidate.json \
  --decision /abs/path/run/review.json --max-clips 2 \
  --report /abs/path/run/published.json

# 3. 校验切片与索引完整性（加 --source <video-ID> 仅核验单源，省略则全库核验；list 可只读列出索引）
bin/slice-video verify --report /abs/path/run/verified.json
```

## 审核与发布约束

- **审核文件（`review.json`）**：包含 `source_id`、`sha256`、`suitable`、`reviewed_seconds`、`short_title`、`reason`。`suitable=false` 时清理本地候选且不入库；通过审核的源片绑定精确字节哈希与采样区间。
- **命名与幂等**：数据库保留源片短标题与初始编码配置，切片命名为 `<title>_1.mp4`、`<title>_2.mp4`（重名自动追加源 ID 后缀）。同源同字节重试复用已有切片；同源但字节变化直接拒绝。
- **原子索引**：发布期间持有独立连接 Advisory Lock，逐片解码并读回校验 SHA256 后重建私有桶 S3 索引（索引仅存持久化对象引用，不含凭据或临时 CDN 链接）。
