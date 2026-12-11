# Cloud 配置说明

运行期代码只读取 `./config`。`config_online/` 是发布模板目录，文件路径须与 `config/` 一一对应：固定配置保留 `.toml`，按环境注入的字段在 `.toml.tpl` 中使用 `{{VARIABLE}}` 占位符。发布时 `wtmctl` 渲染模板并调用 `bin/config-check` 校验通过后，才会替换版本私有 `config/`。

`internal/config` 按显式路径加载配置文件（不做目录通配扫描），新增配置文件须同步加入 `config/`、`config_online/` 及 `LoadFromDir`。

## 1. 对象存储（`storage/object_storage.toml`）

| 字段 | 说明 |
| :--- | :--- |
| `endpoint` | 存储服务主机名（不含 `http(s)://` 与 bucket 名），协议由 `use_ssl` 决定 |
| `bucket` | 当前存储桶名称（未配置真实桶时保留 `REPLACE_WITH_BUCKET` 哨兵值，首次调用快速报错） |
| `prefix` | 新对象路径前缀；已落库的完整 S3 路径不受后续前缀变更影响 |
| `presign_ttl` | 预签名下载 URL 有效期（用于私有大视频预览与下载） |
| `region` | 区域标识（服务商不要求时可留空） |
| `use_ssl` | 是否启用 HTTPS |
| `files_public_base_url` | 公开图片的 HTTPS Origin（不含路径或查询串），所有图片与缩略图直接走公开直链读取，不经 Cloud 转发 |
| `image_cache_max_age_seconds` | 图片上传至 OSS 时写入的 `Cache-Control: public, max-age=<N>` 秒数（默认 `259200`，即 3 天） |

**存储公开读与 CORS 约定**：`files_public_base_url`（如 `https://wt-media.bucket.oss.longyanyue.cn`）在简单 `GET` 上返回 `access-control-allow-origin: *`，用于前端 `<img>` 展示与 `<canvas>` 简单 CORS `GET` 裁剪/编辑；大视频通过 S3 预签名接口播放/下载。网关加固 TODO 见 `deploy/DEPLOYMENT.md`。

## 2. 凭据管理（`credentials/`）

线上凭据统一由 `config_online/credentials/*.toml.tpl` 结合服务器环境私有变量文件渲染：

- `agent.toml`、`douyin.toml`：本地保留开发配置，线上由模板渲染注入。
- `agent_token.toml`：无状态 Local Agent Token 的 HMAC 密钥；线上由 `WT_MEDIA_AGENT_TOKEN_SECRET` 注入，缺失或少于 32 字符时服务拒绝启动。
- `object_storage.toml`：已在 `.gitignore` 忽略，本地仅提交 `object_storage.toml.example`。文件缺失时服务可正常启动（方便无密钥跑单测，调用存储时返回 `ErrNotConfigured`）；若需要本地连远端存储，复制 `.example` 填入 `access_key` 与 `secret_key`（只填一半会在启动时报错）。
- `deepseek.toml`：本地已在 `.gitignore` 忽略（模板见 `.example`，建议权限 `0600`），线上由 `WT_MEDIA_DEEPSEEK_API_KEY` 渲染。缺失密钥不影响进程启动，仅生成接口拒绝调用。

## 3. AI 文案生成（DeepSeek）

`app.toml` 的 `[publication_generation]` 配置模型名（`deepseek-flash`，非思考 JSON 模式，单次上限 2048 tokens，不自动重试）、HTTPS `base_url` 与单次超时（不超过 180 秒）。客户端位于 `internal/infra/client/deepseek/`，仅由 HTTP Server 装配（Scheduler/Worker 不加载），连接取消随请求传播。日志严禁记录提示词、文案、密钥及模型原始错误响应；请求仅携带已授权素材标题与当前文本。
