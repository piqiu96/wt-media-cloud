export const PublicationStatus = Object.freeze({
  Pending: "pending",
  Queued: "queued",
  Running: "running",
  Uncertain: "uncertain",
  Reviewing: "reviewing",
  Scheduled: "scheduled",
  Failed: "failed",
  Published: "published",
  Cancelled: "cancelled",
});

export const AttemptStage = Object.freeze({
  Claimed: "claimed",
  Preparing: "preparing",
  Ready: "ready",
  Submitting: "submitting",
  ConnectionLost: "connection_lost",
  Finished: "finished",
});

export const publicationStatuses = Object.freeze({
  [PublicationStatus.Pending]: "待执行",
  [PublicationStatus.Queued]: "排队中",
  [PublicationStatus.Running]: "执行中",
  [PublicationStatus.Uncertain]: "结果待确认",
  [PublicationStatus.Reviewing]: "平台审核中",
  [PublicationStatus.Scheduled]: "已定时待公开",
  [PublicationStatus.Failed]: "发布失败",
  [PublicationStatus.Published]: "已发布",
  [PublicationStatus.Cancelled]: "已终止",
});

export const attemptStageLabels = Object.freeze({
  [AttemptStage.Claimed]: "已领取",
  [AttemptStage.Preparing]: "准备资源",
  [AttemptStage.Ready]: "资源及账号已核对",
  [AttemptStage.Submitting]: "正在提交",
  [AttemptStage.ConnectionLost]: "连接中断，等待核实",
  [AttemptStage.Finished]: "执行已结束",
});

export const blockCodeLabels = Object.freeze({
  queue_capacity_full: "本机执行席位已满",
  queue_account_cooldown: "同账号冷却中",
  queue_account_risk_paused: "账号风控暂停中",
  queue_not_before: "未到最早执行时间",
  queue_batch_waiting_group: "等待批次前序组完成",
  queue_batch_paused: "所属批次已暂停",
  queue_batch_stopped: "所属批次已终止",
  queue_admission_closed: "发布派发已关闭",
  browser_profile_maintenance: "账号环境维护中",
  browser_profile_busy: "浏览器窗口占用中",
  agent_offline: "桌面端未连接",
});
