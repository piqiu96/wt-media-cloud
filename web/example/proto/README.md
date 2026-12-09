# 业务原型目录（`proto/`）

存放各业务模块的交互原型。公共组件在运营台的「公共组件画廊」中查看，正式规范见 [Workspace 前端规范](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/README.md)。

## 目录约定

```text
example/
  common/                 正式 Vue 公共组件画廊
  proto/
    legacy-ui/            存量业务原型的私有原生控件和样式
    <业务主题>/            具体业务原型
```

- **优先复用**：新增原型使用 Vue、`src/shared/ui/` 与正式主题 Token。`legacy-ui/` 仅支持仍有原生模板的发布计划、内容生产和内容挖掘。
- **边界约束**：临时需求脑暴与讨论稿放在本机临时目录，定稿后业务规则归入 Workspace `docs/product/modules/`，本目录只保留可交互演示原型；演示入口见 [场景导航](../README.md#场景导航)。
