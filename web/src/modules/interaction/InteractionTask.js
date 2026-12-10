import { createApiClient } from '../../shared/api/http.js';
import { ACCOUNT_PLATFORMS } from '../../shared/utils/platforms.js';
import { canRunLocalAgent } from '../../utils.js';

export const interactionTasksPath = '/interact';
export const interactionCommentsPath = '/comments';
export const interactionPlatforms = ACCOUNT_PLATFORMS;
export const isInteractionID = value => typeof value === 'string' && /^[1-9][0-9]*$/.test(value);
export const interactionLimits = { name: 160, content: 1000, interval: 600, items: 100, steps: 8 };

export function createInteractionTaskClient({ fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ fetchImpl: fetch });
  const path = '/interaction-task';
  return {
    list: params => api.get(path, params),
    get: id => api.get(`${path}/${id}`),
    create: input => api.post(path, input),
    update: (id, input) => api.put(`${path}/${id}`, input),
    control: (id, action, revision, itemID) => api.post(
      `${path}/${id}${itemID ? `/items/${itemID}` : ''}/${action}`, { revision },
    ),
  };
}

export const interactionTaskStatuses = {
  pending: { label: '待执行', tone: 'neutral' },
  queued: { label: '排队中', tone: 'info' },
  running: { label: '执行中', tone: 'info' },
  awaiting_human: { label: '等待人工', tone: 'warning' },
  completed: { label: '已完成', tone: 'success' },
  partial_completed: { label: '部分完成', tone: 'warning' },
  failed: { label: '执行失败', tone: 'danger' },
  cancelled: { label: '已取消', tone: 'neutral' },
  abandoned: { label: '已放弃', tone: 'neutral' },
  uncertain: { label: '结果待确认', tone: 'warning' },
  skipped: { label: '已跳过', tone: 'neutral' },
};
export const interactionStatus = status => Object.hasOwn(interactionTaskStatuses, status)
  ? interactionTaskStatuses[status] : { label: status || '待执行', tone: 'neutral' };

export const interactionActionLabels = {
  first_comment: '发首评', supplement_comment: '补发评论', reply: '回复评论',
  pin: '置顶', unpin: '取消置顶', delete: '删除评论', like: '点赞',
};
export const producesComment = action => ['first_comment', 'supplement_comment', 'reply'].includes(action);
export const targetsExistingComment = action => ['reply', 'pin', 'unpin', 'delete'].includes(action);
export const isAuthorAction = action => ['like', 'favorite'].includes(action);

export function workInteractionReason(work, actor) {
  if (!work?.operator_id || String(work.operator_id) !== String(actor?.id)) return '仅作品所属运营可发起';
  if (work.work_status === 'unavailable') return '作品已下架或不可访问';
  return '';
}

/** @param {{ id: string, status: string, human_scene_open: boolean }} [item] */
export function interactionTaskActions(task, actor, item, native = false) {
  if (!canRunLocalAgent(actor) || !task) return [];
  const own = task.operator_id != null && String(task.operator_id) === String(actor.id);
  if (item?.status === 'awaiting_human' && item.human_scene_open === true) {
    return own && native ? [{ key: 'scene', label: '去处理', disabled: false, reason: '' }] : [];
  }
  const ownerReason = !task.operator_id ? '任务响应缺少归属信息' : own ? '' : '仅任务所属运营可操作';
  const labels = { edit: '编辑', start: '执行', cancel: '取消', retry: '重试', abandon: '放弃' };
  let keys = [];
  if (item) {
    if (['partial_completed', 'failed', 'awaiting_human'].includes(task.status) && item.status === 'failed') keys = ['retry', 'abandon'];
    if (task.status === 'awaiting_human' && item.status === 'awaiting_human') keys = ['retry', 'abandon'];
    if (task.status === 'awaiting_human' && item.status === 'uncertain') keys = ['abandon'];
  } else if (task.status === 'pending') keys = ['edit', 'start', 'cancel'];
  else if (task.status === 'queued') keys = ['cancel'];
  return keys.map(key => {
    const reason = ownerReason || (key === 'cancel' && task.status === 'queued' &&
      (task.completed_count > 0 || task.failed_count > 0 || task.items?.some(row => row.attempt_count > 0 || row.step_results?.length))
      ? '仅可取消尚未领取的任务' : '');
    return { key, label: labels[key], disabled: Boolean(reason), reason };
  });
}

export function buildInteractionInput(draft, requestKey, revision) {
  const name = draft.name.trim();
  if (!name) throw new Error('请输入任务名称');
  if ([...name].length > interactionLimits.name) throw new Error(`任务名称最多 ${interactionLimits.name} 个字符`);
  const interval = draft.interval_seconds;
  if (!Number.isInteger(interval) || interval < 0 || interval > interactionLimits.interval) throw new Error('请输入有效的作品间默认间隔');
  const stepInterval = draft.step_interval_seconds == null ? 3 : draft.step_interval_seconds;
  if (!Number.isInteger(stepInterval) || stepInterval < 0 || stepInterval > interactionLimits.interval) throw new Error('请输入有效的动作步默认间隔');
  if (!draft.items.length || draft.items.length > interactionLimits.items) throw new Error(`请添加 1 至 ${interactionLimits.items} 条任务明细`);
  const uniqueActions = new Set();
  const items = draft.items.map(({ work_id, actions, step_interval_seconds }, itemIndex) => {
    const id = work_id.trim();
    if (!isInteractionID(id)) throw new Error(`明细 ${itemIndex + 1}：请输入有效的作品 ID`);
    if (step_interval_seconds != null && (!Number.isInteger(step_interval_seconds) || step_interval_seconds < 0 || step_interval_seconds > interactionLimits.interval)) {
      throw new Error(`明细 ${itemIndex + 1}：请输入有效的动作间隔`);
    }
    if (!actions.length || actions.length > interactionLimits.steps) throw new Error(`明细 ${itemIndex + 1}：请添加 1 至 ${interactionLimits.steps} 个步骤`);
    const steps = [];
    for (const { action, params = {} } of actions) {
      const step = steps.length + 1;
      const label = interactionActionLabels[action];
      const fail = message => { throw new Error(`明细 ${itemIndex + 1} · 步骤 ${step}：${message}`); };
      if (!Object.hasOwn(interactionActionLabels, action)) fail('请选择互动动作');
      const input = {};
      if (producesComment(action)) {
        input.content = params.content?.trim();
        if (!input.content) fail('请输入评论正文');
        if ([...input.content].length > interactionLimits.content) fail(`评论正文最多 ${interactionLimits.content} 个字符`);
      }
      if (targetsExistingComment(action)) {
        const from = params.target_from_step;
        if (from != null) {
          if (!Number.isInteger(from) || from < 1 || from >= step || !producesComment(steps[from - 1]?.action)) fail('请选择可生成目标评论的前置步骤');
          input.target_from_step = from;
        } else {
          input.target_comment_id = params.target_comment_id?.trim();
          if (!/^[!-~]{1,255}$/.test(input.target_comment_id || '')) fail('请输入有效的平台评论 ID');
        }
      }
      if (isAuthorAction(action) || action === 'first_comment') {
        const key = `${id}/${action}`;
        if (uniqueActions.has(key)) fail(`同一作品仅可配置单次${label}`);
        uniqueActions.add(key);
      }
      steps.push(Object.keys(input).length ? { step, action, params: input } : { step, action });
    }
    return {
      work_id: id,
      actions: steps,
      ...(step_interval_seconds != null && { step_interval_seconds }),
    };
  });
  return {
    name,
    interval_seconds: interval,
    ...(draft.step_interval_seconds != null && { step_interval_seconds: stepInterval }),
    request_key: requestKey,
    items,
    ...(revision != null && { revision }),
  };
}
