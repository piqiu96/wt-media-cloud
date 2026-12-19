<script setup>
import { platformCoverProfiles } from '../platformContent.js';
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from "vue-router";
import ResourcePageLayout from "../../../shared/ui/resource/ResourcePageLayout.vue";
import { batchStatus, batchListActions, batchActionLabel, batchRecordLabel } from "../batchPresentation.js";
import { presentBatchIssues } from "../batchIssuePresentation.js";
import ResourceCard from "../../../shared/ui/resource/ResourceCard.vue";
import ResourceDetailPage from "../../../shared/ui/resource/ResourceDetailPage.vue";
import ResourceEditorPage from "../../../shared/ui/resource/ResourceEditorPage.vue";
import ResourceFilterBar from "../../../shared/ui/resource/ResourceFilterBar.vue";
import ResourceEmptyState from "../../../shared/ui/resource/ResourceEmptyState.vue";
import ResourceOverlay from "../../../shared/ui/resource/ResourceOverlay.vue";
import ResourceId from "../../../shared/ui/resource/ResourceId.vue";
import ResourceNameLink from "../../../shared/ui/resource/ResourceNameLink.vue";
import ResourceRowActions from "../../../shared/ui/resource/ResourceRowActions.vue";
import { opColumnWidth } from "../../../shared/ui/resource/opColumnWidth.js";
import ResourceSection from "../../../shared/ui/resource/ResourceSection.vue";
import ResourceStatusBadge from "../../../shared/ui/resource/ResourceStatusBadge.vue";
import ResourceWizardSteps from "../../../shared/ui/resource/ResourceWizardSteps.vue";
import ResourceStatGrid from "../../../shared/ui/resource/ResourceStatGrid.vue";
import ResourceFieldHelp from "../../../shared/ui/resource/ResourceFieldHelp.vue";
import ResourceRequiredLabel from "../../../shared/ui/resource/ResourceRequiredLabel.vue";
import FeedbackAlert from "../../../shared/ui/feedback/FeedbackAlert.vue";
import { feedback } from "../../../shared/ui/feedback/index.js";
import { createComposeClient } from "../../../shared/api/compose.js";
import { createSessionClient } from "../../../shared/api/session.js";
import { createPublicationBatchClient } from "../../../shared/api/publication.js";
import { createPublicationDraftClient } from "../../../shared/api/publicationDraft.js";
import { createFilesClient } from "../../../shared/api/files.js";
import { canRunLocalAgent } from "../../../utils.js";
import { platformLabel } from "../../../shared/utils/platforms.js";
import { usePublicationPlatforms } from "../usePublicationPlatforms.js";
import { formatPublicationTime } from "../dateTime.js";
import { batchAccountName, batchOutputName, useBatchResourceCatalog } from "../useBatchResourceCatalog.js";
import {
  batchFormProblem, batchResourceProblem, batchInput, candidateShortfalls, configurationLabels, emptyBatch, executionLabels, groupPolicies,
  savedBatchForRequest, sendNewBatch, snapshot,
} from "../batchPreparation.js";
import BatchResourceSetup from "../components/BatchResourceSetup.vue";
import BatchCandidateWorkspace from "../components/BatchCandidateWorkspace.vue";
import BatchExecutionControls from "../components/BatchExecutionControls.vue";
import BatchReadonlyBody from "../components/BatchReadonlyBody.vue";
import BatchFormalTasks from "../components/BatchFormalTasks.vue";
import { batchPhases, batchTaskLocation, batchTaskReturn, batchPendingCount } from "../batchExecution.js";
import "../batchPreparation.css";
import {planReturn} from "../planPreparation.js";
import { replicationReturn } from "../../work/replication.js";

const api = createPublicationBatchClient();
const session = createSessionClient();
const compose = createComposeClient();
const files = createFilesClient();
const route = useRoute();
const router = useRouter();
const catalog = useBatchResourceCatalog();
const actor = ref(null);
const categories = ref([]);
const listFilters = ref({});
const list = ref({ items: [], total: 0 });
const detail = ref(null);
const review = ref(null);
const form = ref(null);
const records = ref({ items: [], total: 0 });
const recordsLoading = ref(false);
const recordsError = ref("");
const recordPage = ref(1);
const recordTab = ref("candidates");
const formBaseline = ref("");
const step = ref(0);
const pending = ref(null);
const pendingMode = ref("ready");
const savedGuide = ref(null);
const preparedSources = new Set();
const recipes = ref({});
const coverFiles = ref({});
const coverDraftKeys = ref({});
const loading = ref(false);
const saving = ref(false);
const preparing = ref(false);
const validating = ref(false);
const pageError = ref("");
const draftError = ref("");
const resourceError = ref("");
const formError = ref("");
const issueRowKey = ref("");
const listRoot = ref(null);
const stageHost = ref(null);
const newDraft = ref(null);
const persisted = ref(false);
const executionControls = ref(null);
const executionBusy = ref(false);
const pendingExecution = ref(false);
const taskScope = ref({});
const taskPanel = ref(null);
const taskTable = ref(null);
let launchAfterNavigation = null;
let executionReadSequence = 0;
let executionRefresh = null;
let epoch = 0;
let recordEpoch = 0;
let reviewEpoch = 0;
let listScroll = 0;
let allowLeave = false;
let disposed = false;
let routeDraftReady = false;

const steps = [{ title: "选资源与配对" }, { title: "内容配置与审阅" }, { title: "确认与保存" }];
const listFields = [
  { colKey: 'id', title: '批次 ID', width: 96 },
  { colKey: 'name', title: '批次名称', width: 160 },
  { colKey: 'platform', title: '发布平台', width: 88 },
  { colKey: 'plan', title: '所属计划', width: 104 },
  { colKey: 'coverage', title: '发布目标', width: 112 },
  { colKey: 'progress', title: '发布进度', width: 108 },
  { colKey: 'state', title: '批次状态', width: 112 },
  { colKey: 'updated_at', title: '最近更新', width: 148 },
];
const batchPending = batchPendingCount;
const batchRate = b => Number(targetSum(b.targets))>0?Math.round((b.execution?.published_count||0)/targetSum(b.targets)*10000)/100:0;
const recordColumns = [
  { colKey: "created_at", title: "时间", width: 190 },
  { colKey: "event", title: "事件", width: 250 },
  { colKey: "actor", title: "操作人", width: 160 },
];
const platforms = usePublicationPlatforms();
const platformOptions = platforms.options;
const options = labels => Object.entries(labels).map(([value, label]) => ({ value, label }));
const categoryOptions = computed(() => categories.value.filter(item => item.enabled !== false).map(item => ({ label: item.name, value: String(item.id) })));
const canPrepare = computed(() => canRunLocalAgent(actor.value));
const rawQuery = (key) => typeof route.query[key] === "string" ? route.query[key] : "";
const view = computed(() => {
  const mode = rawQuery("view");
  if (mode === "create") return mode;
  return ["edit", "detail", "copy"].includes(mode) && /^[1-9][0-9]*$/.test(rawQuery("id")) ? mode : "list";
});
const pageNum = computed(() => Math.max(1, Number.parseInt(rawQuery("page"), 10) || 1));
const pageSize = computed(() => [10, 20, 50].find(size => size === Number(rawQuery("page_size"))) || 10);
const dirty = computed(() => !!form.value && JSON.stringify(dirtyInput()) !== formBaseline.value);
const freeze = computed(() => saving.value || preparing.value || !!pending.value);
const canEdit = item => canPrepare.value && item?.allowed_actions?.includes("edit");
const canCopy = item => canPrepare.value && item?.allowed_actions?.includes("copy");
const formalTasks = computed(() => !!detail.value?.execution?.first_started_at);
const taskAccountOptions = computed(() => [...new Set(detail.value?.config?.candidates?.map(row => row.media_account_id) || [])]
  .filter(id => catalog.accounts.has(id)).map(value => ({ value, label: batchAccountName(catalog.accounts.get(value)) })));
const fixedResources = computed(() => view.value === "edit" && detail.value?.source_type === "replication");
const isCreating = computed(() => view.value === "create" || view.value === "copy");
const validationContext = computed(() => view.value === "edit" && detail.value
  ? { batch_id: detail.value.id, expected_revision: detail.value.revision } : {});

function categoryName(id) {
  return categories.value.find(item => String(item.id) === id)?.name || "原类目暂不可用";
}
const targetSum = targets => (targets || []).reduce((sum, target) => sum + BigInt(target.target_count), 0n).toString();
const accountName = row => batchAccountName(catalog.accounts.get(row.media_account_id));
const outputName = row => batchOutputName(catalog.outputs.get(row.composite_output_id));
const rowLabel = row => `${outputName(row)} · ${accountName(row)}`;
const configState = item => configurationLabels[item.configuration_status] || "配置状态未知";
const executionState = batchStatus;
const rowActions = item => batchListActions(item, canPrepare.value && item.operator_id === String(actor.value?.id));
const listColumns = computed(() => {
  const actionWidth = Math.max(120, ...(list.value.items || []).map(row => opColumnWidth(
    rowActions(row).map(action => batchActionLabel(action, row)), { primary: true, variant: "text" },
  ) + 12));
  return [...listFields, { colKey: "op", title: "操作", width: actionWidth, fixed: "right" }];
});
const listWidth = computed(() => `${listColumns.value.reduce((width, column) => width + column.width, 0)}px`);
function rowAction(item, action) {
  if (["edit", "copy", "detail"].includes(action)) return open(action, item);
  if (action === "process") return open("detail", item);
  return open("detail", item, { start: action });
}
const currentStage = computed(() => detail.value ? `编辑批次 · ${detail.value.name}` : "新增发布批次");
const readiness = computed(() => review.value?.readiness || null);
const listHasFilters = computed(() => ["search", "platform", "configuration_status", "execution_status"].some(rawQuery));
const reviewRows = computed(() => {
  const byRow = new Map();
  for (const issue of presentBatchIssues(readiness.value?.issues || [], form.value?.platform)) {
    const key = issue.row_key || "";
    if (!byRow.has(key)) byRow.set(key, []);
    byRow.get(key).push(issue);
  }
  return {
    batch: byRow.get("") || [],
    candidates: (form.value?.config.candidates || []).flatMap(row => byRow.has(row.row_key) ? [{ row, issues: byRow.get(row.row_key) }] : []),
  };
});
const reviewStats = computed(() => {
  const candidates = form.value.config.candidates.length;
  const incomplete = readiness.value ? reviewRows.value.candidates.length : "—";
  return [
    { key: "target", label: "目标", value: targetSum(form.value.targets) },
    { key: "candidates", label: "候选", value: candidates },
    { key: "ready", label: "已就绪", value: readiness.value ? candidates - incomplete : "—" },
    { key: "incomplete", label: "待完善", value: incomplete },
  ];
});
const shortfalls = computed(() => form.value ? candidateShortfalls(form.value).filter(entry => entry.shortfall > 0) : []);

function problem(error, fallback) {
  const issue = error?.details?.issue;
  if (issue?.row_key) issueRowKey.value = issue.row_key;
  return issue?.message || error?.message || fallback;
}

function replicationContext() {
  const direct = rawQuery("replication_return");
  if (replicationReturn(direct)) return direct;
  // 发布任务的现有返回入口只携带批次与任务筛选，复刻上下文从该任务的路由读取。
  const previousPath = router.options.history.state.back;
  if (rawQuery("tab") !== "tasks" || typeof previousPath !== "string") return "";
  const previous = router.resolve(previousPath);
  if (previous.name === "Publish" && batchTaskReturn(previous.query)?.query.id === rawQuery("id") &&
      replicationReturn(previous.query.replication_return)) return previous.query.replication_return;
  return "";
}
const replicationBackLabel = computed(() => replicationContext() ? "返回复刻任务" : undefined);

function listLocation() {
  const replication = replicationContext();
  return { ...(replication ? { replication_return: replication } : {}), ...Object.fromEntries(Object.entries(route.query).filter(([key,value]) => ["from_plan","plan_search","plan_status","plan_platform","plan_category_id","plan_page","plan_page_size","plan_scroll"].includes(key) && typeof value === "string")), ...Object.fromEntries(["search", "platform", "configuration_status", "execution_status", "page", "page_size"]
    .flatMap(key => rawQuery(key) ? [[key, rawQuery(key)]] : [])) };
}
function scrollHost(element) {
  let parent = element?.parentElement;
  while (parent && !/(auto|scroll)/.test(getComputedStyle(parent).overflowY)) parent = parent.parentElement;
  return parent || document.scrollingElement;
}
function taskContextFromRoute() {
  return {
    search: rawQuery("task_search"), status: rawQuery("task_status"), media_account_id: rawQuery("task_media_account_id"),
    page: Math.max(1, Number.parseInt(rawQuery("task_page"), 10) || 1),
    page_size: [10, 20, 50].find(size => size === Number(rawQuery("task_page_size"))) || 10,
  };
}
function taskLink(id) {
  const location = batchTaskLocation(detail.value.id, id, listLocation(), taskScope.value);
  const replication = replicationContext();
  if (replication) location.query.replication_return = replication;
  return location;
}
function showTaskStatus(status) {
  taskScope.value = { ...taskScope.value, page: 1, status };
  recordTab.value = "tasks";
  nextTick(() => taskPanel.value?.scrollIntoView({ block: "start" }));
}
async function open(mode, item, { replace = false, start = false } = {}) {
  if (view.value === "list") listScroll = scrollHost(listRoot.value)?.scrollTop || 0;
  const query = { ...listLocation(), view: mode };
  if (item) query.id = item.id;
  const launch = start && item?.revision ? {
    action: start === true ? "start" : start, id: item.id, revision: item.revision, epoch: epoch + 1, path: router.resolve({ query }).fullPath,
  } : null;
  launchAfterNavigation = launch;
  try {
    return await router[replace ? "replace" : "push"]({ query });
  } finally {
    if (launchAfterNavigation === launch) launchAfterNavigation = null;
  }
}
function back() {
  const parent = replicationReturn(replicationContext()) || planReturn(route.query);
  if (parent) return router.push(parent);
  if (view.value === "edit" && detail.value) return open("detail", detail.value);
  return router.push({ query: listLocation() });
}
function updateFilters(page = 1, size = pageSize.value) {
  const query = Object.fromEntries(Object.entries(listFilters.value).filter(([, value]) => value));
  if (page > 1) query.page = String(page);
  if (size !== 10) query.page_size = String(size);
  if (JSON.stringify(query) === JSON.stringify(listLocation())) return refresh();
  return router.replace({ query });
}
async function loadList(run) {
  const values = {};
  for (const key of ["search", "platform", "configuration_status", "execution_status"]) values[key] = rawQuery(key);
  listFilters.value = values;
  const result = await api.list({ ...values, page: pageNum.value, page_size: pageSize.value });
  if (run === epoch) list.value = result;
  await nextTick();
  if (run === epoch && listScroll) {
    const element = scrollHost(listRoot.value);
    if (element) element.scrollTop = listScroll;
    listScroll = 0;
  }
}
async function loadRecords(id = detail.value?.id, page = 1) {
  if (!id) return;
  const run = ++recordEpoch;
  recordsLoading.value = true;
  recordsError.value = "";
  recordPage.value = page;
  try {
    const data = await api.records(id, { page, page_size: 10 });
    if (run === recordEpoch) records.value = data;
  } catch (error) {
    if (run === recordEpoch) recordsError.value = problem(error, "读取记录失败");
  } finally {
    if (run === recordEpoch) recordsLoading.value = false;
  }
}
function showRecords() {
  recordTab.value = "records";
  return loadRecords(detail.value.id, recordPage.value);
}

function coverDraftKey(row) {
  if (!Object.hasOwn(coverDraftKeys.value, row.row_key)) {
    coverDraftKeys.value = { ...coverDraftKeys.value, [row.row_key]: crypto.randomUUID() };
  }
  return coverDraftKeys.value[row.row_key];
}
function payload() {
  const coverKeys = Object.fromEntries((form.value?.config.candidates || [])
    .filter(row => Object.hasOwn(coverDraftKeys.value, row.row_key))
    .map(row => [row.row_key, coverDraftKeys.value[row.row_key]]));
  return { form: form.value, recipes: recipes.value, cover_draft_keys: coverKeys, step: step.value, pending: pending.value, pending_mode: pendingMode.value };
}
function dirtyInput() {
  return view.value === "edit" ? { form: form.value, recipes: recipes.value } : payload();
}
function updateCoverResources(configuration, resources) {
  for (const entry of resources || []) {
    const row = configuration.config.candidates.find(item => item.row_key === entry.row_key);
    if (!row) continue;
    for (const profile of platformCoverProfiles(configuration.platform)) {
      const resource_path = entry[profile.file.replace("_file_id", "_resource_path")];
      if (resource_path && (view.value === "detail" || !row.content[profile.crop])) {
        const fileId = row.content[profile.file];
        const previous = coverFiles.value[row.row_key]?.[profile.key];
        coverFiles.value[row.row_key] = {
          ...coverFiles.value[row.row_key],
          [profile.key]: { ...(previous?.fileId === fileId && previous), fileId, resource_path },
        };
      }
    }
  }
}
function savedCoverURL(row, profile) {
  if (!profile) return undefined;
  const selected = coverFiles.value[row.row_key]?.[profile.key];
  try { return selected?.fileId === row.content[profile.file] ? files.resourceURL(selected) : undefined; }
  catch { return undefined; }
}
function restore(value) {
  if (!value?.form) return;
  form.value = emptyBatch(value.form);
  recipes.value = value.recipes || {};
  const restored = value.cover_draft_keys || {};
  coverDraftKeys.value = Object.fromEntries(form.value.config.candidates.flatMap(row => {
    const key = Object.hasOwn(restored, row.row_key) ? restored[row.row_key] : '';
    return typeof key === 'string' && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(key)
      ? [[row.row_key, key]] : [];
  }));
  step.value = Math.max(0, Math.min(2, value.step || 0));
  pending.value = value.pending || null;
  pendingMode.value = value.pending_mode === "draft" ? "draft" : "ready";
  if (pending.value) step.value = 2;
}
async function leaveSaved(saved, publish = false) {
  allowLeave = true;
  try {
    if (publish) return await open("detail", saved, { replace: true, start: true });
    const replication = replicationReturn(replicationContext());
    if (replication) return await router.push(replication);
    if (saved.plan_id) {
      return await router.push(planReturn(route.query) || { name: "PublishPlans", query: { view: "detail", id: saved.plan_id } });
    }
    return await router.replace({ query: listLocation() });
  } finally {
    allowLeave = false;
  }
}
async function closeSavedGuide(publish = false) {
  const saved = savedGuide.value;
  if (!saved) return;
  savedGuide.value = null;
  await leaveSaved(saved, publish);
}
async function finishSaved(saved, mode) {
  routeDraftReady = false;
  formBaseline.value = JSON.stringify(dirtyInput());
  if (replicationContext()) {
    feedback.toast.success("发布内容已更新");
    await leaveSaved(saved);
    return;
  }
  if (mode === "ready" && saved.configuration_status === "ready" && !saved.plan_id &&
    saved.execution_status === "not_started" && saved.operator_id === String(actor.value?.id) &&
    saved.allowed_actions?.includes("start")) {
    savedGuide.value = saved;
    return;
  }
  feedback.toast.success(mode === "draft" ? "批次草稿已保存" : "批次已保存");
  await leaveSaved(saved);
}
async function finishCreated(saved, mode = pendingMode.value) {
  routeDraftReady = false;
  const key = pending.value?.request_key;
  if (newDraft.value && key) {
    try {
      const local = await newDraft.value.get();
      if (local.payload?.pending?.request_key === key) await newDraft.value.clear();
    } catch (error) {
      feedback.toast.info(problem(error, "批次已保存，续编清理未完成"));
    }
  }
  pending.value = null;
  await finishSaved(saved, mode);
}

async function syncExecutionDetail(latest, background = false, reloadTasks = true) {
  const id = detail.value?.id;
  if (view.value !== "detail" || !id || (background && (executionBusy.value || pendingExecution.value))) return;
  const run = epoch;
  const hasLatest = latest?.id === id;
  while (!hasLatest && executionRefresh?.run === run) {
    if (background) return executionRefresh.promise;
    await executionRefresh.promise;
    if (run !== epoch) return;
  }
  const read = ++executionReadSequence;
  const current = () => run === epoch && read === executionReadSequence;
  const promise = (async () => {
    try {
      const updated = hasLatest ? latest : await api.get(id);
      if (!current() || updated.id !== id) return;
      const previouslyStarted = formalTasks.value;
      const previousCounts = detail.value.execution?.task_counts;
      const updatedCounts = updated.execution?.task_counts;
      const reviewsSettled = ["scheduled", "reviewing"].some((status) =>
        (previousCounts?.[status] ?? 0) !== (updatedCounts?.[status] ?? 0));
      detail.value = updated;
      if (!previouslyStarted && formalTasks.value) recordTab.value = "tasks";
      if (!background) loadRecords(id, recordPage.value);
      if ((reloadTasks || reviewsSettled) && previouslyStarted && recordTab.value === "tasks") {
        await nextTick();
        if (current()) await taskTable.value?.refresh();
      }
    } catch (error) {
      if (!background && current()) resourceError.value = problem(error, "重新读取批次状态失败");
    }
  })();
  executionRefresh = { run, promise };
  try {
    await promise;
  } finally {
    if (executionRefresh?.promise === promise) executionRefresh = null;
  }
}

function retryListAlerts() {
  if (platforms.error.value) void platforms.reload();
  if (pageError.value || resourceError.value) void refresh();
}

async function refresh() {
  const run = ++epoch;
  // Consume this navigation's intent before any asynchronous detail read.
  const launch = launchAfterNavigation;
  launchAfterNavigation = null;
  recordEpoch++;
  validating.value = false;
  executionBusy.value = false;
  pendingExecution.value = false;
  loading.value = true;
  form.value = null;
  detail.value = null;
  review.value = null;
  pending.value = null;
  pendingMode.value = "ready";
  savedGuide.value = null;
  preparedSources.clear();
  newDraft.value = null;
  pageError.value = "";
  draftError.value = "";
  resourceError.value = "";
  formError.value = "";
  issueRowKey.value = "";
  recordTab.value = "candidates";
  taskScope.value = taskContextFromRoute();
  records.value = { items: [], total: 0 };
  recordsLoading.value = false;
  recordPage.value = 1;
  recipes.value = {};
  coverFiles.value = {};
  coverDraftKeys.value = {};
  persisted.value = false;
  step.value = 0;
  routeDraftReady = false;
  try {
    const user = await session.me();
    if (run !== epoch) return;
    actor.value = user;
    if (view.value === "list") {
      await Promise.all([
        loadList(run),
        compose.listCategories({ scope: "all" })
          .then(result => { if (run === epoch) categories.value = result || []; })
          .catch(error => { if (run === epoch) resourceError.value = problem(error, "类目读取失败"); }),
      ]);
      return;
    }
    const id = rawQuery("id");
    if (view.value !== "create") {
      const value = await api.get(id);
      if (run !== epoch) return;
      detail.value = value;
      if (view.value === "edit" && !canEdit(value)) throw new Error("此批次当前不允许编辑");
      if (view.value === "copy" && !canCopy(value)) throw new Error("仅可复制本人已结束或已取消的批次");
    }
    if (isCreating.value && !canPrepare.value) throw new Error("当前角色可查看批次记录");
    const loadingCategories = compose.listCategories({ scope: view.value === "detail" ? "all" : undefined })
      .then(result => { if (run === epoch) categories.value = result || []; })
      .catch(error => { if (run === epoch) resourceError.value = problem(error, "类目读取失败"); });
    if (view.value === "detail") {
      recordTab.value = formalTasks.value ? "tasks" : "candidates";
      const configuration = emptyBatch(detail.value);
      updateCoverResources(configuration, detail.value.readiness?.cover_resources);
      await Promise.all([
        loadingCategories,
        loadRecords(detail.value.id,1),
        catalog.hydrate(configuration.config, { owner: detail.value.operator_id, platform: detail.value.platform, readOnly: !canEdit(detail.value) })
          .catch(error => { if (run === epoch) resourceError.value = problem(error, "部分资源名称读取失败"); }),
      ]);
      if (run === epoch && launch?.epoch === run && launch.path === route.fullPath && launch.id === id) {
        if (detail.value.revision !== launch.revision) {
          feedback.toast.info("批次配置已变化，请核对当前详情后重新操作");
        } else if (!resourceError.value) {
          await nextTick();
          if (run === epoch && detail.value?.revision === launch.revision) executionControls.value?.open(launch.action);
        }
      }
      return;
    }
    if (view.value === "edit") {
      form.value = emptyBatch(detail.value);
      if (fixedResources.value) step.value = 1;
      updateCoverResources(form.value, detail.value.readiness?.cover_resources);
    } else {
      const client = createPublicationDraftClient({ userId: user.id, draftType: "batch" });
      newDraft.value = client;
      persisted.value = client.persistent;
      let local;
      let draftReadable = false;
      try {
        local = (await client.get()).payload;
        draftReadable = true;
      } catch (error) {
        if (run === epoch) draftError.value = problem(error, "读取续编失败");
      }
      if (run !== epoch) return;
      if (view.value === "copy") {
        if (!draftReadable) return;
        if (local?.pending) throw new Error("有待确认的批次保存，请先在新建批次中确认原请求");
        if (local?.form && !await feedback.confirmWarning({
          title: "替换新建批次续编", message: "复制将替换当前新建批次的续编输入。", confirmText: "复制批次",
        })) {
          allowLeave = true;
          return open("detail", detail.value);
        }
        if (run !== epoch) return;
        const source = await api.copy(id, detail.value.revision);
        if (run !== epoch) return;
        detail.value = null;
        form.value = emptyBatch(source);
        form.value.name = `${source.name.slice(0, 95)}（副本）`;
      } else {
        form.value = emptyBatch();
        restore(local);
      }
    }
    form.value.execution_setting.exception_task_limit ??= 3;
    formBaseline.value = JSON.stringify(dirtyInput());
    if (pending.value) {
      try {
        const recovered = await savedBatchForRequest(api, pending.value.request_key);
        if (run !== epoch) return;
        if (recovered) return finishCreated(recovered);
        formError.value = "已保留原保存请求，请查询或重试";
      } catch (error) {
        if (run === epoch) formError.value = problem(error, "暂时无法查询原保存结果");
      }
    }
    const configuration = form.value;
    const sources = new Map();
    const previews = configuration.config.candidates.flatMap(row => platformCoverProfiles(configuration.platform).map(async profile => {
      const crop = row.content[profile.crop];
      const fileId = crop?.source_file_id || row.content[profile.file];
      if (!fileId || fileId === "0" || (!crop && coverFiles.value[row.row_key]?.[profile.key]?.resource_path)) return;
      if (!sources.has(fileId)) sources.set(fileId, files.get(fileId));
      try {
        const source = await sources.get(fileId);
        if (run !== epoch) return;
        const filesBySlot = coverFiles.value[row.row_key] ||= {};
        filesBySlot[profile.key] = { ...source, fileId, crop };
      } catch {
        if (run === epoch) resourceError.value = "部分封面原图不可用，请重新选择";
      }
    }));
    await Promise.all([
      ...previews,
      loadingCategories,
      catalog.hydrate(configuration.config, { owner: user.id, platform: configuration.platform })
        .catch(error => { if (run === epoch) resourceError.value = problem(error, "部分资源读取失败，已保留原配置"); }),
    ]);
    if (run === epoch) {
      routeDraftReady = true;
      if (step.value === 2 && !pending.value) void validate();
    }
  } catch (error) {
    if (run === epoch) pageError.value = problem(error, "读取批次失败");
  } finally {
    if (run === epoch) loading.value = false;
  }
}
watch(() => route.fullPath, refresh, { immediate: true });
watch(() => form.value?.name, name => {
  if (name?.trim() && formError.value === "请填写批次名称") formError.value = "";
});
watch(() => JSON.stringify(payload()), () => {
  if (!routeDraftReady || !form.value || !newDraft.value || !newDraft.value.web || !dirty.value) return;
  try { newDraft.value.remember(snapshot(payload())); } catch (error) { draftError.value = problem(error, "暂存输入失败"); }
});

async function checkIdentity() {
  const current = await session.me();
  if (disposed || String(current.id) !== String(actor.value?.id) || !canRunLocalAgent(current))
    throw new Error("登录账号已变化，请重新打开发布批次");
}
async function save(mode = "ready") {
  if (saving.value || preparing.value || validating.value || !form.value || savedGuide.value) return;
  formError.value = "";
  issueRowKey.value = "";
  const localProblem = batchFormProblem(form.value);
  if (!pending.value && localProblem) {
    formError.value = localProblem;
    if (!fixedResources.value && (!form.value.name.trim() || !form.value.targets.length)) step.value = 0;
    return;
  }
  saving.value = true;
  try {
    await checkIdentity();
    if (!pending.value && mode === "ready") {
      const configuration = form.value;
      const result = await readReadiness(batchInput(configuration));
      review.value = { readiness: result };
      updateCoverResources(configuration, result.cover_resources);
      if (!result.ready) {
        formError.value = "请完善批次配置后保存";
        return;
      }
    }
    if (detail.value && view.value === "edit") {
      const saved = await api.update(detail.value.id, {
        ...batchInput(form.value), name: form.value.name.trim(), expected_revision: detail.value.revision,
      });
      if (!saved?.id || !saved?.revision) throw new Error("保存响应不完整，请重新核对批次记录");
      await finishSaved(saved, mode);
      return;
    }
    const retry = !!pending.value;
    if (!pending.value) {
      const input = { ...batchInput(form.value), name: form.value.name.trim(), request_key: crypto.randomUUID() };
      // Persist the original frozen request before sending it.
      await newDraft.value.save(snapshot({ ...payload(), pending: input, pending_mode: mode }));
      pending.value = input;
      pendingMode.value = mode;
    }
    await finishCreated(await sendNewBatch(api, pending.value, { retry }));
  } catch (error) {
    if (error.batchSaveRejected) {
      pending.value = null;
      try { await newDraft.value.save(snapshot(payload())); }
      catch (failure) { draftError.value = problem(failure, "续编保存失败，当前输入已保留"); }
    }
    formError.value = problem(error, "保存失败，当前输入已保留");
  } finally {
    saving.value = false;
  }
}

async function readReadiness(input) {
  const result = await api.validate({ ...input, ...validationContext.value });
  if (typeof result?.ready !== "boolean" || !Array.isArray(result.issues)) throw new Error("批次检查结果不完整，请重试");
  return result;
}
async function validate() {
  if (!form.value || saving.value || pending.value) return;
  const check = ++reviewEpoch;
  const configuration = form.value;
  const localProblem = batchFormProblem(configuration, { requireName: false });
  if (localProblem) {
    validating.value = false;
    review.value = { error: localProblem };
    return;
  }
  const input = batchInput(configuration);
  const fingerprint = JSON.stringify(input);
  const run = epoch;
  const isCurrent = () => run === epoch && check === reviewEpoch && JSON.stringify(batchInput(form.value)) === fingerprint;
  validating.value = true;
  review.value = null;
  try {
    const result = await readReadiness(input);
    if (!isCurrent()) return;
    review.value = { readiness: result };
    updateCoverResources(configuration, result.cover_resources);
  } catch (error) {
    if (isCurrent()) review.value = { error: problem(error, "批次检查失败") };
  } finally {
    if (run === epoch && check === reviewEpoch) validating.value = false;
  }
}
function goStep(next, key = "") {
  if (freeze.value) return;
  if (fixedResources.value && next < 1) return;
  if (step.value === 0 && next === 1) {
    formError.value = batchResourceProblem(form.value);
    if (formError.value) {
      nextTick(() => stageHost.value?.querySelector(!form.value.name.trim() ? '[aria-label="批次名称"] input' : '.t-input-number input')?.focus());
      return;
    }
  }
  formError.value = "";
  issueRowKey.value = typeof key === "string" ? key : "";
  if (step.value === 2 && next !== 2) {
    reviewEpoch++;
    validating.value = false;
  }
  step.value = next;
  if (next === 2) validate();
  if (!issueRowKey.value) nextTick(() => {
    stageHost.value?.scrollIntoView({ block: "start" });
    stageHost.value?.focus({ preventScroll: true });
  });
}
async function guardNavigation(to, from) {
  if (allowLeave) {
    allowLeave = false;
    return true;
  }
  if (to.fullPath === from.fullPath) return true;
  if (saving.value || preparing.value || executionBusy.value) return false;
  if (!dirty.value || !form.value || pending.value) return true;
  if (isCreating.value && !persisted.value) return true;
  const creation = isCreating.value;
  return feedback.confirmWarning({
    title: creation ? "离开批次配置" : "离开批次编辑",
    message: creation ? "当前修改尚未保存到本机续编，返回后只能恢复上次保存的输入。" : "当前修改尚未保存，离开后将丢失。",
    confirmText: "离开",
  });
}
const executionPolling = computed(() => view.value === "detail" &&
  (["running", "paused", "stopping"].includes(detail.value?.execution_status) ||
    ["scheduled", "reviewing"].some((status) => detail.value?.execution?.task_counts?.[status] > 0)));
watch(executionPolling, (enabled, _previous, onCleanup) => {
  if (!enabled) return;
  let timer;
  let active = true;
  onCleanup(() => {
    clearTimeout(timer);
    active = false;
  });
  async function poll() {
    await syncExecutionDetail(null, true);
    if (active && executionPolling.value) timer = setTimeout(poll, 5000);
  }
  timer = setTimeout(poll, 5000);
});
onBeforeRouteUpdate(guardNavigation);
onBeforeRouteLeave(guardNavigation);
onBeforeUnmount(() => {
  disposed = true;
  launchAfterNavigation = null;
  epoch++;
  recordEpoch++;
});
</script>

<template>
  <div v-if="view === 'list'" ref="listRoot">
    <ResourcePageLayout title="发布批次" class="publication-batches resource-list-page">
      <template #actions><t-button v-if="canPrepare" theme="primary" @click="open('create')">新增批次</t-button></template>
      <template #alert>
      <FeedbackAlert v-if="platforms.error.value || pageError || resourceError" :theme="platforms.error.value || pageError ? 'error' : 'warning'"
        :message="[platforms.error.value, pageError, resourceError].filter(Boolean).join('；')">
        <t-button theme="primary" variant="text" :disabled="loading || platforms.loading.value" @click="retryListAlerts">重试</t-button>
      </FeedbackAlert>
      </template>
    <ResourceCard class="resource-list-card resource-list-panel">
      <ResourceFilterBar>
        <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">搜索批次</span>
          <t-input v-model="listFilters.search" aria-label="搜索批次" placeholder="输入批次名称或批次 ID" :maxlength="100" clearable @enter="updateFilters()" />
        </label>
        <label v-for="filter in [
          { key: 'platform', label: '平台', options: platformOptions },
          { key: 'configuration_status', label: '配置状态', options: options(configurationLabels) },
          { key: 'execution_status', label: '执行状态', options: options(executionLabels) },
        ]" :key="filter.key" class="wt-filter-field">
          <span class="wt-filter-field__label">{{ filter.label }}</span>
          <t-select v-model="listFilters[filter.key]" :options="filter.options" :aria-label="filter.label" placeholder="全部" clearable />
        </label>
        <div class="wt-filter-actions">
          <t-button theme="primary" :disabled="loading" @click="updateFilters()">查询</t-button>
          <t-button theme="default" :disabled="loading" @click="listFilters = {}; updateFilters()">重置</t-button>
        </div>
      </ResourceFilterBar>
      <div class="table-scroll-wrap resource-data-table">
        <t-table class="wt-resource-table" :columns="listColumns" :data="list.items || []" row-key="id" :loading="loading"
           :scroll="{ x: listWidth }">
          <template #empty>
            <ResourceEmptyState v-if="!loading" :variant="pageError ? 'error' : listHasFilters ? 'filtered-empty' : 'empty'"
              :title="!pageError && !listHasFilters ? '暂无发布批次' : undefined"
              @action="pageError ? retryListAlerts() : (listFilters = {}, updateFilters())" />
          </template>
          <template #id="{ row }"><ResourceId :value="row.id" label="批次 ID" /></template>
          <template #name="{ row }"><ResourceNameLink @click="open('detail', row)">{{ row.name }}</ResourceNameLink></template>
          <template #platform="{ row }">{{ row.platform === 'baidu' ? '百家号' : platformLabel(row.platform) }}</template>
          <template #plan="{row}"><span class="batch-cell-text">{{row.plan_name||'独立批次'}}</span></template>
          <template #coverage="{ row }"><strong class="batch-target-value">{{targetSum(row.targets)}} <span>条</span></strong><small class="batch-muted batch-task-block">{{row.targets.map(t=>categoryName(t.category_id)+' '+t.target_count).join(' · ')}}</small></template>
          <template #progress="{row}"><span v-if="!row.execution?.first_started_at">—</span><template v-else><div class="batch-progress-title"><span>{{row.execution.published_count}} / {{targetSum(row.targets)}}</span><span>{{batchRate(row)}}%</span></div><t-progress color="var(--wt-primary)" :percentage="Math.min(batchRate(row),100)" :label="false" :stroke-width="6"/></template></template>
          <template #state="{row}">
            <ResourceStatusBadge :label="executionState(row)" :tone="batchPending(row) ? 'warning' : row.execution_status === 'running' ? 'info' : 'neutral'" />
            <small v-if="row.execution?.first_started_at && batchPending(row) > 0" class="batch-muted batch-task-block">{{ batchPending(row) }} 项异常</small>
            <small v-if="row.execution_status === 'not_started'" class="batch-muted batch-task-block">{{ configState(row) }}</small>
            <small v-if="['running','paused','stopping'].includes(row.execution_status) && row.execution?.phase && row.execution.phase!==row.execution_status && batchPhases[row.execution.phase]!==executionState(row)" class="batch-muted batch-task-block">{{ batchPhases[row.execution.phase] }}</small>
            <small v-if="row.execution?.stopped_at && !['ended','cancelled'].includes(row.execution_status)" class="batch-muted batch-task-block">已终止后续派发</small>
          </template>
          <template #updated_at="{ row }">{{ formatPublicationTime(row.updated_at) }}</template>
          <template #op="{ row }"><ResourceRowActions class="batch-list-actions">
            <t-button v-for="(action,index) in rowActions(row)" :key="action" :theme="action === 'stop' ? 'danger' : 'primary'" variant="text" size="small"
              :class="{ 'is-primary': index === 0, 'is-danger': action === 'stop' }"
              @click="rowAction(row,action)">{{batchActionLabel(action,row)}}</t-button>
          </ResourceRowActions></template>
        </t-table>
      </div>
      <div class="pagination-bar">
        <t-pagination :current="pageNum" :page-size="pageSize" :total="list.total" :page-size-options="[10, 20, 50]"
          :show-jumper="false" @current-change="updateFilters($event)" @page-size-change="updateFilters(1, $event)" />
      </div>
    </ResourceCard>
    </ResourcePageLayout>
  </div>

  <ResourceDetailPage v-else-if="view === 'detail' && detail" :title="detail.name" :back-label="replicationBackLabel" :busy="executionBusy" @back="back">
    <template #alert>
      <FeedbackAlert v-if="recordsError || resourceError" :theme="recordsError ? 'error' : 'warning'"
        :message="[recordsError, resourceError].filter(Boolean).join('；')">
        <t-button v-if="recordsError" variant="text" @click="loadRecords(detail.id, recordPage)">重新读取记录</t-button>
      </FeedbackAlert>
    </template>
    <BatchReadonlyBody :batch="detail" :category-name="categoryName" :task-link="taskLink" :resource-catalog="catalog" :coverURL="(row,key)=>savedCoverURL(row,platformCoverProfiles(detail.platform).find(p=>p.file.replace('_file_id','_resource_path')===key))" @tasks="showTaskStatus">
      <template #tasks><div ref="taskPanel">          <BatchFormalTasks ref="taskTable" :batch="detail" :account-options="taskAccountOptions" :account-name="accountName" :output-name="outputName"
            :task-link="taskLink" :scope="taskScope" active @scope="taskScope = $event"
            @refresh-summary="syncExecutionDetail(null, false, false)" />
</div></template>
      <template #records>          <div class="batch-tab">
            <div class="table-scroll-wrap resource-data-table">
              <t-table class="wt-resource-table" :columns="recordColumns" :data="records.items || []" row-key="id"
                :loading="recordsLoading" :scroll="{ x: '600px' }" :empty="recordsError ? '读取失败' : '暂无操作记录'">
                <template #created_at="{ row }">{{ formatPublicationTime(row.created_at) }}</template>
                <template #event="{ row }">{{ batchRecordLabel(row.event) }}</template>
                <template #actor="{ row }">{{ row.actor_name || (row.actor_id === String(actor?.id) ? '本人' : row.actor_id ? '操作用户' : '系统') }}</template>
              </t-table>
            </div>
            <div class="pagination-bar">
              <t-pagination :current="recordPage" :page-size="10" :total="records.total" :show-jumper="false" :show-page-size="false"
                @current-change="loadRecords(detail.id, $event)" />
            </div>
          </div>
</template>
    </BatchReadonlyBody>
    <template #footer>
      <span v-if="!canPrepare || detail.operator_id !== String(actor?.id)" class="resource-footer-status batch-muted">
        {{ !canPrepare ? '当前角色可查看批次' : detail.operator_id !== String(actor?.id) ? '批次配置由所属运营处理' : '当前状态不允许编辑或复制' }}
      </span>
      <t-button v-if="canEdit(detail) && !pendingExecution" theme="default" variant="outline" :disabled="executionBusy" @click="open('edit', detail)">编辑</t-button>
      <BatchExecutionControls ref="executionControls" :batch="detail" :actor="actor" :row-label="rowLabel" :category-name="categoryName"
        :task-link="taskLink" @updated="syncExecutionDetail" @busy="executionBusy = $event" @pending="pendingExecution = $event" />
    </template>
  </ResourceDetailPage>

  <ResourceEditorPage v-else-if="form && !loading" class="resource-form-actions-scope" :title="currentStage" :back-label="replicationBackLabel || (view === 'edit' ? '返回批次详情' : '返回列表')"
    :busy="saving || preparing" @back="back">
    <template #alert>
      <FeedbackAlert v-if="resourceError || draftError || formError || (step === 2 && review?.error)"
        :theme="draftError || (formError && !pending) ? 'error' : 'warning'"
        :message="[resourceError, draftError, formError, step === 2 && review?.error].filter(Boolean).join('；')" />
    </template>
    <div ref="stageHost" tabindex="-1" class="batch-stack batch-editor">
      <ResourceWizardSteps :steps="fixedResources ? steps.slice(1) : steps" :current="step - (fixedResources ? 1 : 0)"
        :allow-step-jump="!freeze" @step-change="goStep($event + (fixedResources ? 1 : 0))" />
      <BatchResourceSetup v-if="step === 0" :form="form" :catalog="catalog" :categories="categoryOptions"
         :actor="actor" :recipes="recipes" :cover-files="coverFiles" :validation-context="validationContext" :inherited-targets="!!detail?.plan_id" :copied="view === 'copy'" :platform-locked="view === 'edit'" :disabled="freeze" @work="preparing = $event" />
      <BatchCandidateWorkspace v-if="step === 1" :form="form" :catalog="catalog" :categories="categoryOptions"
        :actor="actor" :recipes="recipes" :cover-files="coverFiles" :cover-draft-key="coverDraftKey" :disabled="freeze" resources-locked :focus-key="issueRowKey"
        :validation-context="validationContext" :validation-issues="readiness?.issues || []" :prepared-sources="preparedSources"
        @changed="review = null" @work="preparing = $event" />
      <template v-if="step === 2">
        <ResourceCard>
          <ResourceSection title="配置摘要">
            <ResourceStatGrid :items="reviewStats" inset />
            <p v-if="pending" class="batch-muted">上次保存结果待确认。</p>
            <div v-else class="batch-inline batch-section-actions">
              <span v-if="validating" role="status" class="batch-muted">正在检查资源和内容</span>
              <t-button v-else-if="review?.error" theme="default" :disabled="freeze" @click="validate">重新检查</t-button>
            </div>
            <div v-if="shortfalls.length || reviewRows.batch.length || reviewRows.candidates.length"
              class="resource-data-table resource-embedded-table batch-review-issues">
              <table>
                <thead>
                  <tr>
                    <th style="width: 34%">对象</th>
                    <th>待完善说明</th>
                    <th style="width: 96px">操作</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="entry in shortfalls" :key="`shortfall-${entry.category_id}`">
                    <td>{{ categoryName(entry.category_id) }}</td>
                    <td>缺少 {{ entry.shortfall }} 条候选</td>
                    <td><t-button theme="primary" variant="text" size="small" :disabled="freeze" @click="!freeze && goStep(0)">去补充</t-button></td>
                  </tr>
                  <tr v-for="(issue, index) in reviewRows.batch" :key="`batch-${index}`">
                    <td>{{ issue.category_id ? categoryName(issue.category_id) : '批次配置' }}</td>
                    <td>{{ issue.message }}</td>
                    <td>—</td>
                  </tr>
                  <tr v-for="{ row, issues } in reviewRows.candidates" :key="row.row_key">
                    <td><div class="batch-review-row-label" :title="rowLabel(row)">{{ rowLabel(row) }}</div></td>
                    <td>{{ issues.map(issue => issue.message).join('；') }}</td>
                    <td><t-button theme="primary" variant="text" size="small" :disabled="freeze" @click="!freeze && goStep(1, row.row_key)">去处理</t-button></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </ResourceSection>
        </ResourceCard>
        <ResourceCard>
          <ResourceSection title="执行设置">
            <div class="batch-settings-grid">
              <label>并发数<t-input-number theme="normal" v-model="form.execution_setting.concurrency_limit" :min="1" :decimal-places="0"
                aria-label="并发数" :disabled="freeze" /></label>
              <label>组间发布间隔（秒）<t-input-number theme="normal" v-model="form.execution_setting.group_interval_seconds" :min="0" :decimal-places="0"
                aria-label="组间发布间隔（秒）" :disabled="freeze" /></label>
              <label>组间处理<t-select v-model="form.execution_setting.between_group_policy" aria-label="组间处理" :options="groupPolicies"
                :disabled="freeze" /></label>
              <label><span class="batch-field-title"><ResourceRequiredLabel>异常任务上限</ResourceRequiredLabel><ResourceFieldHelp label="异常任务上限" content="异常任务达到该数量时，暂停发布，人工决定继续或终止。" /></span>
                <t-input-number theme="normal" v-model="form.execution_setting.exception_task_limit" aria-label="异常任务上限" :min="1" :max="4294967295"
                  :decimal-places="0" placeholder="输入正整数" :disabled="freeze" />
              </label>
            </div>
          </ResourceSection>
        </ResourceCard>
      </template>
    </div>
    <template #footer>
      <t-button v-if="step > (fixedResources ? 1 : 0) && !pending" theme="default" :disabled="freeze" @click="goStep(step - 1)">上一步</t-button>
      <t-button v-if="step < 2 && !fixedResources" theme="primary" :disabled="freeze" @click="goStep(step + 1)">下一步</t-button>
      <t-button v-if="step === 1 && fixedResources && !pending" theme="default" :disabled="freeze" @click="goStep(2)">执行设置</t-button>
      <t-button v-if="step === 2 && !pending && !fixedResources" theme="default" :disabled="freeze || validating" @click="save('draft')">保存草稿</t-button>
      <t-button v-if="step === 2 || (step === 1 && fixedResources)" theme="primary"
        :loading="saving" :disabled="preparing || validating" @click="save()">
        {{ pending ? "查询或重试原请求" : (replicationContext() ? "保存并返回复刻任务" : "保存") }}
      </t-button>
    </template>
  </ResourceEditorPage>

  <ResourceDetailPage v-else :title="view === 'detail' ? '发布批次详情' : '发布批次配置'" :back-label="replicationBackLabel" :busy="loading" @back="back">
    <p v-if="loading" role="status">正在读取批次</p>
    <template #alert>
      <FeedbackAlert v-if="pageError || draftError" theme="error" :message="pageError || draftError">
        <t-button variant="text" @click="refresh">重新读取</t-button>
      </FeedbackAlert>
    </template>
  </ResourceDetailPage>

  <ResourceOverlay v-if="savedGuide" visible title="批次已保存" :width="440" @update:visible="!$event && closeSavedGuide()">
    <p class="batch-saved-message">「{{ savedGuide.name }}」已就绪，可以立即发布。</p>
    <template #footer>
      <t-button theme="default" @click="closeSavedGuide()">返回列表</t-button>
      <t-button theme="primary" @click="closeSavedGuide(true)">立即发布</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.batch-saved-message { margin: 0; overflow-wrap: anywhere; }
.batch-review-issues { margin-top: 12px; }
.batch-review-row-label { max-width: 320px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
