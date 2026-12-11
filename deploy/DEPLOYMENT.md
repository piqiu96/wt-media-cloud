# WT Media Cloud Linux 宝塔部署手册

部署统一由包内 `bin/wtmctl` 完成预检、配置渲染、数据库迁移与 `current` 软链切换；`wtmctl` 不启停进程，五个常驻进程统一由宝塔面板管理。

## 1. 目录与制品约定

确定目标产品 Tag 后，从对应版本 CI 下载 Cloud Linux 制品，上传至 profile 配置的 `deploy.output_dir` 并解压，确认包内 `release-info.json` 的 `product_tag` 与目标 Tag 一致。安装根目录 `deploy.install_root` 下以 `releases/<Tag>` 存放各版本，`current` 软链指向当前生效版本。

## 2. 环境私有变量

- 线上变量对象：`wt-media/vars/cloud/online.toml`
- 预发布变量对象：`wt-media/vars/cloud/pre.toml`
- 变量模板示例：`deploy/examples/online.toml.example`

服务器按 profile 的 `deploy.variables_url_file` 保存预签名 URL 文件，落地位置见 `deploy.variables_file`。执行 `wtmctl deploy apply` 时会自动拉取、校验并渲染配置。

## 3. 准备部署 Profile 与 Shell 变量

参照 [online-deploy.toml.example](examples/online-deploy.toml.example) 配置目标环境 profile（核对 `environment`、`install_root`、`output_dir`、`service_user`、`process_manager`、变量来源与 `health_url`）。在同一终端设置：

- `PROFILE`：有效 profile 的绝对路径
- `INSTALL_ROOT`：profile 中的 `deploy.install_root`
- `PACKAGE_DIR`：已核对 Tag 的制品解压目录
- `SITE_ORIGIN`：公开 HTTPS 站点根地址（无末尾斜线）

> 在解压包内执行 `./bin/wtmctl` 时会自动推导 `package_root` 与 `release`，无需手工填写。

## 4. 部署预检

```bash
cd "${PACKAGE_DIR:?请先指定已核对的解压目录}"
./bin/wtmctl artifact verify --profile "${PROFILE:?请先指定目标环境的 profile}"
./bin/wtmctl doctor --profile "$PROFILE"
./bin/wtmctl deploy plan --profile "$PROFILE"
```

`deploy plan` 仅在临时目录演练变量拉取、配置渲染与包完整性校验，不修改 `current`。

## 5. 执行部署

先在宝塔面板停止全部 5 个进程（Server、Worker、Scheduler、Compose Scheduler、Compose Worker），再执行：

```bash
sudo ./bin/wtmctl deploy apply --profile "$PROFILE"
```

该命令依次完成：制品与变量校验 $\rightarrow$ 拉取环境 TOML（核对 11 项必填变量）$\rightarrow$ 安装至 `releases/<tag>` $\rightarrow$ 渲染并用 `config-check` 校验私有配置 $\rightarrow$ 执行数据库迁移与结构校验 $\rightarrow$ 原子切换 `current` 软链。

## 6. 宝塔进程配置与路径解析

五个进程均指向 `<current>`（即 `<INSTALL_ROOT>/current`），只需首次配置：

| 宝塔类型 | 名称 | 启动文件 | 备注 |
| :--- | :--- | :--- | :--- |
| Go 项目 | `wt-media-cloud-server` | `<current>/bin/wt-media-cloud` | 监听地址与 `config/app.toml` 的 `server.http_addr` 一致 |
| 进程管理器 | `wt-media-cloud-worker` | `<current>/bin/discovery-worker` | 不填端口 |
| 进程管理器 | `wt-media-cloud-scheduler` | `<current>/bin/discovery-scheduler` | 不填端口 |
| 进程管理器 | `wt-media-cloud-compose-scheduler` | `<current>/bin/compose-scheduler` | 不填端口 |
| 进程管理器 | `wt-media-cloud-compose-worker` | `<current>/bin/compose-worker` | 调用 FFmpeg 合成视频并写入对象存储 |

启动顺序：`Server -> Worker -> Scheduler -> Compose Scheduler -> Compose Worker`（运行用户均按 `service_user` 填写）。

### 运行路径环境变量

进程启动时一次性解析根目录（`WT_MEDIA_CLOUD_HOME` 绝对路径 $\rightarrow$ `<home>/bin/<二进制>` 上级 $\rightarrow$ 当前工作目录），默认派生子路径：

| 用途 | 环境变量 | 默认值 |
| :--- | :--- | :--- |
| Cloud 根目录 | `WT_MEDIA_CLOUD_HOME` | 可执行文件上级目录 |
| 配置目录 | `WT_MEDIA_CLOUD_CONFIG_PATH` | `<home>/config` |
| 日志目录 | `WT_MEDIA_CLOUD_LOG_PATH` | `<home>/logs` |
| Web 目录 | `WT_MEDIA_CLOUD_WEB_PATH` | `<home>/web` |

初始化阶段的错误写入宝塔标准输出日志（如 `/www/wwwlogs/go/server.log`）；Logger 就绪后业务与鉴权日志写入 `logs/app.log`。

## 7. 部署后验收

```bash
readlink -f "${INSTALL_ROOT:?请先核对部署根目录}/current"
sudo "$INSTALL_ROOT/current/bin/wtmctl" deploy verify --profile "$PROFILE"
```

确认内侧探针、Migration 数量与 5 个宝塔进程正常后，从外部网络校验公网入口：

```bash
curl -I "${SITE_ORIGIN:?请先核对站点配置}/home"
curl -I "$SITE_ORIGIN/login"
curl -i "$SITE_ORIGIN/api/v1/health"
curl -fsS "$SITE_ORIGIN/desktop-downloads.json"
```

正式环境需进一步核对桌面安装包下载清单与真实账号登录。

## 8. 版本回退

先由宝塔停止 5 个进程，确认旧版本应用与当前数据库 Schema 兼容后执行：

```bash
sudo "$INSTALL_ROOT/current/bin/wtmctl" release rollback \
  --profile "$PROFILE" \
  --to "${OLD_TAG:?请指定已核对兼容性的旧版本 Tag}" \
  --services-stopped
```

若数据库迁移不向后兼容，禁止仅切换软链，须先恢复 MySQL 与对象存储的一致性快照。回退后按第 6、7 节重启进程并重新验收。

## 9. OSS 公开域网关加固（TODO · 按需启用）

当前 `wt-media.bucket.oss.longyanyue.cn` 公开域已对简单 `GET` 返回 `access-control-allow-origin: *`，满足全站图片直连展示与 `<canvas>` 裁剪/模板编辑。后续对外放量或出现异常刷流时，可在 Nginx 公开域 `server` 块追加以下规则（不影响大视频通过 `s3.oss.longyanyue.cn` 预签名正常播放与下载）：

```nginx
# 1. 屏蔽大视频前缀匿名读（大视频统一经 Cloud 15 分钟预签名直连 s3.oss.longyanyue.cn）
location ^~ /media-ku/material/          { return 403; }
location ^~ /media-ku/finalVideo/        { return 403; }
location ^~ /file-ku/files/upload/video/ { return 403; }
location ^~ /file-ku/video-slices/       { return 403; }

# 2. 按需启用单 IP 限速（http 块声明 zone，server/location 块启用）
# limit_req_zone $binary_remote_addr zone=oss_img:10m rate=30r/s;
# limit_req zone=oss_img burst=60 nodelay;
```

如需一次性清理旧 `data` 桶历史遗留库记录，请核对备份后执行 `scripts/cleanup_legacy_data_bucket.sql`。
