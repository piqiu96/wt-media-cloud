<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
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
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourcePageHeader from '../../../shared/ui/resource/ResourcePageHeader.vue';
import ResourceRowActions from '../../../shared/ui/resource/ResourceRowActions.vue';
import { opColumnWidth } from '../../../shared/ui/resource/opColumnWidth.js';
import { formatPublicationTime } from '../../publication/dateTime.js';
import { usePublicationPlatforms } from '../../publication/usePublicationPlatforms.js';
import ReplicationPublicationLink from '../components/ReplicationPublicationLink.vue';
import ReplicationDetail from '../components/ReplicationDetail.vue';
import ReplicationEditor from '../components/ReplicationEditor.vue';
import ReplicationProgress from '../components/ReplicationProgress.vue';
import {
  canWriteReplication, createReplicationClient, isReplicationID, replicationActions, replicationHttpURL,
  replicationLinks, replicationModes, replicationPath, replicationRequest, replicationStatuses, replicationWriteUncertain,
} from '../replication.js';

const route = useRoute(), router = useRouter();
const publicationPlatforms = usePublicationPlatforms();
const platformOptions = computed(() => publicationPlatforms.options.value.filter(({ value }) => ACCOUNT_PLATFORMS.includes(value)));
const api = createReplicationClient(), compose = createComposeClient(), accounts = createMediaAccountClient(), files = createFilesClient();
const root = ref(null), actor = ref(null), actorError = ref(''), categories = ref([]), categoryError = ref('');
const list = ref({ items: [], total: 0 }), listError = ref(null), detail = ref(null), detailError = ref(null), loading = ref(true);
const strategies = ref({}), accountNames = ref({}), editor = ref(null), busy = ref(false), editorBusy = ref(false), previewOpen = ref(false);
const pendingWrites = ref(new Map()), publishReceipt = ref(null), upload = ref(null), uploadError = ref('');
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
const pendingHere = computed(() => pendingWrites.value.has(detailId.value));
const waitingForPublish = computed(() => publishReceipt.value?.id === detail.value?.id &&
  publishReceipt.value?.revision === detail.value?.revision && detail.value?.status === 'publish_ready');
const columns = [
  { colKey: 'id', title: '任务 ID', width: 154, ellipsis: true },
  { colKey: 'name', title: '任务名称', minWidth: 160, ellipsis: true },
  { colKey: 'configuration', title: '复刻配置', minWidth: 172 },
  { colKey: 'source', title: '来源参考', minWidth: 176, ellipsis: true },
  { colKey: 'progress', title: '状态与进度', minWidth: 174 },
  { colKey: 'created_at', title: '创建时间', width: 162 },
  { colKey: 'op', title: '操作', fixed: 'right', width: opColumnWidth(['详情', '重试', '上传素材', '取消'], { variant: 'text' }) },
];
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
  feedback.toast.success('已保存复刻任务');
  if (detailId.value === saved.id) {
    sequence++;
    applyDetail(saved);
    return;
  }
  savedListScroll = listScrollHost()?.scrollTop || 0;
  await router[sourceId.value ? 'replace' : 'push']({ query: { ...listQuery.value, replication_id: saved.id }, state: { replicationScroll: 0, replicationListScroll: savedListScroll } });
  applyDetail(saved);
}

const confirms = {
  cancel: { title: '取消复刻任务', message: '取消后将停止此复刻任务，已生成的成片仍可回看。取消后无法恢复。', confirmText: '取消任务', cancelText: '返回', danger: true },
  'degrade-to-publish': { title: '降量发布', message: '系统将剔除失败明细，仅用成功成片准备发布批次。原目标数仍用于统计。剔除后无法恢复这些明细。', confirmText: '降量发布', danger: true },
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
    if (confirms[key] && !await feedback.confirmWarning(confirms[key])) return;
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
  if (id !== previous) { detail.value = null; detailError.value = null; previewOpen.value = false; editor.value = null; }
  filters.value = { ...applied.value };
  read();
}, { immediate: true });
watch([sourceId, canCreate, categoryError], ([id, allowed, categoryFailed]) => {
  if (id && allowed && !categoryFailed && !detailId.value) editor.value = { sourceId: id };
  else if (editor.value?.sourceId) editor.value = null;
}, { immediate: true });
useAutoRefresh(() => read({ quiet: true }), {
  shouldSkip: () => loading.value || busy.value || Boolean(editor.value || upload.value) || previewOpen.value,
});
</script>

<template>
  <div ref="root" class="wt-resource-page resource-visual-approved" :class="{ 'resource-list-page': !detailId }">
    <FeedbackAlert v-if="actorError || categoryError" theme="warning" :message="actorError || categoryError">
      <template #operation><t-button variant="text" size="small" @click="actorError ? loadActor() : loadCategories()">重试</t-button></template>
    </FeedbackAlert>
    <FeedbackAlert v-else-if="!detailId && sourceId && actor && !canCreate" theme="warning" message="当前角色无权新增复刻任务" />
    <template v-if="!detailId">
      <ResourcePageHeader title="复刻任务">
        <template v-if="canCreate" #actions><t-button theme="primary" :disabled="Boolean(categoryError)" @click="createExternal">新增</t-button></template>
      </ResourcePageHeader>
      <ResourceCard class="resource-list-panel">
        <ResourceFilterBar>
          <label class="wt-filter-field"><span class="wt-filter-field__label">关键词</span><t-input v-model="filters.keyword" aria-label="关键词" clearable :maxlength="100" @enter="submitFilters()" /></label>
          <label class="wt-filter-field"><span class="wt-filter-field__label">目标平台</span><t-select v-model="filters.platform" aria-label="目标平台" :options="platformOptions" :loading="publicationPlatforms.loading.value" placeholder="全部" clearable /></label>
          <label class="wt-filter-field"><span class="wt-filter-field__label">复刻模式</span><t-select v-model="filters.mode" aria-label="复刻模式" :options="modeOptions" placeholder="全部" clearable /></label>
          <label class="wt-filter-field"><span class="wt-filter-field__label">状态</span><t-select v-model="filters.status" aria-label="状态" :options="statusOptions" placeholder="全部" clearable /></label>
          <div class="wt-filter-actions">
            <t-button theme="primary" @click="submitFilters()">查询</t-button>
            <t-button theme="default" variant="outline" @click="reset">重置</t-button>
          </div>
        </ResourceFilterBar>
        <ResourceEmptyState v-if="listError" :title="[403, 404].includes(listError.status) ? '无权查看复刻任务' : '复刻任务加载失败'" :description="listError.message">
          <t-button v-if="![403, 404].includes(listError.status)" variant="outline" @click="read()">重试</t-button>
        </ResourceEmptyState>
        <t-table v-else class="resource-data-table" row-key="id" :data="list.items" :columns="columns" :loading="loading"
          :pagination="{ current: page, pageSize, total: list.total, pageSizeOptions: pages, showJumper: false }"
          :disable-data-page="true" @page-change="info => submitFilters(info.current, info.pageSize, applied)">
          <template #configuration="{ row }"><div class="replication-configuration"><span>{{ replicationModes[row.mode] || '—' }} · {{ platformLabel(row.platform) }}</span><span>{{ categoryName(row.category_id) }} · {{ strategyName(row) }}</span></div></template>
          <template #source="{ row }">
            <router-link v-if="replicationLinks(row).source" class="replication-source-link" :to="replicationLinks(row).source" @click="rememberScroll">{{ row.reference_title || `作品 ${row.source_work_id}` }}</router-link>
            <a v-else-if="replicationHttpURL(row.source_url)" class="replication-source-link" :href="replicationHttpURL(row.source_url)" target="_blank" rel="noopener noreferrer" :title="row.source_url">{{ row.reference_title || row.source_url }}</a>
            <span v-else>—</span>
          </template>
          <template #progress="{ row }"><ReplicationProgress :task="row" /></template>
          <template #created_at="{ row }">{{ formatPublicationTime(row.created_at) }}</template>
          <template #op="{ row }">
            <ResourceRowActions>
              <t-button variant="text" size="small" @click="openDetail(row.id)">详情</t-button>
              <span v-for="action in replicationActions(row, actor)" :key="action.key" :title="action.reason">
                <ReplicationPublicationLink v-if="!action.disabled && ['edit-batch', 'process-batch'].includes(action.key)" variant="text" size="small" :to="action.key === 'edit-batch' ? replicationLinks(row).editBatch : replicationLinks(row).batch">{{ action.label }}</ReplicationPublicationLink>
                <t-button v-else variant="text" size="small" :disabled="action.disabled" :aria-description="action.reason || undefined" @click="openDetail(row.id, action.key)">{{ action.label }}</t-button>
              </span>
            </ResourceRowActions>
          </template>
          <template #empty>
            <ResourceEmptyState v-if="!loading" :title="activeFilter ? '没有符合筛选条件的任务' : '暂无复刻任务'">
              <t-button v-if="activeFilter" variant="outline" @click="reset">重置筛选</t-button>
              <t-button v-else-if="canCreate" variant="outline" :disabled="Boolean(categoryError)" @click="createExternal">新增</t-button>
            </ResourceEmptyState>
          </template>
        </t-table>
      </ResourceCard>
    </template>
    <ReplicationDetail v-else-if="detail" :key="detail.id" :task="detail" :actor="actor" :category-name="categoryName(detail.category_id)"
      :strategy-name="strategyName(detail)" :account-names="accountNames" :busy="busy" :pending="pendingHere" :waiting-for-publish="waitingForPublish"
      @back="back" @action="handleAction" @replay="replay" @overlay="previewOpen = $event" @navigate="rememberScroll" />
    <ResourceDetailPage v-else title="复刻任务详情" @back="back">
      <t-loading v-if="loading" size="small" text="正在加载" />
      <ResourceEmptyState v-else-if="detailError" :title="[403, 404].includes(detailError.status) ? '任务不存在或无权查看' : '任务详情加载失败'" :description="detailError.message">
        <t-button v-if="![403, 404].includes(detailError.status)" variant="outline" @click="read()">重试</t-button>
      </ResourceEmptyState>
    </ResourceDetailPage>
    <ReplicationEditor v-if="editor" :task="editor.task" :source-id="editor.sourceId" :actor="actor" :categories="categories"
      @close="closeEditor" @saved="onSaved" @busy="editorBusy = $event" />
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
.replication-configuration { display: grid; gap: 4px; }
.replication-source-link { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
