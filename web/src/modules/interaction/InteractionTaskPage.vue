<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { createSessionClient } from '../../shared/api/session.js';
import { platformLabel, platformOptions } from '../../shared/utils/platforms.js';
import { useAutoRefresh } from '../../shared/utils/useAutoRefresh.js';
import { canRunLocalAgent } from '../../utils.js';
import { formatPublicationTime as formatTime } from '../publication/dateTime.js';
import ResourceAuditStrip from '../../shared/ui/resource/ResourceAuditStrip.vue';
import ResourceCard from '../../shared/ui/resource/ResourceCard.vue';
import ResourceDescriptions from '../../shared/ui/resource/ResourceDescriptions.vue';
import ResourceDetailPage from '../../shared/ui/resource/ResourceDetailPage.vue';
import ResourceEmptyState from '../../shared/ui/resource/ResourceEmptyState.vue';
import ResourceFilterBar from '../../shared/ui/resource/ResourceFilterBar.vue';
import ResourceNameLink from '../../shared/ui/resource/ResourceNameLink.vue';
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue';
import ResourcePageHeader from '../../shared/ui/resource/ResourcePageHeader.vue';
import ResourceRowActions from '../../shared/ui/resource/ResourceRowActions.vue';
import ResourceSection from '../../shared/ui/resource/ResourceSection.vue';
import ResourceStatusBadge from '../../shared/ui/resource/ResourceStatusBadge.vue';
import { opColumnWidth } from '../../shared/ui/resource/opColumnWidth.js';
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue';
import { feedback } from '../../shared/ui/feedback/index.js';
import { handleInteractionHuman, nativeInteractionDesktop } from './InteractionScene.js';
import InteractionSavedGuide from './InteractionSavedGuide.vue';
import InteractionTaskEditor from './InteractionTaskEditor.vue';
import {
  createInteractionTaskClient, interactionActionLabels, interactionPlatforms, interactionStatus,
  interactionTaskActions, interactionTaskStatuses, isInteractionID,
} from './InteractionTask.js';

const client = createInteractionTaskClient(), session = createSessionClient();
const route = useRoute(), router = useRouter();
const actor = ref(null), actorError = ref('');
const canCreate = computed(() => canRunLocalAgent(actor.value));
const blank = () => ({ status: '', platform: '' });
const filters = ref(blank()), applied = ref(blank());
const rows = ref([]), total = ref(0), page = ref(1), pageSize = ref(10);
const listLoading = ref(false), listError = ref(null);
const requestedID = ref(''), detail = ref(null), detailLoading = ref(false), detailError = ref('');
const editing = ref(false), editingTask = ref(null), savedGuide = ref(null), busy = ref(false);
const humanScene = ref(null), humanError = ref('');
const pageRoot = ref(null);
let listScroll = 0, listSequence = 0, detailSequence = 0, disposed = false;
const filterActive = computed(() => Object.values(applied.value).some(Boolean));
const statusOptions = ['pending', 'queued', 'running', 'awaiting_human', 'completed', 'partial_completed', 'failed', 'cancelled']
  .map(value => ({ value, label: interactionTaskStatuses[value].label }));
const platforms = platformOptions(interactionPlatforms);
const columns = [
  { colKey: 'id', title: '任务 ID', width: 150, ellipsis: true },
  { colKey: 'name', title: '任务名称', ellipsis: true, minWidth: 180 },
  { colKey: 'platform', title: '平台', width: 90 },
  { colKey: 'status', title: '状态', width: 136 },
  { colKey: 'progress', title: '成功 / 总数', width: 115 },
  { colKey: 'created_at', title: '创建时间', width: 170 },
  { colKey: 'op', title: '操作', width: opColumnWidth(['详情', '编辑', '执行', '取消'], { variant: 'text' }) + 24, fixed: 'right' },
];
const itemColumns = [
  { colKey: 'id', title: '明细 ID', width: 135, ellipsis: true },
  { colKey: 'work_id', title: '作品 ID', width: 150 },
  { colKey: 'steps', title: '执行步骤及结果', minWidth: 260 },
  { colKey: 'status', title: '状态', width: 136 },
  { colKey: 'attempt_count', title: '尝试次数', width: 96 },
  { colKey: 'op', title: '操作', width: opColumnWidth(['重试', '放弃'], { variant: 'text' }), fixed: 'right' },
];
const detailColumns = computed(() => canCreate.value ? itemColumns : itemColumns.slice(0, -1));

async function loadActor() {
  actorError.value = '';
  try {
    const user = await session.me();
    if (!disposed) actor.value = user;
  } catch (e) {
    if (!disposed) actorError.value = e.message;
  }
}
async function loadList(quiet = false) {
  const sequence = ++listSequence;
  if (!quiet) listLoading.value = true;
  try {
    const result = await client.list({ ...applied.value, page: page.value, page_size: pageSize.value });
    if (disposed || sequence !== listSequence) return;
    rows.value = result.items;
    total.value = result.total;
    listError.value = null;
  } catch (e) {
    if (!disposed && sequence === listSequence && !quiet) listError.value = e;
  } finally {
    if (!disposed && sequence === listSequence && !quiet) listLoading.value = false;
  }
}
function query() {
  page.value = 1;
  applied.value = { ...filters.value };
  return loadList();
}
function reset() {
  filters.value = blank();
  return query();
}
function changePage(value) {
  page.value = value.current;
  pageSize.value = value.pageSize;
  return loadList();
}
function applyDetail(task) {
  if (requestedID.value === task.id) detail.value = task;
  rows.value = rows.value.map(row => row.id === task.id ? { ...row, ...task, items: undefined } : row);
}
async function loadDetail(id, quiet = false) {
  const sequence = ++detailSequence;
  if (!quiet) {
    detailLoading.value = true;
    detailError.value = '';
  }
  try {
    const task = await client.get(id);
    if (disposed || sequence !== detailSequence || requestedID.value !== id) return;
    applyDetail(task);
  } catch (e) {
    if (!disposed && sequence === detailSequence && !quiet) detailError.value = e.message;
  } finally {
    if (!disposed && sequence === detailSequence && !quiet) detailLoading.value = false;
  }
}
function openDetail(id) {
  if (!isInteractionID(id)) return;
  if (requestedID.value !== id) detail.value = null;
  requestedID.value = id;
  return loadDetail(id);
}
function closeDetail() {
  detailSequence++;
  requestedID.value = '';
  detail.value = null;
  detailError.value = '';
  detailLoading.value = false;
}
function back() {
  closeDetail();
  if (route.query.interaction_task_id) {
    const { interaction_task_id, ...query } = route.query;
    void router.replace({ path: route.path, query });
  }
}
watch(() => Boolean(requestedID.value), async (opened) => {
  const container = pageRoot.value?.closest('.content-area');
  if (opened) listScroll = container?.scrollTop || 0;
  await nextTick();
  if (!disposed && container) container.scrollTop = opened ? 0 : listScroll;
});
watch(requestedID, () => { humanScene.value = null; });
watch(() => route.query.interaction_task_id, (id, previous) => {
  if (isInteractionID(id)) void openDetail(id);
  else if (previous) closeDetail();
}, { immediate: true });
useAutoRefresh(() => requestedID.value ? loadDetail(requestedID.value, true) : loadList(true), {
  shouldSkip: () => editing.value || busy.value || detailLoading.value || listLoading.value ||
    Boolean(humanScene.value || listError.value || detailError.value),
});
onMounted(() => { void loadActor(); void loadList(); });
onBeforeUnmount(() => { disposed = true; });

function createTask() {
  if (!canCreate.value || busy.value) return;
  editingTask.value = null;
  editing.value = true;
}
const taskActions = (task, item) => interactionTaskActions(task, actor.value, item, nativeInteractionDesktop());
const actionOf = (task, key, item) => taskActions(task, item).find(action => action.key === key);
async function runAction(task, key, item) {
  if (busy.value || actionOf(task, key, item)?.disabled !== false) return;
  busy.value = true;
  try {
    if (key === 'scene') {
      const target = { userId: String(actor.value.id), taskId: task.id, itemId: item.id };
      const scene = await handleInteractionHuman(target);
      if (disposed || requestedID.value !== task.id) return;
      humanError.value = '';
      humanScene.value = { ...target, sceneId: scene.scene_id };
      return;
    }
    if (key === 'edit') {
      const current = detail.value?.id === task.id ? detail.value : await client.get(task.id);
      if (disposed) return;
      if (actionOf(current, key)?.disabled !== false) throw new Error('任务状态或归属已变化，请核对后操作');
      editingTask.value = current;
      editing.value = true;
      return;
    }
    let current = task;
    if (key === 'start' || (key === 'cancel' && task.status === 'queued')) {
      current = detail.value?.id === task.id ? detail.value : await client.get(task.id);
      if (disposed) return;
      const action = actionOf(current, key);
      if (current.revision !== task.revision || action?.disabled !== false) {
        throw new Error(action?.reason || '任务状态已变化，请核对后操作');
      }
    }
    const deleteComments = key === 'start' && current.items?.some(row => row.actions?.some(step => step.action === 'delete'));
    const confirmation = {
      start: deleteComments
        ? { title: '执行含评论删除的任务', message: '任务将排队并删除明细指定的评论。作品将保留，已删除的评论无法恢复。', confirmText: '执行', danger: true }
        : { title: '执行互动任务', message: '任务将排队，由所属运营登录桌面端后使用作品的发布账号执行。', confirmText: '执行' },
      cancel: { title: '取消互动任务', message: '取消后任务将停止排队，保留任务记录。此操作不可撤回。', confirmText: '取消', cancelText: '返回', danger: true },
      retry: { title: '重试明细', message: '明细将重新排队，Agent 会跳过已完成的步骤。', confirmText: '重试' },
      abandon: { title: '放弃明细', message: '该明细将停止重试。已完成的步骤仍然有效，放弃后无法恢复。', confirmText: '放弃', danger: true },
    }[key];
    if (!(await feedback.confirmWarning(confirmation)) || disposed) return;
    const saved = await client.control(task.id, key, task.revision, item?.id);
    if (disposed) return;
    if (requestedID.value === task.id) ++detailSequence;
    applyDetail(saved);
    if (key === 'start' || key === 'retry') {
      feedback.toast.info('任务已提交');
      void wakeAgent();
    } else feedback.toast.success(key === 'cancel' ? '已取消互动任务' : '已放弃明细');
    void loadList(!listLoading.value);
  } catch (e) {
    if (disposed) return;
    feedback.toast.error(key === 'scene' ? e?.message || '原互动现场不可用，请刷新任务' : e.message);
    if (requestedID.value === task.id) void loadDetail(task.id, true);
    else void loadList(!listLoading.value);
  } finally {
    busy.value = false;
  }
}
async function continueHumanScene() {
  const target = humanScene.value;
  if (busy.value || !target) return;
  busy.value = true;
  humanError.value = '';
  try {
    const user = await session.me();
    if (disposed || humanScene.value !== target) return;
    const item = detail.value?.items?.find(row => row.id === target.itemId);
    const allowed = interactionTaskActions(detail.value, user, item, nativeInteractionDesktop())
      .some(action => action.key === 'scene');
    if (requestedID.value !== target.taskId || String(user?.id) !== target.userId || !allowed) {
      throw new Error('任务状态或登录身份已变化，请重新打开原现场');
    }
    await handleInteractionHuman({ ...target, resume: true });
    if (disposed || humanScene.value !== target) return;
    humanScene.value = null;
    feedback.toast.info('已请求继续原互动任务，请查看任务进度');
    void loadDetail(target.taskId, true);
  } catch (e) {
    if (!disposed && humanScene.value === target) {
      humanError.value = e?.message || '未收到继续确认，请保留原现场并核对任务';
    }
  } finally {
    busy.value = false;
  }
}
async function wakeAgent() {
  if (typeof window === 'undefined' || window.__WT_MEDIA_APP__ !== 'desktop') return;
  try {
    const { startDesktopLocalAgent } = await import('../../apps/desktop/features/local-agent/init.js');
    await startDesktopLocalAgent();
  } catch (e) {
    if (!disposed) feedback.toast.error(`本机 Agent 启动失败，任务仍在队列中。${e.message || ''}`);
  }
}
function afterSave(task) {
  const wasEditing = Boolean(editingTask.value);
  editing.value = false;
  editingTask.value = null;
  if (wasEditing && requestedID.value === task.id) {
    detailSequence++;
    detailLoading.value = false;
    detailError.value = '';
    applyDetail(task);
    feedback.toast.success('已保存互动任务');
    void loadList(!listLoading.value);
    return;
  }
  requestedID.value = '';
  detail.value = null;
  savedGuide.value = task;
  void loadList(!listLoading.value);
}
function closeSavedGuide() {
  savedGuide.value = null;
  void loadList(!listLoading.value);
}
function resultOf(item, step) {
  return item.step_results?.find(result => result.step === step);
}
</script>

<template>
  <div ref="pageRoot" class="wt-resource-page resource-visual-approved interaction-tasks" :class="{ 'resource-list-page': !requestedID && !editing }">
    <InteractionTaskEditor v-if="editing" :actor="actor" :task="editingTask" @cancel="editing = false; editingTask = null" @saved="afterSave" />
    <template v-else-if="!requestedID">
      <ResourcePageHeader title="互动任务">
        <template v-if="canCreate" #actions><t-button theme="primary" :disabled="busy" @click="createTask">新增</t-button></template>
      </ResourcePageHeader>
      <FeedbackAlert v-if="actorError" theme="error" :message="actorError">
        <t-button variant="text" @click="loadActor">重试读取当前用户</t-button>
      </FeedbackAlert>
      <ResourceCard class="resource-list-panel">
        <ResourceFilterBar>
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">平台</span>
            <t-select v-model="filters.platform" :options="platforms" clearable placeholder="全部" aria-label="平台" />
          </label>
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">状态</span>
            <t-select v-model="filters.status" :options="statusOptions" clearable placeholder="全部" aria-label="状态" />
          </label>
          <div class="wt-filter-actions">
            <t-button theme="primary" @click="query">查询</t-button>
            <t-button theme="default" variant="base" @click="reset">重置</t-button>
          </div>
        </ResourceFilterBar>
        <ResourceEmptyState v-if="listError" :variant="listError.status === 403 ? 'forbidden' : 'error'"
          :title="listError.status === 403 ? '无权查看互动任务' : '互动任务加载失败'" :description="listError.message" @action="loadList" />
        <t-table v-else class="resource-data-table" row-key="id" table-layout="fixed" :data="rows" :columns="columns" :loading="listLoading"
          :pagination="{ current: page, pageSize, total, pageSizeOptions: [10, 20, 50], showJumper: false }" @page-change="changePage">
          <template #platform="{ row }">{{ platformLabel(row.platform) }}</template>
          <template #status="{ row }"><ResourceStatusBadge v-bind="interactionStatus(row.status)" /></template>
          <template #progress="{ row }"><span class="interaction-progress">{{ row.completed_count }} / {{ row.total_count }}</span></template>
          <template #created_at="{ row }">{{ formatTime(row.created_at) }}</template>
          <template #op="{ row }">
            <ResourceRowActions>
              <t-button variant="text" size="small" :disabled="busy" @click="openDetail(row.id)">详情</t-button>
              <span v-for="action in taskActions(row)" :key="action.key" :title="action.reason || undefined">
                <t-button :theme="action.key === 'cancel' ? 'danger' : 'primary'" variant="text" size="small"
                  :disabled="busy || action.disabled" :aria-description="action.reason || undefined"
                  @click="runAction(row, action.key)">{{ action.label }}</t-button>
              </span>
            </ResourceRowActions>
          </template>
          <template #empty>
            <ResourceEmptyState v-if="!listLoading" :variant="filterActive ? 'filtered-empty' : 'empty'"
              :title="filterActive ? '没有符合筛选条件的任务' : '暂无互动任务'" @action="reset" />
          </template>
        </t-table>
      </ResourceCard>
    </template>
    <ResourceDetailPage v-else title="互动任务详情" back-label="返回互动任务列表" :busy="busy" @back="back">
      <template v-if="actionOf(detail, 'start')" #footer>
        <span :title="actionOf(detail, 'start').reason || undefined">
          <t-button theme="primary" :disabled="busy || actionOf(detail, 'start').disabled" :aria-description="actionOf(detail, 'start').reason || undefined"
            @click="runAction(detail, 'start')">执行</t-button>
        </span>
      </template>
      <template #alert>
        <FeedbackAlert v-if="detailError || actorError" theme="error" :message="[detailError, actorError].filter(Boolean).join('；')">
          <t-button v-if="detailError" variant="text" @click="loadDetail(requestedID)">重试</t-button>
          <t-button v-if="actorError" variant="text" @click="loadActor">重试读取当前用户</t-button>
        </FeedbackAlert>
        <FeedbackAlert v-else-if="detail?.status === 'awaiting_human'" theme="warning" message="等待人工处理，请在桌面端原窗口核对" />
        <FeedbackAlert v-else-if="detail?.status === 'queued'" theme="info" message="任务已排队，等待桌面端执行" />
      </template>
      <t-loading v-if="!detailError && detailLoading && !detail" text="正在加载任务" />
      <template v-else-if="!detailError && detail">
        <ResourceCard class="detail-card">
          <ResourceSection title="任务信息">
            <ResourceDescriptions :columns="2">
              <t-descriptions-item label="任务名称" :span="2">{{ detail.name }}</t-descriptions-item>
              <t-descriptions-item label="平台">{{ platformLabel(detail.platform) }}</t-descriptions-item>
              <t-descriptions-item label="状态"><ResourceStatusBadge v-bind="interactionStatus(detail.status)" /></t-descriptions-item>
              <t-descriptions-item label="作品间默认间隔">{{ detail.interval_seconds }} 秒</t-descriptions-item>
              <t-descriptions-item label="动作步默认间隔">{{ detail.step_interval_seconds ?? 3 }} 秒</t-descriptions-item>
              <t-descriptions-item label="成功 / 总数">{{ detail.completed_count }} / {{ detail.total_count }}</t-descriptions-item>
              <t-descriptions-item label="失败明细">{{ detail.failed_count }}</t-descriptions-item>
            </ResourceDescriptions>
            <ResourceAuditStrip :items="[
              { label: '任务 ID', value: String(detail.id) },
              { label: '创建时间', value: formatTime(detail.created_at) },
            ]" />
          </ResourceSection>
        </ResourceCard>
        <ResourceCard class="detail-card">
          <ResourceSection title="任务明细">
            <t-table class="resource-data-table" row-key="id" :data="detail.items || []" :columns="detailColumns">
              <template #work_id="{ row }">
                <ResourceNameLink @click="router.push({ path: '/work', query: { work_id: row.work_id } })">{{ row.work_id }}</ResourceNameLink>
              </template>
              <template #steps="{ row }">
                <ol class="interaction-steps">
                  <li v-for="step in row.actions" :key="step.step" :value="step.step">
                    {{ interactionActionLabels[step.action] || step.action }}
                    <ResourceStatusBadge v-bind="interactionStatus(resultOf(row, step.step)?.status)" />
                    <div v-if="step.params?.content" class="interaction-step-text">{{ step.params.content }}</div>
                    <div v-if="step.params?.target_comment_id">目标评论 {{ step.params.target_comment_id }}</div>
                    <div v-if="step.params?.target_from_step">目标为步骤 {{ step.params.target_from_step }} 的评论</div>
                    <div v-if="resultOf(row, step.step)?.platform_comment_id">平台评论 {{ resultOf(row, step.step).platform_comment_id }}</div>
                    <div v-if="resultOf(row, step.step)?.error_message || resultOf(row, step.step)?.error_code" class="interaction-step-error">
                      {{ resultOf(row, step.step).error_message || resultOf(row, step.step).error_code }}
                    </div>
                  </li>
                </ol>
              </template>
              <template #status="{ row }">
                <ResourceStatusBadge v-bind="interactionStatus(row.status)" />
                <div v-if="row.failure_message || row.failure_code" class="interaction-step-error">{{ row.failure_message || row.failure_code }}</div>
              </template>
              <template #op="{ row }">
                <ResourceRowActions v-if="taskActions(detail, row).length">
                  <span v-for="action in taskActions(detail, row)" :key="action.key" :title="action.reason || undefined">
                    <t-button variant="text" size="small" :disabled="busy || action.disabled" :aria-description="action.reason || undefined"
                      @click="runAction(detail, action.key, row)">{{ action.label }}</t-button>
                  </span>
                </ResourceRowActions>
              </template>
              <template #empty><ResourceEmptyState title="暂无任务明细" /></template>
            </t-table>
          </ResourceSection>
        </ResourceCard>
      </template>
    </ResourceDetailPage>
    <ResourceOverlay :visible="Boolean(humanScene)" title="处理人工验证" :busy="busy" form-actions
      @update:visible="humanScene = null">
      <template #alert><FeedbackAlert v-if="humanError" theme="error" :message="humanError" /></template>
      <p>请在原账号页面完成登录或安全验证，保留该页面，完成后继续原互动任务。</p>
      <p v-if="humanScene">任务 {{ humanScene.taskId }} · 明细 {{ humanScene.itemId }}</p>
      <template #footer>
        <t-button theme="default" variant="base" :disabled="busy" @click="humanScene = null">暂不处理</t-button>
        <t-button theme="primary" :loading="busy" :disabled="busy" @click="continueHumanScene">已经处理，继续执行</t-button>
      </template>
    </ResourceOverlay>
    <InteractionSavedGuide v-if="savedGuide && actor" :task="savedGuide" :actor="actor" @close="closeSavedGuide" />
  </div>
</template>

<style scoped>
.interaction-tasks { min-width: 0; }
.interaction-progress { font-variant-numeric: tabular-nums; }
.interaction-steps { margin: 0; padding-inline-start: 20px; }
.interaction-steps li + li { margin-top: 8px; }
.interaction-step-text { white-space: pre-wrap; overflow-wrap: anywhere; }
.interaction-step-error { color: var(--wt-color-danger-text); overflow-wrap: anywhere; }
</style>
