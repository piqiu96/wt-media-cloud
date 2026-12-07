# WT Media Cloud（Claude Code 入口）

## 项目定位

`wt-media-cloud` 是业务事实中心（Go + Hertz 模块化单体 + Vue 3），负责正式业务状态、HTTP API、数据库、云端调度/合成任务，以及供 Cloud Web 与 Desktop 共用的 `web/` 前端源码。

## 关联工程

物理路径统一由 Workspace `config/repository-map.yaml` 维护：
- `wt-media-agent`：运营电脑上的浏览器、Profile、Cookie、代理与本地文件受控执行。
- `wt-media-desktop`：Tauri 2 原生壳、系统桥、Local Agent Sidecar 生命周期与安装包。
- `wt-media-workspace`：产品、架构、跨仓契约、规范与交付控制面（不作为运行或构建依赖）。

## 接单与导航

1. 先读 [AGENT-INDEX.md](AGENT-INDEX.md) 确认本仓架构与验证约束；位置不明时查 [DIRECTORY_MAP.md](DIRECTORY_MAP.md)。
2. **L0 快路径**（单仓小 Bug、文案/样式微调、局部重构）：不建 CHG，直接定位代码并运行最小单测；或按 `.ai/WORK_STATE.md` 执行。
3. **L1 / L2 变更**：按关联 `delivery/active/<CHG>/change.md` 确定的 Cloud 范围与引用文档实施，禁止默认全仓扫描。

## 核心红线

- Cloud 不直接操作运营电脑上的浏览器、登录态或本地文件（归 Agent）。
- Vue 业务源码唯一在本仓 `web/` 维护，不在 Desktop 复制第二套前端。
- 涉及跨仓契约、系统架构或变更扩围时，先回 Workspace 更新共同定义。
