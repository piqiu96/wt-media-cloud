# Cloud 脚本索引

本目录按用途组织开发与验证脚本；本地进程启停统一收口在 [`../bin/control.sh`](../bin/control.sh)，连接与端口参数统一以 `config/` 为准。

## 现有脚本分类

| 类别 | 用途 | 脚本 |
| :--- | :--- | :--- |
| 进程控制 | 本地服务启停与状态探活 | [`../bin/control.sh`](../bin/control.sh) |
| 开发构建 | 初始化、编译、数据库迁移、测试 | `bootstrap.sh`、`build.sh`、`migrate.sh`、`test.sh` |
| 验证检查 | 健康探针与控制入口契约校验 | `test.sh`、`verify-health.sh`、`verify/test-control.sh` |
| 共享环境 | 供上述脚本 `source` 的公共变量（不可单独执行） | `local-env.sh` |

## 新增脚本放置规则

- 新增开发辅助脚本放入 `scripts/dev/`；新增验证/验收脚本放入 `scripts/verify/`。
- 进程启停与探活脚本只放入 `bin/`，根目录下既有平铺脚本保持原路径不搬迁。
- `verify/test-control.sh` 由 `test.sh` 在单测后调用，输出行必须保持 `[control]` 前缀，避免干扰日志解析器对 Go `ok/FAIL` 与 Vitest 统计的匹配。

## 脚本级环境变量与多进程说明

- **脚本覆盖变量**：`WT_MEDIA_CLOUD_PID_FILE`、`WT_MEDIA_CLOUD_LOG_FILE`、`WT_MEDIA_CLOUD_BINARY_FILE`、`WT_MEDIA_CLOUD_GOPATH`、`WT_MEDIA_CLOUD_HTTP_ADDR`（仅控制脚本探针地址）。
- **独立后台进程**：`cmd/server` 仅启动 HTTP API，不内置后台轮询。内容发现（`cmd/discovery-scheduler`、`cmd/discovery-worker`）与视频合成（`cmd/compose-scheduler`、`cmd/compose-worker`）均为独立进程；如需在测试中立即触发一次到期发现扫描，可调用管理员接口 `POST /api/v1/discovery-scheduler/run-due`。
