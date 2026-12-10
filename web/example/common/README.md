# 公共组件画廊

从 Workspace 运行 `python3 scripts/wt.py dev example`，或从 Cloud 的 `web/` 运行 `npm run dev:example`。打开 `http://127.0.0.1:8768/example/common/`，也可从 `/example/` 原型工作台进入「公共组件画廊」。

| 场景 | 地址参数 | 正式组件与交互 |
| :--- | :--- | :--- |
| 视觉基础 | `?scene=foundations` | 正式主题、字号与字重样例。页面、弹层和分块标题用 `500`，正文、字段标签、表头和筛选标签用 `400` |
| 管理列表 | `?scene=management` | `ResourcePageLayout`、`ResourceFilterBar`、TDesign Table、`ResourceSelectionToolbar`、`ResourceRowActions` 和 `ResourceEmptyState`。包含实体详情跳转、原地速览及四种空态 |
| 详情页 | `?scene=detail` | 页头只显示「发布批次详情」，底栏固定为「返回／编辑」。第一张白卡呈现双列基础配置和批次状态，长字段跨整行，卡底浅灰条展示审计信息。第二张白卡展示发布进度和任务。批次 ID 可复制，账号可原地速览 |
| 表单与选择器 | `?scene=forms` | 短表单、嵌套抽屉、素材选择器及 `ResourceWizardSteps`。向导顶部用白卡步骤条，支持回跳已完成步骤，末步分别保存草稿或正式保存。发布引导及结果使用浏览器会话内的演示数据 |
| 反馈与进度 | `?scene=feedback` | 顶部唯一 `FeedbackAlert` 展示整页加载失败和「重试」，恢复后可查看 Toast、批量进度、危险确认和媒体轻预览 |

画廊直接引用 `src/shared/ui/`、TDesign 和正式应用样式入口，使用演示数据。新增示例时复用正式 Vue 组件，原生 HTML/CSS 仿制控件不再纳入画廊。页面规则见 [Workspace 前端规范](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/README.md)。

`ResourceWizardSteps` 默认允许回跳当前步骤之前的步骤，点击时发出 `step-change` 及从 `0` 起算的索引。完整对象的编辑页可用 `allow-step-jump="all"` 开放所有其他步骤，纯展示可传 `:allow-step-jump="false"`。

从 `web/` 运行 `npm run test:example` 校验原型路由，运行 `npm run test:common-browser` 走查五个场景及弹层。浏览器走查使用 Chrome，截图位于 `/tmp/wt-walkthrough/common-*.png`，索引位于 `/tmp/wt-walkthrough/index.md`。
