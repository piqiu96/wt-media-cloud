<script setup>
import { computed, h, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router';
import { createComposeClient } from '../../../shared/api/compose.js';
import { createFilesClient } from '../../../shared/api/files.js';
import { createMediaAccountClient } from '../../../shared/api/mediaAccounts.js';
import { createSessionClient } from '../../../shared/api/session.js';
import { ACCOUNT_PLATFORMS, platformLabel } from '../../../shared/utils/platforms.js';
import { useAutoRefresh } from '../../../shared/utils/useAutoRefresh.js';
import { feedback } from '../../../shared/ui/feedback/index.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import FormError from '../../../shared/ui/feedback/FormError.vue';
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue';
import ResourceDetailPage from '../../../shared/ui/resource/ResourceDetailPage.vue';
import ResourceEmptyState from '../../../shared/ui/resource/ResourceEmptyState.vue';
import ResourceFilterBar from '../../../shared/ui/resource/ResourceFilterBar.vue';
import ResourceForm from '../../../shared/ui/resource/ResourceForm.vue';
import ResourceId from '../../../shared/ui/resource/ResourceId.vue';
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourcePageLayout from '../../../shared/ui/resource/ResourcePageLayout.vue';
import ResourceRowActions from '../../../shared/ui/resource/ResourceRowActions.vue';
import { opColumnWidth } from '../../../shared/ui/resource/opColumnWidth.js';
import { formatPublicationTime } from '../../publication/dateTime.js';
import { usePublicationPlatforms } from '../../publication/usePublicationPlatforms.js';
import ReplicationPublicationLink from '../components/ReplicationPublicationLink.vue';
import ReplicationBatchItemDrawer from '../components/ReplicationBatchItemDrawer.vue';
import ReplicationDetail from '../components/ReplicationDetail.vue';
import ReplicationEditor from '../components/ReplicationEditor.vue';
import ReplicationProgress from '../components/ReplicationProgress.vue';
import ReplicationReferenceLink from '../components/ReplicationReferenceLink.vue';
import {
  canWriteReplication, createReplicationClient, isReplicationID, replicationActions, replicationDegradeCount,
  replicationLinks, replicationListPrimary, replicationModes, replicationPath, replicationRequest, replicationStatuses, replicationWriteUncertain,
} from '../replication.js';

const route = useRoute(), router = useRouter();
const publicationPlatforms = usePublicationPlatforms();
const platformOptions = computed(() => publicationPlatforms.options.value.filter(({ value }) => ACCOUNT_PLATFORMS.includes(value)));
const api = createReplicationClient(), compose = createComposeClient(), accounts = createMediaAccountClient(), files = createFilesClient();
const root = ref(null), actor = ref(null), actorError = ref(''), categories = ref([]), categoryError = ref('');
const list = ref({ items: [], total: 0 }), listError = ref(null), detail = ref(null), detailError = ref(null), loading = ref(true);
const strategies = ref({}), accountNames = ref({}), editor = ref(null), editingItem = ref(null), busy = ref(false), editorBusy = ref(false), previewOpen = ref(false);
const pendingWrites = ref(new Map()), publishReceipt = ref(null), upload = ref(null), uploadError = ref('');
const savedGuide = ref(null);
const filters = ref({});
const pages = [10, 20, 50];
const toOptions = values => Object.entries(values).map(([value, label]) => ({ value, label }));
const statusOptions = toOptions(Object.fromEntries(Object.entries(replicationStatuses).map(([key, value]) => [key, value.label])));
const modeOptions = toOptions(replicationModes);
const raw = key => typeof route.query[key] === 'string' ? route.query[key] : '';
const detailId = computed(() => isReplicationID(raw('replication_id')) ? raw('replication_id') : '');
const sourceId = computed(() => isReplicationID(raw('source_work_id')) ? raw('source_work_id') : '');
const page = computed(() => isReplicationID(raw('page')) && Number(raw('page')) <= 1_000_000 ? Number(raw('page')) : 1);
const pageSize = computed(() => pages.find(size => String(size) === raw('page_size')) || 10);
const applied = computed(() => ({ keyword: raw('keyword').trim().slice(0, 100),
  status: Object.hasOwn(replicationStatuses, raw('status')) ? raw('status') : '',
  mode: Object.hasOwn(replicationModes, raw('mode')) ? raw('mode') : '',
  platform: ACCOUNT_PLATFORMS.includes(raw('platform')) ? raw('platform') : '',
}));
const listQuery = computed(() => queryFor(applied.value, page.value, pageSize.value));
const activeFilter = computed(() => Object.values(applied.value).some(Boolean));
const canCreate = computed(() => canWriteReplication(actor.value));
const dependencyError = computed(() => actorError.value || categoryError.value);
const canStartSaved = computed(() => replicationActions(savedGuide.value, actor.value)
  .some(action => action.key === 'start' && !action.disabled));
const pendingHere = computed(() => pendingWrites.value.has(detailId.value));
const waitingForPublish = computed(() => publishReceipt.value?.id === detail.value?.id &&
  publishReceipt.value?.revision === detail.value?.revision && detail.value?.status === 'publish_ready');
const columns = [
  { colKey: 'id', title: '任务 ID', width: 160 },
  { colKey: 'name', title: '任务名称', minWidth: 192 },
  { colKey: 'source', title: '复刻来源', minWidth: 160 },
  { colKey: 'configuration', title: '目标平台 / 类目', minWidth: 148 },
  { colKey: 'progress', title: '状态与进度', minWidth: 180 },
  { colKey: 'created_at', title: '创建时间', width: 180 },
  { colKey: 'op', title: '操作', fixed: 'right', width: opColumnWidth(['查看批次', '详情'], { variant: 'text', primary: true }) + 24 },
];
const listWidth = columns.reduce((width, column) => width + (column.width || column.minWidth), 0);
const listRows = computed(() => list.value.items.map(row => ({ ...row, primary: replicationListPrimary(row, actor.value) })));
const categoryName = id => categories.value.find(category => String(category.id) === id)?.name || (id ? `类目 ${id}` : '—');
const strategyName = task => task.compose_strategy_name || strategies.value[task.compose_strategy_id] || (task.compose_strategy_id ? `策略 ${task.compose_strategy_id}` : '—');
let sequence = 0, disposed = false, rowIntent = null;
let accountContext = '';
const strategyReads = new Set();

function queryFor(values, current, size) {
  const query = Object.fromEntries(Object.entries(values).filter(([, value]) => value));
  if (current !== 1) query.page = String(current);
  if (size !== 10) query.page_size = String(size);
  return query;
}
function listScrollHost() {
  return root.value?.closest('.content-area') || document.scrollingElement;
}
function rememberScroll() {
  window.history.replaceState({ ...window.history.state, replicationScroll: listScrollHost()?.scrollTop || 0 }, '');
}
async function restoreScroll(fallback = 0) {
  await nextTick();
  const host = listScrollHost();
  if (host && !disposed) host.scrollTop = window.history.state?.replicationScroll ?? fallback;
}
async function loadActor() {
  actorError.value = '';
  try { actor.value = await createSessionClient().me(); }
  catch (error) { if (!disposed) actorError.value = error.message || '会话信息加载失败'; }
}
async function loadCategories() {
  categoryError.value = '';
  try { categories.value = await compose.listCategories({ scope: 'all' }); }
  catch (error) { if (!disposed) categoryError.value = error.message || '类目加载失败'; }
}
function retryDependencies() {
  return actorError.value ? loadActor() : loadCategories();
}
function loadStrategyNames(rows) {
  for (const row of rows) {
    const id = row.compose_strategy_id;
    if (!isReplicationID(id) || row.compose_strategy_name || strategyReads.has(id)) continue;
    strategyReads.add(id);
    compose.getStrategy(id).then(strategy => {
      if (!disposed && strategy.name) strategies.value[id] = strategy.name;
    }).catch(() => { /* 详情不可见时保留已知策略 ID。 */ });
  }
}
async function loadAccountNames(task) {
  if (!isReplicationID(task.operator_id) || !task.items?.length) return;
  const context = `${task.operator_id}:${task.platform}`;
  if (accountContext === context) return;
  accountContext = context;
  try {
    const rows = await accounts.list({ user_id: task.operator_id, platform: task.platform });
    if (!disposed && accountContext === context) accountNames.value = Object.fromEntries(rows.map(row => [row.id, row.platform_name]));
  } catch {
    // 账号已移出可见范围时仍可按明细中保存的 ID 追溯。
    if (accountContext === context) accountNames.value = {};
  }
}
function applyDetail(task) {
  detail.value = task;
  detailError.value = null;
  loadStrategyNames([task]);
  loadAccountNames(task);
}
async function read({ quiet = false, allowDuringWrite = false } = {}) {
  const current = ++sequence, id = detailId.value;
  if (!quiet) loading.value = true;
  try {
    if (id) {
      const result = await api.get(id);
      if (sequence !== current || (!allowDuringWrite && busy.value)) return;
      applyDetail(result);
      if (rowIntent?.id === id) {
        loading.value = false;
        const { key } = rowIntent;
        rowIntent = null;
        handleAction(key);
      }
    } else {
      const result = await api.list({ ...applied.value, page: page.value, page_size: pageSize.value });
      if (sequence !== current) return;
      list.value = result;
      listError.value = null;
      loadStrategyNames(result.items);
    }
  } catch (error) {
    if (sequence !== current || quiet) return;
    if (id) detailError.value = error;
    else listError.value = error;
  } finally {
    if (sequence === current && !quiet) {
      loading.value = false;
      restoreScroll();
    }
  }
}

function openDetail(id, key) {
  if (busy.value || !isReplicationID(id)) return;
  rememberScroll();
  savedListScroll = listScrollHost()?.scrollTop || 0;
  rowIntent = key ? { id, key } : null;
  return router.push({ path: replicationPath, query: { ...listQuery.value, replication_id: id }, state: { replicationScroll: 0, replicationListScroll: savedListScroll } });
}
function back() {
  return router.push({ path: replicationPath, query: listQuery.value, state: { replicationScroll: savedListScroll } });
}
let savedListScroll = 0;
function submitFilters(current = 1, size = pageSize.value, values = filters.value) {
  const query = queryFor({ ...values, keyword: values.keyword?.trim() }, current, size);
  if (JSON.stringify(query) === JSON.stringify(listQuery.value)) return read();
  return router.replace({ query, state: { replicationScroll: 0 } });
}
function reset() {
  filters.value = { keyword: '', platform: '', mode: '', status: '' };
  return submitFilters();
}
function createExternal() {
  if (canCreate.value && !categoryError.value) editor.value = {};
}
async function closeEditor() {
  editor.value = null;
  if (sourceId.value) await router.replace({ query: listQuery.value });
  else if (detailId.value) await read();
  else await read({ quiet: true });
}
async function onSaved(saved) {
  editorBusy.value = false;
  editor.value = null;
  if (detailId.value === saved.id) {
    feedback.toast.success('已保存复刻任务');
    sequence++;
    applyDetail(saved);
    return;
  }
  if (sourceId.value) {
    rememberScroll();
    await router.replace({ query: listQuery.value, state: { replicationScroll: window.history.state?.replicationScroll || 0 } });
  }
  if (saved.status !== 'pending') {
    await read({ quiet: true });
    feedback.toast.success({
      content: () => h('span', { class: 'replication-toast-inline' }, [
        '已开始复刻，后台正在准备素材与合成 ',
        h('a', {
          class: 'replication-toast-link',
          href: 'javascript:void(0)',
          onClick: (event) => { event.preventDefault(); openDetail(saved.id); },
        }, '查看进度'),
      ]),
    });
    return;
  }
  savedGuide.value = saved;
}
function openItemEditor(row) {
  if (busy.value || !detail.value?.publication_batch_id) return;
  editingItem.value = row;
}
async function onItemSaved() {
  await read({ quiet: true });
}
async function closeSavedGuide(open = false) {
  const saved = savedGuide.value;
  if (!saved) return;
  const start = canStartSaved.value;
  savedGuide.value = null;
  if (sourceId.value) {
    rememberScroll();
    await router.replace({ query: listQuery.value, state: { replicationScroll: window.history.state?.replicationScroll || 0 } });
  }
  if (open) await openDetail(saved.id, start ? 'start' : undefined);
  else await read({ quiet: true });
}
function openListPrimary(row) {
  if (!row.primary || row.primary.disabled) return;
  openDetail(row.id, row.primary.key === 'publish' ? 'publish' : undefined);
}

const confirms = {
  cancel: { title: '取消复刻任务', message: '取消后将停止此复刻任务，已生成的成片仍可回看。取消后无法恢复。', confirmText: '取消任务', cancelText: '返回', danger: true },
  publish: { title: '发布复刻成片', message: '关联发布批次将进入执行队列。请确认已核对账号、文案及封面。', confirmText: '发布' },
};
async function handleAction(key, item) {
  if (busy.value || pendingHere.value || !detail.value) return;
  const task = detail.value;
  if (!replicationActions(task, actor.value, item).some(action => action.key === key && !action.disabled)) return;
  if (key === 'edit') { editor.value = { task }; return; }
  if (key === 'upload-material') { upload.value = { file: null, fileId: '', task }; uploadError.value = ''; return; }
  if (key === 'publish' && waitingForPublish.value) return;
  busy.value = true;
  try {
    const confirmation = key === 'degrade-to-publish' ? {
      title: '降量发布', confirmText: '降量发布', danger: true,
      message: `将用现有 ${replicationDegradeCount(task)} 条成片准备发布批次，仍需确认发布。原目标数保持不变，剔除的失败明细无法恢复。`,
    } : confirms[key];
    if (confirmation && !await feedback.confirmWarning(confirmation)) return;
    const input = key === 'retry-compose' ? { item_id: item.id } : {};
    await send({ id: task.id, action: key, body: replicationRequest(input, task.revision) });
  } finally {
    busy.value = false;
  }
}
async function send(request, { fromUpload = false } = {}) {
  sequence++;
  try {
    const updated = await api.control(request.id, request.action, request.body);
    if (updated?.id !== request.id || !isReplicationID(updated.revision)) throw new Error('操作结果待确认');
    pendingWrites.value.delete(request.id);
    if (request.action === 'publish') publishReceipt.value = { id: updated.id, revision: updated.revision };
    applyDetail(updated);
    if (fromUpload) upload.value = null;
    feedback.toast.info('任务已提交');
    return;
  } catch (error) {
    if (replicationWriteUncertain(error)) {
      pendingWrites.value.set(request.id, request);
      if (fromUpload) upload.value = null;
    } else {
      pendingWrites.value.delete(request.id);
      if (fromUpload) uploadError.value = error.message || '关联素材失败';
      else feedback.toast.error(error.message || '操作失败');
    }
    await read({ quiet: true, allowDuringWrite: true });
    if (fromUpload && upload.value && detail.value.status === 'material_failed') upload.value.task = detail.value;
    else if (fromUpload && upload.value) uploadError.value = '任务阶段已变化，请返回详情。';
  }
}
async function replay() {
  if (!pendingHere.value || busy.value) return;
  busy.value = true;
  try { await send(pendingWrites.value.get(detailId.value)); }
  finally { busy.value = false; }
}
function selectFile(event) {
  const file = event.target.files[0];
  upload.value.file = file || null;
  uploadError.value = '';
}
async function sendFile() {
  if (busy.value || !upload.value) return;
  const selection = upload.value;
  if (!selection.file?.size || !/\.(mp4|m4v|mov|webm|mkv)$/i.test(selection.file.name)) {
    uploadError.value = '请选择有效的视频文件';
    return;
  }
  busy.value = true;
  uploadError.value = '';
  try {
    if (!selection.fileId) {
      const file = await files.upload(selection.file.name, selection.file);
      const fileId = String(file?.id || '');
      if (!isReplicationID(fileId) || (typeof file.id === 'number' && !Number.isSafeInteger(file.id))) throw new Error('上传返回的文件 ID 无效');
      selection.fileId = fileId;
    }
    await send({ id: selection.task.id, action: 'upload-material', body: replicationRequest({ file_id: selection.fileId }, selection.task.revision) }, { fromUpload: true });
  } catch (error) {
    uploadError.value = error.message || '上传素材失败';
  } finally {
    busy.value = false;
  }
}
function closeUpload() {
  if (!busy.value) upload.value = null;
}

onMounted(() => { loadActor(); loadCategories(); });
onBeforeUnmount(() => { disposed = true; sequence++; });
onBeforeRouteLeave(() => !busy.value && !editorBusy.value);
onBeforeRouteUpdate(() => !busy.value && !editorBusy.value);
watch([detailId, () => JSON.stringify(listQuery.value)], ([id], [previous] = []) => {
  if (id && !previous) savedListScroll = window.history.state?.replicationListScroll ?? 0;
  if (id !== previous) { detail.value = null; detailError.value = null; previewOpen.value = false; editor.value = null; editingItem.value = null; }
  filters.value = { ...applied.value };
  read();
}, { immediate: true });
watch([sourceId, canCreate, categoryError], ([id, allowed, categoryFailed]) => {
  if (id && allowed && !categoryFailed && !detailId.value) editor.value = { sourceId: id };
  else if (editor.value?.sourceId) editor.value = null;
}, { immediate: true });
useAutoRefresh(() => read({ quiet: true }), {
  shouldSkip: () => loading.value || busy.value || Boolean(editor.value || editingItem.value || upload.value || savedGuide.value) || previewOpen.value,
});
</script>

<template>
  <div ref="root">
    <ResourcePageLayout v-if="!detailId" title="复刻任务" class="resource-visual-approved resource-list-page">
      <template v-if="canCreate" #actions><t-button theme="primary" :disabled="Boolean(categoryError)" @click="createExternal">新增</t-button></template>
      <template #alert>
        <FeedbackAlert v-if="dependencyError" theme="warning" :message="dependencyError">
          <template #operation><t-button variant="text" size="small" @click="retryDependencies">重试</t-button></template>
        </FeedbackAlert>
        <FeedbackAlert v-else-if="sourceId && actor && !canCreate" theme="warning" message="当前角色无权新增复刻任务" />
      </template>
      <ResourceCard class="resource-list-panel">
        <ResourceFilterBar>
          <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">关键词</span><t-input v-model="filters.keyword" aria-label="关键词" clearable :maxlength="100" @enter="submitFilters()" /></label>
          <label class="wt-filter-field"><span class="wt-filter-field__label">目标平台</span><t-select v-model="filters.platform" aria-label="目标平台" :options="platformOptions" :loading="publicationPlatforms.loading.value" placeholder="全部" clearable /></label>
          <label class="wt-filter-field"><span class="wt-filter-field__label">复刻模式</span><t-select v-model="filters.mode" aria-label="复刻模式" :options="modeOptions" placeholder="全部" clearable /></label>
          <label class="wt-filter-field"><span class="wt-filter-field__label">状态</span><t-select v-model="filters.status" aria-label="状态" :options="statusOptions" placeholder="全部" clearable /></label>
          <div class="wt-filter-actions">
            <t-button theme="primary" @click="submitFilters()">查询</t-button>
            <t-button theme="default" @click="reset">重置</t-button>
          </div>
        </ResourceFilterBar>
        <ResourceEmptyState v-if="listError" :variant="[403, 404].includes(listError.status) ? 'forbidden' : 'error'"
          :title="[403, 404].includes(listError.status) ? '无权查看复刻任务' : '复刻任务加载失败'" :description="listError.message" @action="read()" />
        <template v-else>
          <div class="table-scroll-wrap resource-data-table">
            <t-table class="wt-resource-table" row-key="id" :data="listRows" :columns="columns" :loading="loading"
              :table-content-width="`max(100%, ${listWidth}px)`">
              <template #id="{ row }"><ResourceId class="replication-list-id" :value="row.id" label="任务 ID" /></template>
              <template #name="{ row }">
                <ResourceNameLink class="replication-list-text" :title="row.name" @click="openDetail(row.id)">{{ row.name }}</ResourceNameLink>
                <small class="replication-list-text cell-secondary" :title="strategyName(row)">{{ strategyName(row) }}</small>
              </template>
              <template #source="{ row }"><ReplicationReferenceLink :task="row" @overlay="previewOpen = $event" @navigate="rememberScroll" /></template>
              <template #configuration="{ row }">
                <span>{{ platformLabel(row.platform) }}</span>
                <small class="replication-list-text cell-secondary" :title="categoryName(row.category_id)">{{ categoryName(row.category_id) }}</small>
              </template>
              <template #progress="{ row }"><ReplicationProgress :task="row" /></template>
              <template #created_at="{ row }">{{ formatPublicationTime(row.created_at) }}</template>
              <template #op="{ row }">
                <ResourceRowActions>
                  <ReplicationPublicationLink v-if="row.primary?.key === 'process-batch' && !row.primary.disabled"
                    class="is-primary" variant="text" size="small" :to="replicationLinks(row).batch">{{ row.primary.label }}</ReplicationPublicationLink>
                  <span v-else-if="row.primary" :title="row.primary.reason">
                    <t-button theme="primary" class="is-primary" variant="text" size="small" :disabled="row.primary.disabled"
                      :aria-description="row.primary.reason || undefined" @click="openListPrimary(row)">{{ row.primary.label }}</t-button>
                  </span>
                  <t-button theme="primary" variant="text" size="small" @click="openDetail(row.id)">详情</t-button>
                </ResourceRowActions>
              </template>
              <template #empty>
                <ResourceEmptyState v-if="!loading" :variant="activeFilter ? 'filtered-empty' : 'empty'"
                  :title="activeFilter ? '没有符合筛选条件的任务' : '暂无复刻任务'" @action="reset" />
              </template>
            </t-table>
          </div>
          <div v-if="list.total" class="pagination-bar">
            <t-pagination :current="page" :page-size="pageSize" :total="list.total" :page-size-options="pages" :show-jumper="false"
              @current-change="submitFilters($event, pageSize, applied)" @page-size-change="submitFilters(1, $event, applied)" />
          </div>
        </template>
      </ResourceCard>
    </ResourcePageLayout>
    <ReplicationDetail v-else-if="detail" :key="detail.id" :task="detail" :actor="actor" :category-name="categoryName(detail.category_id)"
      :strategy-name="strategyName(detail)" :account-names="accountNames" :busy="busy" :pending="pendingHere" :waiting-for-publish="waitingForPublish"
      :dependency-error="dependencyError" @retry-dependencies="retryDependencies"
      @back="back" @action="handleAction" @edit-item="openItemEditor" @replay="replay" @overlay="previewOpen = $event" @navigate="rememberScroll" />
    <ResourceDetailPage v-else title="复刻任务详情" @back="back">
      <t-loading v-if="loading" size="small" text="正在加载" />
      <ResourceEmptyState v-else-if="detailError" :variant="[403, 404].includes(detailError.status) ? 'forbidden' : 'error'"
        :title="[403, 404].includes(detailError.status) ? '任务不存在或无权查看' : '任务详情加载失败'" :description="detailError.message" @action="read()" />
    </ResourceDetailPage>
    <ReplicationEditor v-if="editor" :task="editor.task" :source-id="editor.sourceId" :actor="actor" :categories="categories"
      @close="closeEditor" @saved="onSaved" @busy="editorBusy = $event" />
    <ReplicationBatchItemDrawer v-if="editingItem && detail?.publication_batch_id && actor"
      :batch-id="detail.publication_batch_id"
      :initial-output-id="editingItem.composite_output_id"
      :actor="actor"
      :category-name="categoryName(detail.category_id)"
      @close="editingItem = null"
      @saved="onItemSaved" />
    <ResourceOverlay v-if="savedGuide" visible title="复刻任务已保存" :width="440" form-actions @close="closeSavedGuide()">
      <p class="replication-saved-message">「{{ savedGuide.name }}」已保存。<template v-if="canStartSaved">执行后开始准备素材。</template></p>
      <template #footer>
        <t-button theme="default" @click="closeSavedGuide()">返回列表</t-button>
        <t-button theme="primary" @click="closeSavedGuide(true)">{{ canStartSaved ? '立即执行' : '查看任务' }}</t-button>
      </template>
    </ResourceOverlay>
    <ResourceOverlay v-if="upload" visible title="上传素材" form-actions :busy="busy" @close="closeUpload">
      <ResourceForm @submit="sendFile">
        <t-form-item label="选择补传视频" for="replication-material-file" required-mark>
          <input id="replication-material-file" type="file" accept=".mp4,.m4v,.mov,.webm,.mkv" :disabled="busy || Boolean(upload.fileId)"
            :aria-invalid="Boolean(uploadError)" :aria-describedby="uploadError ? 'replication-upload-error' : undefined" @change="selectFile" />
          <FormError id="replication-upload-error" :message="uploadError" />
        </t-form-item>
      </ResourceForm>
      <template #footer>
        <t-button theme="default" variant="outline" :disabled="busy" @click="closeUpload">取消</t-button>
        <t-button theme="primary" :loading="busy" @click="sendFile">上传素材</t-button>
      </template>
    </ResourceOverlay>
  </div>
</template>

<style scoped>
.replication-list-text, :deep(.replication-list-id .resource-id-value) { display: block; min-width: 0; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.replication-list-text.cell-secondary { color: var(--wt-text-tertiary); font-size: var(--wt-font-size-assist); }
.replication-saved-message { margin: 0; overflow-wrap: anywhere; }
</style>
<style>
.replication-toast-inline { display: inline-flex; align-items: center; gap: 8px; }
.replication-toast-link { color: var(--wt-color-brand, #0052d9); text-decoration: none; font-weight: 500; }
.replication-toast-link:hover { text-decoration: underline; }
</style>
