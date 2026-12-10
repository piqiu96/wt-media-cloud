import { createApiClient } from '../../shared/api/http.js';
import { ACCOUNT_PLATFORMS } from '../../shared/utils/platforms.js';
import { IdentificationStatus } from '../accounts/status.js';
import { canRunLocalAgent } from '../../utils.js';
import { platformCoverProfiles } from '../publication/platformContent.js';

export const replicationPath = '/work-replication';
export const isReplicationID = value => typeof value === 'string' && /^[1-9][0-9]*$/.test(value);
export const replicationModes = { internal: '内部同源', external: '外部链接' };
export const replicationTargetLimit = 50;
export const canWriteReplication = actor => canRunLocalAgent(actor) && Boolean(actor.team_id) && actor.status !== 'disabled';

export function createReplicationClient({ fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ fetchImpl: fetch });
  return {
    list: params => api.get(replicationPath, params),
    get: id => api.get(`${replicationPath}/${id}`),
    create: body => api.post(replicationPath, body),
    update: (id, body) => api.put(`${replicationPath}/${id}`, body),
    control: (id, action, body) => api.post(`${replicationPath}/${id}/${action}`, body),
  };
}

export function replicationRequest(input, revision, generateKey = () => crypto.randomUUID()) {
  return {
    ...JSON.parse(JSON.stringify(input)),
    ...(revision === undefined ? {} : { expected_revision: revision }),
    request_key: generateKey(),
  };
}

// 应答缺失或服务端异常时，重试必须重放完整的原始请求。
export function replicationWriteUncertain(error) {
  return !error?.status || error.status >= 500 || [408, 429].includes(error.status);
}

const badge = (label, tone = 'neutral') => ({ label, tone });
export const replicationStatuses = {
  pending: badge('待开始'),
  material_preparing: badge('素材准备中', 'info'),
  material_failed: badge('素材准备失败', 'danger'),
  composing: badge('合成与配内容中', 'info'),
  compose_partial: badge('合成缺量', 'warning'),
  publish_ready: badge('待确认发布', 'warning'),
  publishing: badge('发布中', 'info'),
  completed: badge('已完成', 'success'),
  partial_completed: badge('部分完成', 'warning'),
  failed: badge('已失败', 'danger'),
  cancelled: badge('已取消'),
};
const itemStatuses = {
  pending: badge('待开始'), queued: badge('排队中', 'info'), running: badge('执行中', 'info'),
  composing: badge('合成中', 'info'), composed: badge('合成成功', 'success'),
  compose_failed: badge('合成失败', 'danger'), prepare_failed: badge('配内容失败', 'danger'),
  publish_ready: badge('待确认发布', 'warning'), publishing: badge('发布中', 'info'),
  awaiting_human: badge('等待人工', 'warning'), uncertain: badge('结果待确认', 'warning'),
  scheduled: badge('已定时', 'info'), reviewing: badge('审核中', 'info'),
  published: badge('已公开', 'success'), failed: badge('已失败', 'danger'),
  cancelled: badge('已取消'), dropped: badge('已剔除'), abandoned: badge('已放弃'),
};
export const replicationStatus = status => Object.hasOwn(replicationStatuses, status) ? replicationStatuses[status] : badge('状态未知');
export const replicationItemStatus = item => item.status === 'pending' && isReplicationID(item.publication_task_id)
  ? badge('待执行') : Object.hasOwn(itemStatuses, item.status) ? itemStatuses[item.status] : badge('状态未知');
export function replicationStage(task) {
  if (['publish_ready', 'publishing', 'completed', 'partial_completed', 'failed'].includes(task.status)) return 2;
  if (['composing', 'compose_partial'].includes(task.status)) return 1;
  if (task.status === 'cancelled') {
    if (isReplicationID(task.publication_batch_id)) return 2;
    if (isReplicationID(task.compose_batch_id)) return 1;
  }
  return 0;
}

export function replicationCounts(task) {
  return replicationStage(task) === 2 && task.status !== 'publish_ready'
    ? `已公开 ${task.published_count}/${task.target_count}`
    : `已合成 ${task.composed_count}/${task.target_count}`;
}

export function replicationDegradeCount(task) {
  return (task.items || []).filter(row => row.status === 'composed' && isReplicationID(row.composite_output_id)).length;
}

export function replicationCompositionFailures(task) {
  return (task.items || []).filter(row => row.status === 'compose_failed' ||
    (['dropped', 'cancelled'].includes(row.status) && isReplicationID(row.compose_task_id) && !isReplicationID(row.composite_output_id))).length;
}

const stageActions = {
  pending: ['edit', 'start', 'cancel'],
  material_preparing: ['cancel'],
  material_failed: ['retry-material', 'upload-material', 'cancel'],
  compose_partial: ['degrade-to-publish', 'cancel'],
  publish_ready: ['publish', 'edit-batch'],
  publishing: ['process-batch'],
};
const actionLabels = {
  edit: '编辑', start: '执行', cancel: '取消任务', 'retry-material': '重试', 'upload-material': '上传素材',
  'retry-compose': '重试合成', 'degrade-to-publish': '降量发布', publish: '发布', 'edit-batch': '编辑', 'process-batch': '去处理',
};
export function replicationActions(task, actor, item) {
  if (!task || !canWriteReplication(actor)) return [];
  const ownership = task.operator_id === String(actor.id) ? '' : '仅任务所属运营可操作';
  const failed = row => ['compose_failed', 'prepare_failed'].includes(row?.status);
  const canRetry = task.status === 'compose_partial' && isReplicationID(item?.id) &&
    (failed(item) || item.status === 'composed' && !task.items?.some(failed));
  const keys = item ? (canRetry ? ['retry-compose'] : []) : (stageActions[task.status] || []);
  return keys.map(key => {
    let reason = ownership;
    if (!reason && !isReplicationID(task.revision)) reason = '任务版本不可用，请重新加载详情';
    if (!reason && key === 'degrade-to-publish') {
      if (isReplicationID(task.publication_batch_id)) reason = '已有关联发布批次';
      else if (Array.isArray(task.items) && !replicationDegradeCount(task)) reason = '至少需要一条成功成片';
    }
    if (!reason && ['publish', 'edit-batch', 'process-batch'].includes(key) && !isReplicationID(task.publication_batch_id)) reason = '关联发布批次尚未就绪';
    return { key, label: actionLabels[key], reason, disabled: Boolean(reason) };
  });
}

export function replicationListPrimary(task, actor) {
  const actions = replicationActions(task, actor);
  const publish = actions.find(action => action.key === 'publish');
  if (publish) return publish;
  const process = actions.find(action => action.key === 'process-batch');
  if (process) return { ...process, label: task.has_exception ? process.label : '查看批次' };
  if (['compose_partial', 'material_failed'].includes(task.status) && actions.some(action => !action.disabled)) {
    return { key: 'detail', label: '去处理', disabled: false };
  }
}

const entity = (path, key, id, extra = {}) => isReplicationID(id) ? { path, query: { ...extra, [key]: id } } : undefined;
export function replicationLinks(task, item = {}) {
  return {
    source: entity('/work', 'work_id', task.source_work_id),
    material: entity('/my-material', 'material_id', task.material_id),
    composeBatch: entity('/compose', 'batch_id', task.compose_batch_id),
    composeTask: entity('/compose', 'task_id', item.compose_task_id),
    output: entity('/finished-media', 'output_id', item.composite_output_id),
    batch: entity('/publish-batches', 'id', task.publication_batch_id, { view: 'detail' }),
    editBatch: entity('/publish-batches', 'id', task.publication_batch_id, { view: 'edit' }),
    publication: entity('/publish', 'publication_id', item.publication_task_id,
      isReplicationID(task.publication_batch_id) ? { from_batch: task.publication_batch_id } : {}),
    work: entity('/work', 'work_id', item.work_id),
  };
}

function replicationOriginQuery(query) {
  const origin = Object.fromEntries(['keyword', 'status', 'mode', 'platform', 'page', 'page_size']
    .filter(key => typeof query[key] === 'string' && query[key]).map(key => [key, query[key]]));
  if (isReplicationID(query.replication_id)) origin.replication_id = query.replication_id;
  return origin;
}

export function replicationPublicationLocation(location, origin, scroll = 0, listScroll = 0) {
  return { ...location, query: { ...location.query,
    replication_return: JSON.stringify({ query: replicationOriginQuery(origin), scroll, listScroll }),
  } };
}

export function replicationReturn(value) {
  if (typeof value !== 'string' || value.length > 4096) return null;
  try {
    const { query, scroll, listScroll } = JSON.parse(value);
    if (!query || typeof query !== 'object' || Array.isArray(query)) return null;
    const offset = number => Number.isFinite(number) && number >= 0 ? number : 0;
    return { path: replicationPath, query: replicationOriginQuery(query),
      state: { replicationScroll: offset(scroll), replicationListScroll: offset(listScroll) } };
  } catch {
    return null;
  }
}

export function replicationHttpURL(value) {
  if (!value) return '';
  try {
    const url = new URL(value);
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password ? url.href : '';
  } catch {
    return '';
  }
}

export function eligibleReplicationAccounts(accounts, form, actor, source) {
  const original = source?.platform === form.platform ? source : null;
  const seen = new Set();
  return accounts.filter(account => {
    const uid = account.platform_account_id;
    if (!isReplicationID(account.id) || !account.enabled || account.identification_status !== IdentificationStatus.Identified || !uid ||
      String(account.user_id) !== String(actor?.id) || String(account.team_id) !== String(actor?.team_id) ||
      account.platform !== form.platform || !account.category_ids?.some(id => String(id) === form.category_id) ||
      account.id === original?.media_account_id || (uid && uid === original?.platform_account_uid)) return false;
    if (seen.has(uid)) return false;
    seen.add(uid);
    return true;
  });
}

export function eligibleReplicationCover(template, category, platform) {
  const { canvas_width: width, canvas_height: height, published_config: document } = template;
  return ACCOUNT_PLATFORMS.includes(platform) && template.enabled && template.published_revision > 0 &&
    (!template.platform_codes?.length || template.platform_codes.includes(platform)) &&
    (!template.category_ids?.length || template.category_ids.includes(category)) &&
    width > 0 && height > 0 && document?.width === width && document?.height === height &&
    platformCoverProfiles(platform).some(({ aspect: [ratioWidth, ratioHeight] }) => width * ratioHeight === height * ratioWidth);
}

export function replicationDraftForm(task, sourceId) {
  const rawPreset = task?.content_preset || {};
  const coverMode = rawPreset.cover_mode === 'direct' || rawPreset.cover_mode === 'template'
    ? rawPreset.cover_mode
    : (isReplicationID(rawPreset.cover_template_id) ? 'template' : 'direct');
  return {
    name: task?.name ?? '', mode: task?.mode ?? (sourceId ? 'internal' : 'external'),
    source_work_id: task?.source_work_id ?? sourceId ?? '', source_url: task?.source_url ?? '',
    reference_title: task?.reference_title ?? '', category_id: task?.category_id ?? '', platform: task?.platform ?? '',
    compose_strategy_id: task?.compose_strategy_id ?? '', target_count: task?.target_count ?? 1,
    account_ids: [...(task?.items || [])].sort((a, b) => a.item_order - b.item_order).map(item => item.media_account_id),
    content_preset: {
      copywriting_style_id: rawPreset.copywriting_style_id || '',
      cover_mode: coverMode,
      cover_template_id: coverMode === 'template' ? (rawPreset.cover_template_id || '') : '',
      background_image_asset_id: coverMode === 'template' ? (rawPreset.background_image_asset_id || '') : '',
    },
  };
}

function validReplicationSource(value) {
  if (value.length > 2048 || /\s/.test(value) || !replicationHttpURL(value)) return false;
  const url = new URL(value);
  if (url.port || url.hash) return false;
  if (url.hostname === 'v.douyin.com') return Boolean(url.pathname.replaceAll('/', ''));
  return ['www.douyin.com', 'douyin.com'].includes(url.hostname) && /^\/video\/[^/]+\/?$/.test(url.pathname);
}

export function replicationEffectiveCoverMode(preset = {}) {
  if (preset.cover_mode === 'direct' || preset.cover_mode === 'template') return preset.cover_mode;
  return isReplicationID(preset.cover_template_id) ? 'template' : 'direct';
}

export function replicationFormErrors(form, accountIDs) {
  const errors = {};
  const { name, mode, category_id, platform, compose_strategy_id, target_count, account_ids, content_preset } = form;
  const coverMode = replicationEffectiveCoverMode(content_preset);
  if (!name.trim() || [...name.trim()].length > 60) errors.name = '请输入 1 至 60 个字符的任务名称';
  if (mode === 'external') {
    if (!validReplicationSource(form.source_url.trim())) errors.source_url = '请输入抖音作品链接或短链接';
    if ([...form.reference_title.trim()].length > 2000) errors.reference_title = '参考标题最多 2000 个字符';
  } else if (!isReplicationID(form.source_work_id)) errors.source_work_id = '请选择来源作品';
  if (!isReplicationID(category_id)) errors.category_id = '请选择类目';
  if (!ACCOUNT_PLATFORMS.includes(platform)) errors.platform = '请选择目标平台';
  if (!isReplicationID(compose_strategy_id)) errors.compose_strategy_id = '请选择合成策略';
  if (!Number.isInteger(target_count) || target_count < 1 || target_count > replicationTargetLimit) errors.target_count = `请输入 1 至 ${replicationTargetLimit} 的整数`;
  if (account_ids.length !== target_count || new Set(account_ids).size !== account_ids.length ||
    account_ids.some(id => !isReplicationID(id) || !accountIDs.includes(id))) errors.account_ids = '请为每条目标成片选择一个不同的可用账号';
  if (!content_preset.copywriting_style_id?.trim() || content_preset.copywriting_style_id.length > 64) errors.copywriting_style_id = '请选择 AI 文案风格';
  if (coverMode === 'template') {
    if (!isReplicationID(content_preset.cover_template_id)) errors.cover_template_id = '请选择封面模板';
    if (content_preset.background_image_asset_id && !isReplicationID(content_preset.background_image_asset_id)) {
      errors.background_image_asset_id = '请选择有效的图片库底图';
    }
  }
  return errors;
}

export function replicationStartedToast(h, onOpen) {
  return () => h('span', { class: 'replication-toast-inline' }, [
    '已开始复刻，后台正在准备素材与合成 ',
    h('button', {
      type: 'button',
      class: 'replication-toast-link',
      onClick: onOpen,
    }, '查看进度'),
  ]);
}

export function replicationInput(form, { startImmediately = false } = {}) {
  const { name, mode, category_id, platform, compose_strategy_id, target_count, account_ids, content_preset } = form;
  const reference = form.reference_title.trim();
  const coverMode = replicationEffectiveCoverMode(content_preset);
  const preset = {
    copywriting_style_id: content_preset.copywriting_style_id,
    cover_mode: coverMode,
    ...(coverMode === 'template' ? {
      cover_template_id: content_preset.cover_template_id,
      ...(isReplicationID(content_preset.background_image_asset_id) ? { background_image_asset_id: content_preset.background_image_asset_id } : {}),
    } : {}),
  };
  return {
    name: name.trim(), mode,
    ...(mode === 'internal' ? { source_work_id: form.source_work_id } : {
      source_url: form.source_url.trim(), ...(reference ? { reference_title: reference } : {}),
    }),
    category_id, platform, compose_strategy_id, target_count, account_ids: [...account_ids], content_preset: preset,
    ...(startImmediately ? { start_immediately: true } : {}),
  };
}
