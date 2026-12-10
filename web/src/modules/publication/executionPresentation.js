import { PublicationStatus, publicationStatuses } from './status.js';
export const executionPhase = value => ({ claimed: '已领取任务', preparing: '准备资源', ready: '资源及账号已核对', submitting: '正在提交', awaiting_human: '等待人工', connection_lost: '连接中断，等待核实', finished: '执行已结束' })[value] || '等待执行器反馈';
const activityLabels = {
  download_video: '正在下载成片', download_cover: '正在下载封面', check_account: '正在核对发布账号',
  upload_video: '正在上传成片', fill_form: '正在填写发布信息',
};

export function currentPublicationProgress(task, attempt) {
  if (!task) return null;
  if (task.status === PublicationStatus.Scheduled) {
    return { label: publicationStatuses[task.status], timeLabel: '预约公开时间', at: task.scheduled_publish_at };
  }
  if (task.status === PublicationStatus.Reviewing) {
    if (task.manual_check_requested_at) {
      return { label: '正在查询原稿', timeLabel: '核验发起', at: task.manual_check_requested_at };
    }
    const label = task.check_retry_available ? '原稿核验未完成' : '已收到投稿回执，等待平台审核';
    return task.check_retry_available
      ? { label, timeLabel: '最近核验', at: task.last_checked_at }
      : { label, timeLabel: '开始等待', at: task.accepted_at };
  }
  const stage = task.execution_stage;
  if (task.status === PublicationStatus.Running || task.status === PublicationStatus.AwaitingHuman) {
    const steps = attempt?.steps || [];
    const latest = steps.at(-1);
    const activity = activityLabels[latest?.report?.activity];
    if (activity && attempt.stage === stage) {
      return { label: activity, timeLabel: '阶段开始', at: latest.at };
    }
    const at = latest?.report?.stage === stage ? latest.at : stage === 'claimed' ? attempt?.started_at : null;
    const label = stage ? executionPhase(stage) : publicationStatuses[task.status];
    return { label, timeLabel: '阶段开始', at };
  }
  if (task.status === PublicationStatus.Queued) {
    return { label: '等待开始发布', timeLabel: '最早执行', at: task.not_before };
  }
  const at = task.status === PublicationStatus.Published ? task.published_at : attempt?.finished_at;
  return { label: publicationStatuses[task.status] || task.status, timeLabel: '结束时间', at };
}

export function executionVerification(attempt) {
  try { const value = JSON.parse(attempt.resolution_note || 'null'); return value && typeof value === 'object' ? value : null; } catch { return null; }
}
function isConfirmedPublishedAttempt(attempt, task) {
  return task?.status === PublicationStatus.Published && task.current_attempt_id != null &&
    attempt.id != null && String(task.current_attempt_id) === String(attempt.id);
}
export function executionResult(attempt, task) {
  if (isConfirmedPublishedAttempt(attempt, task)) return { label: publicationStatuses[PublicationStatus.Published], tone: 'success' };
  if (attempt.resolved_at && executionVerification(attempt)?.conclusion === 'failed') return { label: '已核实未发布', tone: 'danger' };
  const status = attempt.result_status || (attempt.status === 'interrupted' ? 'uncertain' : attempt.stage === 'awaiting_human' ? 'awaiting_human' : attempt.status === 'running' ? 'running' : 'uncertain');
  return { label: publicationStatuses[status] || '结果待确认', tone: { scheduled: 'info', reviewing: 'warning', failed: 'danger', uncertain: 'warning', awaiting_human: 'warning', running: 'info', published: 'success' }[status] || 'warning' };
}
export function executionSummary(attempt, task) {
  if (isConfirmedPublishedAttempt(attempt, task)) return '已确认发布成功。';
  if (attempt.resolved_at && executionVerification(attempt)?.conclusion === 'failed') return executionVerification(attempt)?.evidence?.reason || '人工已核实未发布。';
  if (attempt.error_code === 'PREPARATION_ONLY_NOT_SUBMITTED') return '执行结束，未上传、未投稿';
  if (attempt.error_message) return attempt.error_message;
  const result = executionResult(attempt).label;
  if (result === publicationStatuses[PublicationStatus.Scheduled]) return '平台已受理预约，等待公开核验。';
  if (result === '平台审核中') return '平台已接收，正在审核；尚未确认公开。';
  if (result === '已发布') return '已确认发布成功。';
  if (result === '结果待确认') return '结果尚未确认，请先核实，避免重复发布。';
  return executionPhase(attempt.stage);
}
export function executionTimeline(attempt, task) {
  const steps = (Array.isArray(attempt.steps) ? [...attempt.steps] : []).sort((a, b) => Number(a.seq) - Number(b.seq));
  const events = steps.filter(step => !step.report?.activity && step.report?.stage !== 'finished').map(step => ({ key: `step-${step.seq}`, at: step.at, label: step.label || executionPhase(step.report?.stage), tone: ['awaiting_human', 'connection_lost'].includes(step.report?.stage) ? 'warning' : 'success' }));
  // A completed attempt is not itself proof of submission or publication.
  if (attempt.finished_at || attempt.error_message) events.push({ key: 'result', at: attempt.finished_at || attempt.heartbeat_at, label: executionSummary({ ...attempt, resolved_at: null, resolution_note: null }), tone: executionResult({ ...attempt, resolved_at: null, resolution_note: null }).tone });
  else if (events.length) events.at(-1).tone = executionResult(attempt).tone;
  if (task?.last_checked_at && attempt.result_status !== PublicationStatus.Published && isConfirmedPublishedAttempt(attempt, task)) {
    events.push({ key: 'publication-confirmed', at: task.last_checked_at, label: executionSummary(attempt, task), tone: 'success' });
  }
  return events;
}
export function executionCoverName(attempt, task) {
  const snapshot = attempt.input_snapshot?.content;
  if (!snapshot?.cover_file_id) return '—';
  if (String(snapshot.cover_file_id) === String(task.content?.cover_file_id) && task.resources?.cover_name) return task.resources.cover_name;
  return `文件 ID：${snapshot.cover_file_id}`;
}
