# 公共组件画廊

从 Workspace 运行 `python3 scripts/wt.py dev example`，或从 Cloud 的 `web/` 运行 `npm run dev:example`。打开 `http://127.0.0.1:8768/example/common/`，也可从 `/example/` 原型工作台进入「公共组件画廊」。

| 场景 | 地址参数 | 正式组件与交互 |
| :--- | :--- | :--- |
| 视觉基础 | `?scene=foundations` | 正式主题 Token、TDesign 按钮、`ResourceNameLink`、`ResourceStatusBadge` 和 `ResourceOverlay` |
| 管理列表 | `?scene=management` | `ResourcePageLayout`、`ResourceFilterBar`、TDesign Table、`ResourceSelectionToolbar`、`ResourceRowActions` 和 `ResourceEmptyState`。包含实体详情跳转、原地速览及四种空态 |
| 详情页 | `?scene=detail` | `ResourceDetailPage` 默认标题和固定底部操作。`ResourceCard` 内用 `ResourceSection`、`ResourceStatGrid`、TDesign Table 和 `ResourceDescriptions` 展示发布进度、任务、配置及记录，支持用 `ResourceId` 复制 ID、用 `ResourceNameLink` 原地速览账号 |
| 表单与选择器 | `?scene=forms` | `ResourceOverlay`、`ResourceForm`、`FormError`、`ResourceDateTime`、`ResourceRepeaterCard`、`ResourceFilterBar`、TDesign Table 和 `ResourceWizardSteps` |
| 反馈与进度 | `?scene=feedback` | `feedback.toast`、`FeedbackAlert`、`OperationProgressDialog`、危险确认、媒体轻预览和禁用原因提示 |

画廊直接引用 `src/shared/ui/`、TDesign 和正式应用样式入口，使用演示数据。新增示例时复用正式 Vue 组件，原生 HTML/CSS 仿制控件不再纳入画廊。页面规则见 [Workspace 前端规范](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/README.md)。

从 `web/` 运行 `npm run test:example` 校验原型路由，运行 `npm run test:common-browser` 走查五个场景及弹层。浏览器走查使用 Chrome，截图位于 `/tmp/wt-walkthrough/common-*.png`，索引位于 `/tmp/wt-walkthrough/index.md`。
