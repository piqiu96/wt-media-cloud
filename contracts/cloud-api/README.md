# Cloud 业务 API 契约

面向 Cloud Web 与 Desktop 前端消费方的公开 HTTPS JSON API 定义（`v1/*.openapi.yaml`）：

| 契约文件 | 职责范围 |
| :--- | :--- |
| `v1/identity.openapi.yaml` | 登录、当前会话用户、用户/角色管理与密码修改 |
| `v1/media-accounts.openapi.yaml` | 社媒账号维护、只读核验、凭据/Cookie 更新及单表批量导入（预览、串行授权与窗口占用） |
| `v1/browser-profiles.openapi.yaml` | BitBrowser Profile 分阶段扫描、确认与镜像列表 |
| `v1/proxies.openapi.yaml` | 代理台账、容量统计、Profile 绑定确认与读回解绑 |
| `v1/content-production.openapi.yaml` | 素材库、个人素材使用关系、生产合成任务及成片（含真实封面缩略图） |
| `v1/file-transfer.openapi.yaml` | 跨端文件传输任务查询与取消 |
| `v1/files.openapi.yaml` | 运营图片/视频上传、公开存储桶 URL 及兼容预览/附件下载 |
| `v1/image.openapi.yaml` | 图片资产登记、按权限/类目筛选与乐观锁维护 |
| `v1/cover-template.openapi.yaml` | 封面模板维护、基于授权底图的实际渲染及冻结封面读回 |
| `v1/publication.openapi.yaml` | 发布单任务准备、平台定时发布、执行授权、尝试记录与结果补录 |
| `v1/publication-batch.openapi.yaml` | 发布批次资源分配、候选配置保存、首启预览与原子授权、分组并发及暂停/继续/终止/结束控制 |
| `v1/publication-plan.openapi.yaml` | 发布计划渐进配置、按批启动与执行状态投影 |
| `v1/work.openapi.yaml` | 按权限隔离的作品列表及详情、作品标签、百度与 B 站指标排序、批量刷新与增量趋势 |
| `v1/work-replication.openapi.yaml` | 内外部复刻任务、素材补传、缺量处理及关联发布批次 |
| `v1/comment.openapi.yaml` | 评论列表、拉取、批量互动、AI 回复草稿与作品速览 |
| `v1/comment-template.openapi.yaml` | 团队公共与个人私有评论模板 |
| `v1/interaction-task.openapi.yaml` | 互动任务、分步回执与明细重试 |
