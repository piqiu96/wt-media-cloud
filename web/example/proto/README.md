# 业务原型目录（`proto/`）

存放各业务模块的交互原型，公共视觉参考见 [common](../common/README.md)，正式规范见 [Workspace 前端规范](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/README.md)。

## 目录约定

```text
example/
  common/                 公共原生参考与基础样式
  proto/
    starter.html          原生 HTML 原型起始模板
    <业务主题>/            具体业务原型（Vue 挂载页面或独立 HTML + README.md）
```

- **优先复用**：新增 Vue 原型直接复用 `src/shared/ui/` 与正式主题 Token；原生 HTML 原型从 [starter.html](starter.html) 起步并调整 `../../common/` 相对引用，不重复发明基础控件与色值。
- **边界约束**：临时需求脑暴与讨论稿放在本机临时目录，定稿后业务规则归入 Workspace `docs/product/modules/`，本目录只保留可交互演示原型；演示入口见 [场景导航](../README.md#场景导航)。
