# 公共视觉与交互参考（`common/`）

本目录提供前端规范的可操作参考实现，供原型评审与结构复用；新增正式页面与 Vue 原型优先直接使用 `src/shared/ui/` 与正式主题样式。

- **设计协同流程**：[flow-design Skill](https://github.com/piqiu96/wt-media-workspace/blob/main/skills/flow-design/SKILL.md)
- **前端规范入口**：[前端规范索引](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/README.md)（[视觉与基础样式](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/visual-tokens.md) · [页面与容器布局](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/page-layout.md) · [交互与状态反馈](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/interaction-feedback.md)）
- **本地参考页**：[index.html](index.html) · [HTML 原型起始模板](../proto/starter.html)

## 1. 目录文件与原生 HTML 引用

| 文件 | 职责 |
| :--- | :--- |
| `index.html` | 七组公共页面/弹窗模式与模板参考（无构建依赖，可直接用浏览器打开） |
| `example.css` | 示例设计 Token、间距密度、堆叠筛选（`ex-filters-stacked`）与表格样式 |
| `controls.js` | 原生 `select` 浮层增强与更多操作菜单（动态插入节点后调用 `WTControls.enhance(container)`） |
| `example.js` | 本地导航、筛选计数、表单校验与状态切换演示脚本（严禁引入正式 Runtime） |

HTML 业务原型引用方式（位于 `proto/<主题>/index.html` 时）：

```html
<link rel="stylesheet" href="../../common/example.css">
<script src="../../common/controls.js" defer></script>
<script src="../../common/example.js" defer></script>
```

## 2. 七组参考模式索引

| 模式入口 | 覆盖场景 | 对应规范卡 |
| :--- | :--- | :--- |
| [资源列表](index.html#list) | 上置筛选、`details` 高级筛选展开、勾选工具栏、行内最多 5 项操作、紧凑无跳页分页 | [page-layout.md](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/page-layout.md) |
| [自适应详情](index.html#details) | 容器查询驱动的键值排布（800 / 560 / 380px）与内嵌关系表 | [page-layout.md](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/page-layout.md) |
| [新建与编辑](index.html#forms) | 短表单 Dialog（560 / 640px）、长配置 Drawer（800px）、字段校验与输入保留 | [page-layout.md](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/page-layout.md) |
| [选择与确认](index.html#overlays) | 资源选择弹窗（960px）、空态（560px）、嵌套详情返回与风险确认 | [interaction-feedback.md](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/interaction-feedback.md) |
| [反馈与空态](index.html#feedback) | 帮助提示（`ResourceFieldHelp`）、空资源、筛选无匹配、无权限与加载失败 | [interaction-feedback.md](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/interaction-feedback.md) |
| [批量过程与结果](index.html#batch) | 处理中禁关保护、互斥结果计数、仅失败项重试与未知结果核实 | [interaction-feedback.md](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/interaction-feedback.md) |
| [视觉基础](index.html#foundations) | 色板、字阶、36px 表单控件、32px 行操作与按钮层级 | [visual-tokens.md](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/visual-tokens.md) |

## 3. 共享 Vue 页面与媒体组件（`src/shared/`）

正式应用与 Vue 原型共用同一套公共组件与 `src/shared/styles/` 样式：

| 组件 / 样式 | 用途要点 |
| :--- | :--- |
| `ResourcePageHeader` / `ResourceFilterBar` / `ResourceAdvancedToggle` / `ResourceRowActions` | 标准列表页头、筛选栏、独立一行的高级筛选折叠及行操作收纳（配合 `resource-list.css`、`resource-data-table.css`） |
| `ResourceEditorPage` / `ResourceDetailPage` | 整页新建/编辑与只读详情外壳；顶部单一标题，动态吸底操作栏跟随正文容器宽度（不遮挡侧栏，内置左侧“返回”） |
| `ResourceSection` / `ResourceDescriptions` / `ResourceProgress` / `ResourceNotice` | 白卡详情分区、自适应键值网格、进度条与紧凑页内提醒条 |
| `ResourceOverlay` / `ResourceWizardSteps` | 标准档位弹窗（560 / 640 / 960px）与多阶段向导步骤条 |
| `media/ImageEditor.vue` / `media/MediaPreview.vue` | 无业务耦合的画布图层/文字排版编辑器（溢出阻止导出 PNG）与多尺寸成品图片预览 |
