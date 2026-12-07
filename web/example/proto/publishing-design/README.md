# 内容运营统一工作台原型（`publishing-design/`）

承载统一导航壳（`OperationsNavigation.vue` + `routes.js`）及生产、发布、计划、作品互动与个人/桌面设置原型，所有数据均为本地隔离演示，不调用外部服务。

## 1. 核心路由与评审入口

| 模块 | 访问路径 / 参数 | 说明 |
| :--- | :--- | :--- |
| 内容生产 | `/example/operations/production/...` | `ProductionPage.vue` 挂载素材库、我的素材与成片管理 |
| 发布任务 | `/example/operations/publishing/tasks`（详情 `/:id`） | 单任务准备、16:9 与 3:4 封面校验、平台默认值模拟（`platformPublishingDefaults.js`）与只读账号抽屉 |
| 发布批次 | `/example/operations/publishing/batches`（详情 `/:id`） | 支持追加 `?review=chg107`（候选准备与缺口保存）或 `?review=chg108`（首启检查、分组并发、组间等待与暂停/终止/结束），可用 `&role=operator\|admin` 切换视角 |
| 发布计划 | `/example/operations/publishing/plans`（新建 `/new`、编辑 `/:id/edit`） | `PlanPage.vue` 挂载（本地存储键 `wt-publishing-plan-v1`）；追加 `?review=chg109` 可走查 `PL-109-PREPARE / READY / DUPLICATE / 10 / 20 / ZERO / PENDING / PAUSED / CHECK / PUBLIC / FINISH / OPERATOR` 等场景 |
| 作品与互动 | 工作台「作品列表 / 复刻任务 / 互动任务 / 评论管理」 | 爆款复刻批次联动、未回复评论筛选深链演示 |
| 个人与桌面设置 | `/example/operations/account/profile`（顶栏头像进入，加 `?review=account` 看全状态）<br>`/example/operations/desktop/settings`（侧栏左下常驻） | 复用 `../personal-settings/PersonalSettingsPage.vue`，演示比特浏览器绑定、账号资料、下载存储与本地日志 |

## 2. 验证与浏览器回归命令

在 `web/` 目录下执行：

```bash
npm run test:publishing-prototype   # 发布原型单元校验
npm run test:publishing-plan        # 发布计划原型单测
npm run test:example                # 示例工作台与链接解析测试
npm run build:example               # 独立构建检查

# Playwright 浏览器端到端回归（可追加具体用例文件名，截图通过 SCREENSHOT_DIR 输出至临时目录）
npm run test:publishing-browser
```
