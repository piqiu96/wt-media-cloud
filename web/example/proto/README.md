# 业务原型

> 本目录已迁入 Cloud。新原型参考 `common/ComponentDemo.vue`，直接使用 `src/shared/ui/` 和正式主题；以下 HTML 结构及 starter 继续服务已有原型维护。设计讨论稿只放临时工作区，不作为长期文档。最终业务规则由 Workspace PRD 维护，最终体验由本目录原型表达。

此目录保存具体业务流程的可操作HTML原型。公共视觉与交互统一参考 [common](../common/README.md)，规则引用 [frontend正式规范](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/standards/frontend/README.md)。

[打开起始页](starter.html)：一个精简资源信息区与新建Dialog，共用 `../common/example.css` 、`../common/controls.js`和 `../common/example.js`。复制到业务主题子目录时，先把公共资源路径调整为 `../../common/`，再替换标题、业务字段与场景。

## 组织方式

```text
example/
  common/                 公共参考与资源
  proto/
    starter.html          原型起始模板
    <业务主题>/
      index.html          业务原型入口
      README.md           关联正式需求、角色、场景入口与演示边界
      prototype.js        该业务特有的本地演示（确有需要时）
```

业务原型组合公共结构、扩展实际需求场景；不要每个原型重新维护颜色、基础控件和浮层。发现可复用的新模式时，先提出规范修订和公共影响，获批后写回common。业务特有权限、字段和异常语义应引用所属正式需求，不写进common。

不在本目录或业务子目录长期维护 Design 工作稿。脑爆、需求拷问、设计讨论和中间稿放本机临时目录；确认后，业务规则写回 Workspace PRD，最终视觉与交互保留在本目录的可操作原型，临时稿删除。

评审从[原型场景导航](../README.md)进入。演示使用虚构数据，仅在本地模拟操作；产品验收按对应交付记录执行。
