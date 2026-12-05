# WT Media Cloud Linux 宝塔部署手册

部署统一由 `bin/wtmctl` 完成。`wtmctl` 不启动、停止或重启任何 Cloud 进程；Server、Worker、Scheduler、Compose Scheduler、Compose Worker 五个进程仍由宝塔管理。

## 1. 目录约定

先确定目标产品 Tag，从该版本 CI run 下载对应的 Cloud Linux 制品，上传到实际 profile 的 `deploy.output_dir` 并解压。包内 `release-info.json` 的 `product_tag` 应与目标 Tag 相同。现场以 `deploy.install_root` 下的 `releases/<产品Tag>` 保存已安装版本，`current` 指向当前版本。

## 2. TOML 变量

线上变量对象：

```text
wt-media/vars/cloud/online.toml
```

预发布变量对象：

```text
wt-media/vars/cloud/pre.toml
```

变量示例见：

```text
deploy/examples/online.toml.example
```

服务器按实际 profile 的 `deploy.variables_url_file` 保存预签名 URL 文件，变量文件位置见 `deploy.variables_file`。

`wtmctl deploy apply` 会自动远程拉取、校验和落地变量。

## 3. 部署 profile

从[字段示例](examples/online-deploy.toml.example)准备目标环境的 profile，核对 `environment`、`install_root`、`output_dir`、`service_user`、`process_manager`、变量来源和 `health_url`。后文命令在同一个 shell 执行，先设置：

- `PROFILE` 为本次有效 profile 的绝对路径，`INSTALL_ROOT` 为该文件的 `deploy.install_root`；
- `PACKAGE_DIR` 为本次已核对产品 Tag 的解压目录；
- `SITE_ORIGIN` 为现场 HTTPS 站点的公开 origin，无末尾斜线。另从 profile 取 `health_url`，用于核对服务内侧的健康应答。

`package_root` 和 `release` **不用填**：在解压包内执行 `bin/wtmctl` 时，它会从 `release-info.json` 和自身所在的 `bin/` 目录推导。只有覆盖默认位置时才需要显式设置，且必须与包一致。

## 4. 部署预检

进入解压后的 Cloud 包：

```bash
cd "${PACKAGE_DIR:?请先指定已核对的解压目录}"
```

校验 Artifact：

```bash
./bin/wtmctl artifact verify \
  --profile "${PROFILE:?请先指定目标环境的 profile}"
```

检查部署环境：

```bash
./bin/wtmctl doctor \
  --profile "$PROFILE"
```

部署预演：

```bash
./bin/wtmctl deploy plan \
  --profile "$PROFILE"
```

预演会远程拉取变量到临时文件并完成完整性、配置和包检查，不修改 `current`。

## 5. 一键部署

先由宝塔停止旧版本的 Server、Worker、Scheduler、Compose Scheduler、Compose Worker。

然后执行：

```bash
sudo ./bin/wtmctl deploy apply \
  --profile "$PROFILE"
```

`deploy apply` 依次执行：

1. 校验 Artifact 和变量 Schema。
2. 远程拉取 `online.toml`。
3. 检查 11 个变量是否完整。
4. 安装到 `releases/<tag>`。
5. 渲染并校验私有配置。
6. 执行 Migration。
7. 验证数据库结构。
8. 原子切换 `current`。
9. 输出需要由宝塔重启的进程。

它不会启动或停止任何进程。

## 6. 宝塔进程配置

五个进程的路径都指向 `current`，只需配置一次。以下 `<current>` 填现场 `deploy.install_root` 下 `current` 的绝对路径，运行用户按 profile 的 `service_user` 填写。

### 路径解析与环境变量

五个进程不再依赖启动时的工作目录。程序按以下顺序解析 Cloud 根目录（`ENV_PATH`）：

1. 绝对路径 `WT_MEDIA_CLOUD_HOME`；
2. 可执行文件所在目录的上级（`<home>/bin/<二进制>`，即使配置文件缺失也保持此根路径）；
3. 当前工作目录（本地开发）。

各子路径默认由根目录派生，并可单独覆盖：

| 用途 | 环境变量 | 默认值 |
| --- | --- | --- |
| Cloud 根目录（ENV_PATH） | `WT_MEDIA_CLOUD_HOME` | 可执行文件上级目录 |
| 配置目录 | `WT_MEDIA_CLOUD_CONFIG_PATH` | `<home>/config` |
| 日志目录 | `WT_MEDIA_CLOUD_LOG_PATH` | `<home>/logs` |
| Web 目录 | `WT_MEDIA_CLOUD_WEB_PATH` | `<home>/web` |

`WT_MEDIA_CLOUD_HOME` 如有设置必须是绝对路径；三个子路径覆盖值可使用绝对路径，或使用相对 Cloud 根目录的路径，不按进程工作目录解析。迁移命令的默认目录是 `<home>/migrations`。日志配置里的相对 `path`（例如 `app.log`）会被锚定到日志目录。因此宝塔即使从 `<home>/bin` 启动，也能找到 `config/`、`web/`、`logs/`；迁移安装目录时只需改 `WT_MEDIA_CLOUD_HOME`，或保持 `<home>/bin/<二进制>` 结构、什么都不用设。

路径在进程启动阶段初始化并保存一次，后续代码通过 `config.GetRuntimePaths()` 获取；环境变量或工作目录之后发生变化不会改变运行路径。根路径解析失败会 panic 并终止启动，尚未初始化就读取路径同样会 panic。

启动时解析出的根、配置、日志、Web 和 Migration 路径，以及配置、日志、数据库等初始化错误，写入宝塔对应进程的标准输出/错误日志。Logger 初始化后，应用事件、登录结果和鉴权拒绝写入版本目录的 `logs/app.log`（或 `WT_MEDIA_CLOUD_LOG_PATH` 指向的目录）；启动失败时应先查看宝塔 Go 项目的 `/www/wwwlogs/go/server.log`。日志不得包含口令或 Session Token。

### Server：宝塔 Go 项目


```text
项目名称：wt-media-cloud-server
项目目录：<current>
启动文件：<current>/bin/wt-media-cloud
运行用户：<service_user>
监听地址：核对版本配置 config/app.toml 的 server.http_addr 与进程实际监听
```

### Worker：宝塔进程管理器

```text
名称：wt-media-cloud-worker
工作目录：<current>
启动文件：<current>/bin/discovery-worker
运行用户：<service_user>
端口：不填写
```

### Scheduler：宝塔进程管理器

```text
名称：wt-media-cloud-scheduler
工作目录：<current>
启动文件：<current>/bin/discovery-scheduler
运行用户：<service_user>
端口：不填写
```

### Compose Scheduler：宝塔进程管理器

```text
名称：wt-media-cloud-compose-scheduler
工作目录：<current>
启动文件：<current>/bin/compose-scheduler
运行用户：<service_user>
端口：不填写
```

### Compose Worker：宝塔进程管理器

```text
名称：wt-media-cloud-compose-worker
工作目录：<current>
启动文件：<current>/bin/compose-worker
运行用户：<service_user>
端口：不填写
```

`compose-worker` 是唯一领取并执行 `compose_task` 的进程：它调用真实 FFmpeg 合成、把成片写入对象存储。没有它，合成任务只会停在排队中。

启动顺序：

```text
Server -> Worker -> Scheduler -> Compose Scheduler -> Compose Worker
```

## 7. 部署后验收

```bash
readlink -f "${INSTALL_ROOT:?请先核对部署根目录}/current"
sudo "$INSTALL_ROOT/current/bin/wtmctl" deploy verify --profile "$PROFILE"
```

检查：

- `current` 指向；
- Migration 数量；
- `admin/admin123` 登录；
- `/healthz`、`/api/v1/health`；
- `/`、`/login`；
- 未知 `/api/` 返回 404；
- 宝塔五个进程正在运行。

先将 `current/release-info.json` 的 `product_tag` 与本次部署 Tag 比对，核对服务监听与 profile 的健康探针。然后从用户网络访问站点：

```bash
curl -I "${SITE_ORIGIN:?请先核对站点配置}/home"
curl -I "$SITE_ORIGIN/login"
curl -i "$SITE_ORIGIN/api/v1/health"
curl -fsS "$SITE_ORIGIN/desktop-downloads.json"
```

正式版核对清单版本和三项公开安装包 URL，并用获准的真实账号验证登录。内侧健康而外部入口失败时，检查站点的证书及反向代理目标。登录失败按「路径解析与环境变量」定位应用日志，按请求路径查 `module=identity action=login result=failed` 或 `module=auth result=denied` 的 `reason=`。

## 8. 回退

先由宝塔停止五个进程。

确认应用与数据库兼容后执行：

```bash
sudo "$INSTALL_ROOT/current/bin/wtmctl" release rollback \
  --profile "$PROFILE" \
  --to "${OLD_TAG:?请指定已核对兼容性的旧版本 Tag}" \
  --services-stopped
```

迁移不兼容时不能只切换软链，必须恢复 MySQL 和对象存储的一致快照。
回退后按第 6 节启动现场进程，重新执行第 7 节验收。
