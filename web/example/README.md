# 原型与公共组件预览（`web/example/`）

本目录维护独立运行的前端视觉参考（`common/`）与业务原型（`proto/`），不进入 Cloud / Desktop 正式构建产物。正式业务规则归 Workspace `docs/product/`，前端规范归 Workspace `docs/standards/frontend/`。

## 启动与验证

| 操作 | 命令 | 说明 |
| :--- | :--- | :--- |
| 联调预览（推荐） | 在 Workspace 执行 `python3 scripts/wt.py dev example` | 自动按仓库映射只读挂载本地 Workspace 文档 |
| 单仓预览 | 在 `web/` 执行 `npm run dev:example` | 访问 `/example/` 进入工作台；可通过 `WT_MEDIA_WORKSPACE_ROOT` 挂载本地文档 |
| 独立构建 | `npm run build:example` / `npm run preview:example -- --open /example/` | 输出至 `dist-example/` |
| 公共组件画廊 | `http://127.0.0.1:8768/example/common/` | 也可从工作台点击「公共组件画廊」 |
| 画廊浏览器走查 | `npm run test:common-browser` | 执行公共 UI 体检并保存截图 |
| 原型单测 | `npm run test:example` | 校验文档挂载解析与原型数据模型 |

> 原型仅供本地交互演示与评审，禁止发起真实业务请求、文件上传或连接正式环境 API。临时设计讨论稿仅放本机草稿目录，定稿后删除。

## 场景导航

### 公共组件画廊

[画廊说明](common/README.md)包含视觉基础、管理列表、详情页、表单与选择器、反馈与进度五个场景。画廊与正式应用直接共用 Vue 组件和主题样式。

### 内容生产
- **素材库 / 我的素材 / 成片管理**：工作台「内容生产」菜单下查看团队素材检索、个人采用状态与成片列表。

### 发布批次
- **发布任务 / 发布批次 / 发布计划**：工作台「发布管理」菜单进入，专项角色参数与复现路径见 [发布专项说明](proto/publishing-design/README.md)。

### 内容池
- **内容池 / 挖掘策略 / 挖掘任务**：工作台「内容挖掘」菜单进入，历史离线评审范围见 [内容挖掘原型说明](proto/content-mining/README.md)。
