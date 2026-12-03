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

所有演示数据明确标识，不填真实凭据，不连接业务服务，不将模拟结果当验收证据。starter只是起始模板；完整业务原型以对应主题的index.html为唯一当前入口。原型不等于真实业务已经完成落地。

[浏览器窗口与代理完整原型](browser-proxy/index.html)包含75个有效场景，按当前公共规范适配。只保留最终稿与必要资源，遵循[example约定](../README.md#当前稿保留)。

[统一内容运营原型](/example/operations/production/materials)包含内容生产、发布管理、作品管理、互动管理和运营工具。源码及走查见[统一原型说明](publishing-design/README.md)。[历史逐页评审](content-operations/review.html#page-review)提供既有人工评审记录和导出入口。

[社媒账号完整原型](social-accounts/index.html)为已确认 V7，重构与走查统一引用此入口。

[内容挖掘历史评审原型](content-mining/index.html)仅供追溯既有交互讨论，不是当前已确认的产品或视觉基线，也不作为新需求的实现依据。当前业务范围以 [Workspace PRD 第四章：内容挖掘](https://github.com/piqiu96/wt-media-workspace/blob/main/docs/product/prd/详细文档/第四章_内容挖掘.md) 为准；其中 AI 推荐、自动补词和自然语言目标挖掘尚未获得产品批准。
