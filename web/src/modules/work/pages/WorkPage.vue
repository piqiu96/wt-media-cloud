<script setup>
import {
  computed,
  h,
  onMounted,
  onBeforeUnmount,
  ref,
  watch,
  nextTick,
} from "vue";
import { useRoute, useRouter } from "vue-router";
import { createSessionClient } from "../../../shared/api/session.js";
import { canRunLocalAgent } from "../../../utils.js";
import { createWorkClient } from "../../../shared/api/work.js";
import { createComposeClient } from "../../../shared/api/compose.js";
import { createMediaAccountClient } from "../../../shared/api/mediaAccounts.js";
import { createFilesClient } from "../../../shared/api/files.js";
import { platformLabel } from "../../../shared/utils/platforms.js";
import {
  publicationCreatedRangeParams,
  formatPublicationTime as date,
} from "../../publication/dateTime.js";
import { usePublicationPlatforms } from "../../publication/usePublicationPlatforms.js";
import FileThumbnail from "../../../shared/ui/resource/FileThumbnail.vue";
import ResourcePageLayout from "../../../shared/ui/resource/ResourcePageLayout.vue";
import ResourceStatGrid from "../../../shared/ui/resource/ResourceStatGrid.vue";
import ResourceId from "../../../shared/ui/resource/ResourceId.vue";
import ResourceAuditStrip from "../../../shared/ui/resource/ResourceAuditStrip.vue";
import { opColumnWidth } from "../../../shared/ui/resource/opColumnWidth.js";
import ResourceCard from "../../../shared/ui/resource/ResourceCard.vue";
import ResourceFilterBar from "../../../shared/ui/resource/ResourceFilterBar.vue";
import ResourceForm from "../../../shared/ui/resource/ResourceForm.vue";
import ResourceAdvancedToggle from "../../../shared/ui/resource/ResourceAdvancedToggle.vue";
import ResourceDateRange from "../../../shared/ui/resource/ResourceDateRange.vue";
import ResourceEmptyState from "../../../shared/ui/resource/ResourceEmptyState.vue";
import ResourceNameLink from "../../../shared/ui/resource/ResourceNameLink.vue";
import ResourceSelectionToolbar from "../../../shared/ui/resource/ResourceSelectionToolbar.vue";
import ResourceOverlay from "../../../shared/ui/resource/ResourceOverlay.vue";
import ResourceStatusBadge from "../../../shared/ui/resource/ResourceStatusBadge.vue";
import WorkCommentPreviewDialog from "../components/WorkCommentPreviewDialog.vue";
import WorkInteractionDialog from "../components/WorkInteractionDialog.vue";
import ReplicationEditor from "../components/ReplicationEditor.vue";
import { replicationStartedToast } from "../replication.js";
import {
  interactionCommentsPath, interactionPlatforms, workInteractionReason,
} from "../../interaction/InteractionTask.js";
import WorkMetricTrend from "../components/WorkMetricTrend.vue";
import ResourceRowActions from "../../../shared/ui/resource/ResourceRowActions.vue";
import ResourceDetailPage from "../../../shared/ui/resource/ResourceDetailPage.vue";
import ResourceSection from "../../../shared/ui/resource/ResourceSection.vue";
import ResourceDescriptions from "../../../shared/ui/resource/ResourceDescriptions.vue";
import { feedback } from "../../../shared/ui/feedback/index.js";
import FeedbackAlert from "../../../shared/ui/feedback/FeedbackAlert.vue";
import MediaPreview from "../../../shared/ui/media/MediaPreview.vue";
import AccountSummaryDialog from "../../accounts/components/AccountSummaryDialog.vue";
import { publicWorkURL } from "../publicWorkURL.js";
const client = createWorkClient(),
  compose = createComposeClient(),
  accounts = createMediaAccountClient(),
  files = createFilesClient(),
  route = useRoute(),
  router = useRouter();
const blank = () => ({
  search: "",
  platform: "",
  category_id: "",
  media_account_id: "",
  published_range: [],
  work_status: "",
  tag: "",
  has_pinned_comment: "",
  sort_by: "published_at",
});
const publicationPlatforms = usePublicationPlatforms();
const advancedFilterKeys = ["media_account_id", "work_status", "tag", "category_id"];
const filters = ref(blank()),
  applied = ref({}),
  advanced = ref(false),
  rows = ref([]),
  page = ref(1),
  pageSize = ref(10),
  total = ref(0),
  loading = ref(false),
  listFailure = ref(""),
  error = ref(""),
  detail = ref(null),
  detailLoading = ref(false),
  categories = ref([]),
  catalogError = ref("");
const pageRoot = ref(null),
  detailError = ref(""),
  requestedDetailId = ref("");
let listScroll = 0;
watch(detail, async (next, previous) => {
  if (next && previous && String(next.id) === String(previous.id)) return;
  const container = pageRoot.value?.closest(".content-area");
  if (!previous) listScroll = container?.scrollTop || 0;
  await nextTick();
  if (container && !disposed) container.scrollTop = next ? 0 : listScroll;
});
const advancedCount = computed(() =>
  advancedFilterKeys.filter(key => applied.value[key]).length +
  Number(Boolean(applied.value.published_range?.[0] && applied.value.published_range?.[1])),
);
const hasAppliedFilters = computed(() =>
  Boolean(applied.value.search || applied.value.platform || advancedCount.value),
);
const accountOptions = ref([]),
  accountLoading = ref(false),
  accountError = ref(""),
  accountSummaryId = ref(""),
  accountSummaryVisible = ref(false);
const preview = ref(false),
  previewImages = ref([]);
let listSequence = 0,
  detailSequence = 0,
  accountSequence = 0,
  disposed = false;
onBeforeUnmount(() => {
  disposed = true;
  listSequence++;
  detailSequence++;
  accountSequence++;
  clearInterval(metricsTimer);
});
const categoryOptions = computed(() =>
  categories.value.map((c) => ({ label: c.name, value: String(c.id) })),
);
const categoryName = (id) =>
  categories.value.find((c) => String(c.id) === String(id))?.name || "—";
const metricColumns = [
  { colKey: "view", title: "播放量", width: 90 },
  { colKey: "like", title: "点赞", width: 80 },
  { colKey: "favorite", title: "收藏", width: 80 },
  { colKey: "coin", title: "投币", width: 80 },
  { colKey: "reply", title: "评论", width: 80 },
  { colKey: "danmaku", title: "弹幕", width: 80 },
  { colKey: "delta_view_24h", title: "24 小时播放增量", width: 140 },
];
const detailMetricColumns = [
  ...metricColumns.slice(0, -1),
  { colKey: "delta_view_1h", title: "1 小时播放增量" },
  { colKey: "delta_view_6h", title: "6 小时播放增量" },
  metricColumns.at(-1),
];
const listMetricColumns = metricColumns.filter(({ colKey }) => ["view", "like", "delta_view_24h"].includes(colKey));
const workStatuses = {
  normal: { label: "正常", tone: "success" },
  suspected_abnormal: { label: "疑似异常", tone: "warning" },
  unavailable: { label: "已下架", tone: "danger" },
};
const workTags = { viral: "爆款", high_potential: "高潜", watch: "重点关注" };
const statusOptions = Object.entries(workStatuses).map(([value, { label }]) => ({ value, label }));
const tagOptions = Object.entries(workTags).map(([value, label]) => ({ value, label }));
const sortOptions = [
  { value: "published_at", label: "发布时间" },
  { value: "view", label: "播放量" },
  { value: "like", label: "点赞" },
  { value: "delta_view_24h", label: "24 小时播放增量" },
];
const statusOf = (row) => workStatuses[row.work_status] || workStatuses.normal;
const tagKeys = (row) => [...new Set((row.tags || []).map(({ tag }) => tag))];
const tagsOf = (row) => tagKeys(row).map((tag) => workTags[tag]).filter(Boolean);
const tagsVisible = ref(false);
const tagInput = ref([]);
const tagError = ref("");
const savingTags = ref(false);
let editingWorkId;
function editTags() {
  editingWorkId = String(detail.value.id);
  tagInput.value = tagKeys(detail.value);
  tagError.value = "";
  tagsVisible.value = true;
}
async function saveTags() {
  if (savingTags.value || !editingWorkId) return;
  const id = editingWorkId;
  savingTags.value = true;
  tagError.value = "";
  try {
    const saved = await client.setTags(id, tagInput.value);
    if (disposed) return;
    if (String(detail.value?.id) === id) detail.value = saved;
    rows.value = rows.value.map((row) => String(row.id) === id ? saved : row);
    tagsVisible.value = false;
    feedback.toast.success("已保存作品标签");
  } catch (e) {
    if (!disposed) tagError.value = e.message;
  } finally {
    savingTags.value = false;
  }
}
const interactionActor = ref(null);
const commentPreviewWork = ref(null), interactionWork = ref(null);
const replicatingWork = ref(null), replicationSavedGuide = ref(null);
const pinnedOptions = [{ value: "true", label: "已置顶" }, { value: "false", label: "未置顶" }];
const canOfferInteraction = row => canRunLocalAgent(interactionActor.value) && interactionPlatforms.includes(row.platform);
const interactionReason = row => workInteractionReason(row, interactionActor.value);
const isCommentCount = count => Number.isSafeInteger(count) && count >= 0;
const commentCount = count => isCommentCount(count) ? count.toLocaleString("zh-CN") : "—";
const hasCommentPreview = row => interactionPlatforms.includes(row.platform) && (
  row.has_pinned_comment === true ||
  [row.comment_count, row.unread_comment_count].some(count => isCommentCount(count) && count > 0)
);
async function loadInteractionActor() {
  try {
    const actor = await createSessionClient().me();
    if (!disposed) interactionActor.value = actor;
  } catch {
    // 会话不可用时不展示写入口，作品仍沿用原有读取与错误反馈。
  }
}
const canReplicateWork = row => Boolean(row?.id && row.work_status !== 'unavailable' &&
  canRunLocalAgent(interactionActor.value) && interactionPlatforms.includes(row.platform));
function replicateWork(row) {
  if (!canReplicateWork(row)) return;
  replicatingWork.value = row;
}
function onReplicationSaved(saved) {
  replicatingWork.value = null;
  if (saved?.status && saved.status !== 'pending') {
    feedback.toast.success({
      content: replicationStartedToast(h, () => {
        router.push({ path: '/work-replication', query: { replication_id: String(saved.id) } });
      }),
    });
    return;
  }
  replicationSavedGuide.value = saved;
}
function closeReplicationSavedGuide(open = false) {
  const saved = replicationSavedGuide.value;
  replicationSavedGuide.value = null;
  if (open && saved?.id) return router.push({ path: '/work-replication', query: { replication_id: String(saved.id) } });
}

function openInteraction(row) {
  if (canOfferInteraction(row) && !interactionReason(row)) interactionWork.value = row;
}
function openCommentManagement() {
  const work = commentPreviewWork.value;
  if (!work) return;
  commentPreviewWork.value = null;
  return router.push({ path: interactionCommentsPath, query: { work_id: work.id } });
}
function onInteractionSaved() {
  interactionWork.value = null;
  if (detail.value) back();
  return load();
}
const metricsSupported = (row) => ["bilibili", "baidu"].includes(row.platform);
const refreshing = ref([]);
const selectedRows = ref([]);
const refreshingSelection = ref(false);
const metricSnapshots = ref([]);
const trendError = ref("");
const trendLoading = ref(false);
let metricsTimer;
function metricValue(row, key) {
  const value = metricsSupported(row) ? row.metrics?.[key] : null;
  return Number.isSafeInteger(value) && value >= 0
    ? value.toLocaleString("zh-CN")
    : "—";
}
function formatRetryHint(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime()) || d.getTime() <= Date.now()) return "";
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  return `（预计 ${hh}:${mm} 后重试）`;
}
const SYNC_ERROR_LABELS = {
  profile_busy: "浏览器窗口占用中",
  profile_unavailable: "浏览器窗口暂不可用",
  page_not_ready: "平台页面未就绪",
  auth_expired: "账号登录已失效，请打开窗口重新登录",
  rate_limited: "平台请求受限，已暂停同步",
  identity_mismatch: "账号身份不匹配",
  unavailable: "平台接口暂时不可用",
};
function metricStatus(row) {
  if (!metricsSupported(row)) return "暂不支持";
  const sync = row.metrics_sync;
  if (sync?.status === "paused") {
    return sync.last_error_message || "账号触发风控或登录校验，已暂停同步，请人工打开窗口恢复";
  }
  if (sync?.status === "running" || sync?.status === "queued") {
    return "同步中…";
  }
  if (sync?.last_error_code && sync?.status === "idle") {
    const base = sync.last_error_message || SYNC_ERROR_LABELS[sync.last_error_code] || "账号同步异常，请稍后重试";
    return `${base}${formatRetryHint(sync.next_due_at)}`;
  }
  const m = row.metrics;
  if (!m || m.status === "queued") return "同步中…";
  if (m.status === "refreshing")
    return Date.now() - new Date(m.last_attempt_at).getTime() > 120000
      ? "等待重试（负责人需登录桌面端）"
      : "同步中…";
  if (m.status === "failed")
    return (
      {
        rate_limited: "平台请求受限，已暂停同步",
        auth_expired: "账号登录已失效，请打开窗口重新登录",
        identity_mismatch: "作品或账号不匹配，更新失败",
        unavailable: "平台暂时无法提供指标",
        work_deleted: "平台作品已下架或不可访问",
        work_provenance_unavailable: "缺少原投稿记录，无法自动采集",
        profile_unavailable: "发布账号的浏览器窗口暂不可用",
        invalid_response: "平台数据不完整，更新失败",
      }[m.last_error] || "更新失败，稍后自动重试"
    );
  return m.auto_collect_stopped ? "已停止自动采集" : "";
}
function metricStatusIsError(row) {
  const sync = row.metrics_sync;
  if (sync?.status === "paused" || (sync?.status === "idle" && Boolean(sync?.last_error_code))) {
    return true;
  }
  return row.metrics?.status === "failed";
}
const selectedAccountCount = computed(() => {
  const idSet = new Set(selectedRows.value.map(String));
  const accs = new Set(
    rows.value
      .filter((r) => idSet.has(String(r.id)) && r.media_account_id)
      .map((r) => String(r.media_account_id)),
  );
  return accs.size || (selectedRows.value.length ? 1 : 0);
});
async function refreshMetrics(row) {
  const id = String(row.id);
  if (refreshing.value.includes(id)) return;
  refreshing.value = [...refreshing.value, id];
  error.value = "";
  try {
    const metrics = await client.refreshMetrics(id);
    if (disposed) return;
    feedback.toast.info("作品指标已更新");
    rows.value = rows.value.map((r) =>
      String(r.id) === id ? { ...r, metrics } : r,
    );
    if (String(detail.value?.id) === id) {
      detail.value = { ...detail.value, metrics };
      await loadTrend(id);
    }
  } catch (e) {
    if (!disposed) error.value = e.message;
  } finally {
    refreshing.value = refreshing.value.filter((key) => key !== id);
  }
}
async function refreshSelection() {
  if (refreshingSelection.value || !selectedRows.value.length) return;
  const ids = selectedRows.value.map(String);
  refreshingSelection.value = true;
  error.value = "";
  try {
    const {
      queued_work_ids: queued = [],
      skipped_work_ids: skipped = [],
      queued_account_ids: queuedAccs = [],
      cooldown_account_ids: cooldownAccs = [],
      paused_account_ids: pausedAccs = [],
    } = await client.refreshSelectedMetrics(ids);
    if (disposed) return;
    selectedRows.value = selectedRows.value.filter((id) => !ids.includes(String(id)));
    let message;
    if (queuedAccs.length > 0) {
      const parts = [`已触发 ${queuedAccs.length} 个账号同步`];
      if (cooldownAccs.length) parts.push(`${cooldownAccs.length} 个账号冷却中`);
      if (pausedAccs.length) parts.push(`${pausedAccs.length} 个账号风控暂停`);
      message = parts.join("，");
    } else if (pausedAccs.length > 0 && cooldownAccs.length === 0) {
      message = "所选账号均处于风控/登录暂停状态，请先打开窗口恢复";
    } else if (cooldownAccs.length > 0) {
      message = "所选账号刚刚刷新过，请 5 分钟后再试";
    } else {
      message = queued.length === 0
        ? `未提交刷新，已跳过 ${skipped.length} 条`
        : skipped.length ? `已提交 ${queued.length} 条，跳过 ${skipped.length} 条` : "任务已提交";
    }
    feedback.toast.info(message);
    await load();
  } catch (e) {
    if (!disposed) error.value = e.message;
  } finally {
    refreshingSelection.value = false;
  }
}
async function loadTrend(id, sequence = detailSequence) {
  if (trendLoading.value) return;
  trendLoading.value = true;
  trendError.value = "";
  try {
    const data = await client.metricSnapshots(id);
    if (!disposed && sequence === detailSequence) metricSnapshots.value = data.items;
  } catch (e) {
    if (!disposed && sequence === detailSequence) trendError.value = e.message;
  } finally {
    if (!disposed && sequence === detailSequence) trendLoading.value = false;
  }
}
async function pollMetrics() {
  if (
    disposed ||
    loading.value ||
    detailLoading.value ||
    refreshingSelection.value ||
    selectedRows.value.length > 0 ||
    commentPreviewWork.value ||
    interactionWork.value ||
    replicatingWork.value ||
    replicationSavedGuide.value ||
    tagsVisible.value ||
    accountSummaryVisible.value ||
    preview.value ||
    (typeof document !== "undefined" && document.hidden)
  )
    return;
  if (detail.value) {
    if (!metricsSupported(detail.value)) return;
    const previous = detail.value;
    const id = String(previous.id), sequence = detailSequence;
    try {
      const item = await client.get(id);
      if (
        !disposed &&
        sequence === detailSequence &&
        detail.value === previous
      ) {
        const changed = item.metrics?.collected_at !== detail.value.metrics?.collected_at;
        detail.value = item;
        if (changed) await loadTrend(id, sequence);
      }
    } catch {
      /* Keep the last successful page; explicit refresh still reports errors. */
    }
  } else if (rows.value.some(metricsSupported)) {
    const sequence = ++listSequence;
    try {
      const data = await client.list(params());
      if (!disposed && sequence === listSequence && !detail.value) {
        rows.value = data.items;
        total.value = data.total;
      }
    } catch {
      /* Preserve visible counters during a transient Cloud outage. */
    }
  }
}
const columns = computed(() => [
  { colKey: "row-select", type: "multiple", width: 44,
    checkProps: ({ row }) => ({ disabled: !metricsSupported(row) || refreshingSelection.value }) },
  { colKey: "id", title: "作品 ID", width: 156 },
  { colKey: "title", title: "作品", width: 320 },
  { colKey: "platform", title: "平台", width: 100 },
  { colKey: "work_status", title: "作品状态", width: 140 },
  { colKey: "tags", title: "表现标签", width: 160 },
  { colKey: "metrics", title: "作品指标", width: 288 },
  { colKey: "comments", title: "评论", width: 186 },
  { colKey: "account", title: "发布账号", width: 180 },
  { colKey: "category", title: "内容类目", width: 130 },
  { colKey: "published_at", title: "平台发布时间", width: 180 },
  {
    colKey: "op",
    title: "操作",
    width: opColumnWidth(["详情", "一键复刻", "发起互动"], { variant: "text", primary: true }) + 24,
    fixed: "right",
  },
]);
function params() {
  const range = publicationCreatedRangeParams(applied.value.published_range);
  return {
    ...applied.value,
    published_range: undefined,
    published_from: range.created_from,
    published_before: range.created_before,
    page: page.value,
    page_size: pageSize.value,
  };
}
async function load() {
  const n = ++listSequence;
  loading.value = true;
  error.value = "";
  listFailure.value = "";
  try {
    const data = await client.list(params());
    if (!disposed && n === listSequence) {
      rows.value = data.items;
      total.value = data.total;
    }
  } catch (e) {
    if (!disposed && n === listSequence) listFailure.value = e.status === 403 ? "forbidden" : "error";
  } finally {
    if (!disposed && n === listSequence) loading.value = false;
  }
}
function query() {
  selectedRows.value = [];
  applied.value = {
    ...filters.value,
    published_range: [...filters.value.published_range],
  };
  page.value = 1;
  return load();
}
function reset() {
  filters.value = blank();
  return query();
}
async function loadCatalog() {
  catalogError.value = "";
  try {
    const data = await compose.listCategories({ scope: "all" });
    if (!disposed) categories.value = data;
  } catch (e) {
    if (!disposed) catalogError.value = e.message;
  }
}
async function searchAccount(search = "") {
  const n = ++accountSequence;
  accountLoading.value = true;
  accountError.value = "";
  try {
    const data = await accounts.listPage({ search, page: 1, page_size: 20 });
    if (!disposed && n === accountSequence)
      accountOptions.value = data.items.map((a) => ({
        label: `${a.platform_name || a.platform_account_id} · ${platformLabel(a.platform)}`,
        value: String(a.id),
      }));
  } catch (e) {
    if (!disposed && n === accountSequence) accountError.value = e.message;
  } finally {
    if (!disposed && n === accountSequence) accountLoading.value = false;
  }
}
async function openDetail(row) {
  const n = ++detailSequence;
  trendLoading.value = false;
  trendError.value = "";
  metricSnapshots.value = [];
  detailLoading.value = true;
  requestedDetailId.value = String(row.id);
  detailError.value = "";
  try {
    const item = await client.get(String(row.id));
    if (!disposed && n === detailSequence) {
      detail.value = item;
      if (metricsSupported(item)) await loadTrend(String(row.id), n);
    }
  } catch (e) {
    if (!disposed && n === detailSequence) detailError.value = e.message;
  } finally {
    if (!disposed && n === detailSequence) detailLoading.value = false;
  }
}
function retryDetail() {
  if (requestedDetailId.value)
    return openDetail({ id: requestedDetailId.value });
}
function back() {
  if (detail.value) {
    const item = detail.value;
    rows.value = rows.value.map((row) =>
      String(row.id) === String(item.id) ? item : row,
    );
  }
  detailSequence++;
  requestedDetailId.value = "";
  detailError.value = "";
  detail.value = null;
  detailLoading.value = false;
  error.value = "";
  if (route.query.work_id) {
    const { work_id, ...query } = route.query;
    router.replace({ path: "/work", query });
  }
}
function viewAccount(id) {
  accountSummaryId.value = String(id);
  accountSummaryVisible.value = true;
}
function sourceTask(work) {
  router.push({
    path: "/publish",
    query: { publication_id: work.publication_id },
  });
}
function coverURL(row) {
  try {
    return files.resourceURL({ resource_path: row.cover_resource_path });
  } catch {
    return "";
  }
}
function previewCover(row) {
  const src = coverURL(row);
  if (!src) return;
  previewImages.value = [{ src, label: row.title }];
  preview.value = true;
}
function publicURL(row) {
  return publicWorkURL(row.work_url);
}
watch(
  () => route.query.work_id,
  (id) => {
    if (/^[1-9][0-9]*$/.test(String(id || ""))) openDetail({ id });
    else {
      detailSequence++;
      requestedDetailId.value = "";
      detailError.value = "";
      detail.value = null;
      detailLoading.value = false;
    }
  },
);
onMounted(() => {
  metricsTimer = setInterval(pollMetrics, 15000);
  load();
  loadCatalog();
  searchAccount();
  loadInteractionActor();
  const id = String(route.query.work_id || "");
  if (/^[1-9][0-9]*$/.test(id)) openDetail({ id });
});
</script>
<template>
  <div
    ref="pageRoot"
    class="wt-resource-page resource-visual-approved work-page"
  >
    <ResourcePageLayout v-if="!detail" title="作品列表" class="resource-visual-approved resource-list-page">
      <template #alert>
        <FeedbackAlert v-if="detailError || error || catalogError" theme="error"
          :message="[detailError, error, catalogError].filter(Boolean).join('；')">
          <t-button v-if="detailError" variant="text" @click="retryDetail">重试打开作品</t-button>
          <t-button v-if="detailError" variant="text" @click="back">返回作品列表</t-button>
          <t-button v-if="catalogError" variant="text" @click="loadCatalog">重试加载类目</t-button>
        </FeedbackAlert>
      </template>
      <ResourceCard class="resource-list-panel work-list-panel">
        <ResourceFilterBar>
          <div class="work-primary-filters">
            <label class="wt-filter-field">
              <span class="wt-filter-field__label">作品</span>
              <t-input v-model="filters.search" placeholder="搜索标题或作品 ID" clearable @enter="query" />
            </label>
            <label class="wt-filter-field">
              <span class="wt-filter-field__label">平台</span>
              <t-select v-model="filters.platform" :options="publicationPlatforms.options.value"
                :loading="publicationPlatforms.loading.value" clearable placeholder="全部" />
            </label>
            <label class="wt-filter-field">
              <span class="wt-filter-field__label">排序</span>
              <t-select v-model="filters.sort_by" :options="sortOptions" placeholder="全部" />
            </label>
            <div class="wt-filter-actions">
              <t-button theme="primary" @click="query">查询</t-button>
              <t-button theme="default" variant="base" @click="reset">重置</t-button>
            </div>
          </div>
          <ResourceAdvancedToggle v-model="advanced" :count="advancedCount" controls="work-advanced-filters" />
          <div v-if="advanced" id="work-advanced-filters" class="wt-advanced-filters">
            <label class="wt-filter-field">
              <span class="wt-filter-field__label">发布账号</span>
              <t-select v-model="filters.media_account_id" :options="accountOptions" :loading="accountLoading"
                filterable remote clearable placeholder="全部" @search="searchAccount" />
              <span v-if="accountError" class="work-field-error">
                {{ accountError }}<t-button variant="text" size="small" @click="searchAccount()">重试</t-button>
              </span>
            </label>
            <label class="wt-filter-field">
              <span class="wt-filter-field__label">作品状态</span>
              <t-select v-model="filters.work_status" :options="statusOptions" clearable placeholder="全部" />
            </label>
            <label class="wt-filter-field">
              <span class="wt-filter-field__label">表现标签</span>
              <t-select v-model="filters.tag" :options="tagOptions" clearable placeholder="全部" />
            </label>
            <label class="wt-filter-field"
              ><span class="wt-filter-field__label">内容类目</span
              ><t-select
                v-model="filters.category_id"
                :options="categoryOptions"
                clearable
                placeholder="全部"
            /></label>
            <label class="wt-filter-field"
              ><span class="wt-filter-field__label"
                >平台发布时间（北京时间）</span
              ><ResourceDateRange v-model:value="filters.published_range"
            /></label>
          </div>
        </ResourceFilterBar>
        <ResourceSelectionToolbar :count="selectedRows.length" unit="条" @clear="selectedRows = []">
          <t-popconfirm
            :content="`所选 ${selectedRows.length} 条作品归属 ${selectedAccountCount} 个账号，确认后同账号下近期作品指标将一并更新。`"
            confirm-btn="确认同步"
            cancel-btn="取消"
            @confirm="refreshSelection"
          >
            <t-button size="small" :disabled="refreshingSelection">批量刷新指标</t-button>
          </t-popconfirm>
        </ResourceSelectionToolbar>
        <t-table
          v-model:selected-row-keys="selectedRows"
          class="resource-data-table"
          row-key="id"
          table-layout="fixed"
          disable-data-page
          :data="listFailure ? [] : rows"
          :columns="columns"
          :loading="loading || detailLoading"
          :pagination="!listFailure && {
            current: page,
            pageSize,
            total,
            showJumper: false,
            pageSizeOptions: [10, 20, 50],
          }"
          @page-change="
            (p) => {
              selectedRows = [];
              page = p.current;
              pageSize = p.pageSize;
              load();
            }
          "
        >
          <template #id="{ row }"><ResourceId class="work-id" :value="row.id" label="作品 ID" /></template>
          <template #title="{ row }"
            ><div class="work-title">
              <button
                v-if="coverURL(row)"
                class="work-cover"
                type="button"
                :aria-label="`预览作品封面 ${row.title}`"
                @click="previewCover(row)"
              >
                <FileThumbnail :preferred-src="row.platform_cover_url" :thumbnail-url="row.cover_thumbnail_url" :src="row.cover_resource_path" /></button
              >
              <ResourceNameLink
                v-if="publicURL(row)"
                as="a"
                :href="publicURL(row)"
                target="_blank"
                rel="noopener noreferrer"
              >{{ row.title }}</ResourceNameLink>
              <span v-else>{{ row.title }}</span>
            </div></template
          >
          <template #platform="{ row }">{{
            platformLabel(row.platform)
          }}</template>
          <template #work_status="{ row }"><ResourceStatusBadge v-bind="statusOf(row)" /></template>
          <template #tags="{ row }">
            <div v-if="tagsOf(row).length" class="work-tags">
              <t-tag v-for="tag in tagsOf(row).slice(0, 2)" :key="tag" theme="default" variant="light-outline" size="small">{{ tag }}</t-tag>
              <t-tooltip v-if="tagsOf(row).length > 2" :content="tagsOf(row).slice(2).join('、')">
                <t-tag theme="default" variant="light-outline" size="small">+{{ tagsOf(row).length - 2 }}</t-tag>
              </t-tooltip>
            </div>
            <span v-else>—</span>
          </template>
          <template #account="{ row }">
            <ResourceNameLink behavior="preview" @click="viewAccount(row.media_account_id)">
              {{ row.account_name || `账号 ${row.media_account_id}` }}
            </ResourceNameLink>
          </template>
          <template #category="{ row }">{{
            categoryName(row.category_id)
          }}</template>
          <template #metrics="{ row }">
            <template v-if="metricsSupported(row)">
              <div class="work-metrics-grid">
                <span v-for="col in listMetricColumns" :key="col.colKey"
                  :class="{ 'work-metrics-delta': col.colKey === 'delta_view_24h' }"
                  ><span class="work-metrics-label">{{ col.title }}</span>
                  {{ metricValue(row, col.colKey) }}</span
                >
              </div>
              <div class="work-metrics-status">
                {{
                  row.metrics?.collected_at
                    ? `更新于 ${date(row.metrics.collected_at)}`
                    : "尚未获取"
                }}
              </div>
              <div
                v-if="metricStatus(row)"
                class="work-metrics-status"
                :class="{
                  'work-field-error': metricStatusIsError(row),
                }"
              >
                {{ metricStatus(row) }}
              </div>
            </template>
            <span v-else>—</span>
          </template>
          <template #comments="{ row }">
            <div class="work-comments-summary">
              <ResourceNameLink v-if="hasCommentPreview(row)" @click="commentPreviewWork = row"
                :aria-label="`评论速览 ${row.title}`">{{ commentCount(row.comment_count) }} 条评论 · {{ commentCount(row.unread_comment_count) }} 条未回复</ResourceNameLink>
              <span v-else class="work-missing">—</span>
              <ResourceStatusBadge v-if="row.has_pinned_comment" label="已置顶" tone="info" />
            </div>
          </template>
          <template #published_at="{ row }">{{
            date(row.published_at)
          }}</template>
          <template #op="{ row }">
            <ResourceRowActions class="work-row-actions">
              <t-button variant="text" size="small" class="is-primary" @click="openDetail(row)">详情</t-button>
              <t-button v-if="canReplicateWork(row)" variant="text" size="small" @click="replicateWork(row)">一键复刻</t-button>
              <span v-if="canOfferInteraction(row)" :title="interactionReason(row) || undefined">
                <t-button variant="text" size="small" :disabled="Boolean(interactionReason(row))"
                  :aria-description="interactionReason(row) || undefined" @click="openInteraction(row)">发起互动</t-button>
              </span>
            </ResourceRowActions>
          </template>
          <template #empty>
            <ResourceEmptyState v-if="!loading"
              :variant="listFailure || (hasAppliedFilters ? 'filtered-empty' : 'empty')"
              :title="!listFailure && !hasAppliedFilters ? '暂无已公开作品' : ''"
              @action="listFailure ? load() : reset()" />
          </template>
        </t-table>
      </ResourceCard>
    </ResourcePageLayout>
    <ResourceDetailPage
      v-else
      title="作品详情"
      back-label="返回作品列表"
      :busy="detailLoading"
      @back="back"
    >
      <template #footer>
        <t-button theme="default" variant="outline" @click="editTags">编辑标签</t-button>
        <t-button v-if="canReplicateWork(detail)" theme="primary" @click="replicateWork(detail)">一键复刻</t-button>
        <span v-if="canOfferInteraction(detail)" :title="interactionReason(detail) || undefined">
          <t-button theme="default" variant="outline" :disabled="Boolean(interactionReason(detail))"
            :aria-description="interactionReason(detail) || undefined" @click="openInteraction(detail)">发起互动</t-button>
        </span>
      </template>
      <template #alert>
        <FeedbackAlert v-if="detailError || error || (metricsSupported(detail) && trendError)" theme="error"
          :message="[detailError, error, metricsSupported(detail) && trendError].filter(Boolean).join('；')">
          <t-button v-if="detailError" variant="text" @click="retryDetail">重试打开作品</t-button>
          <t-button v-if="detailError" variant="text" @click="back">返回作品列表</t-button>
          <t-button v-if="metricsSupported(detail) && trendError" variant="text" @click="loadTrend(String(detail.id))">重试</t-button>
        </FeedbackAlert>
      </template>
      <ResourceCard class="detail-card work-identity"
        ><ResourceSection title="作品信息"
          ><ResourceDescriptions :columns="2">
            <t-descriptions-item label="标题" full>{{ detail.title }}</t-descriptions-item>
            <t-descriptions-item label="作品 ID">{{
              detail.id
            }}</t-descriptions-item>
            <t-descriptions-item label="平台">{{
              platformLabel(detail.platform)
            }}</t-descriptions-item>
            <t-descriptions-item label="作品状态"><ResourceStatusBadge v-bind="statusOf(detail)" /></t-descriptions-item>
            <t-descriptions-item label="表现标签">{{ tagsOf(detail).join('、') || '—' }}</t-descriptions-item>
            <t-descriptions-item label="内容类目">{{
              categoryName(detail.category_id)
            }}</t-descriptions-item>
            <t-descriptions-item label="发布账号">
              <ResourceNameLink behavior="preview" @click="viewAccount(detail.media_account_id)">
                {{ detail.account_name || `账号 ${detail.media_account_id}` }}
              </ResourceNameLink>
            </t-descriptions-item>
            <t-descriptions-item label="平台作品 ID">{{
              detail.platform_work_id
            }}</t-descriptions-item>
            <t-descriptions-item label="真实 UID">{{
              detail.platform_account_uid
            }}</t-descriptions-item>
            <t-descriptions-item label="平台实际发布时间">{{ date(detail.published_at) }}</t-descriptions-item>
            <t-descriptions-item label="首次核实公开时间">{{ date(detail.first_observed_at) }}</t-descriptions-item>
            <t-descriptions-item label="封面" full
              ><button
                v-if="coverURL(detail)"
                class="work-detail-cover"
                type="button"
                aria-label="预览作品封面"
                @click="previewCover(detail)"
              >
                <img :src="coverURL(detail)" alt="作品封面" /></button>
              <span v-else class="work-missing">—</span>
            </t-descriptions-item>
            <t-descriptions-item label="公开链接" full
              ><ResourceNameLink
                v-if="publicURL(detail)"
                :href="publicURL(detail)"
                target="_blank"
                rel="noopener noreferrer"
                >{{ detail.work_url }}</ResourceNameLink>
              <span v-else class="work-missing">—</span>
            </t-descriptions-item>
          </ResourceDescriptions>
          <ResourceAuditStrip :items="[
            { label: '创建时间', value: date(detail.created_at) },
            { label: '最近更新', value: date(detail.updated_at) },
          ]" />
        </ResourceSection
        ></ResourceCard
      >
      <ResourceCard v-if="interactionPlatforms.includes(detail.platform)" class="detail-card">
        <ResourceSection title="作品评论">
          <ResourceDescriptions>
            <t-descriptions-item label="评论 / 未回复">
              <ResourceNameLink v-if="hasCommentPreview(detail)" @click="commentPreviewWork = detail" aria-label="评论速览">
                {{ commentCount(detail.comment_count) }} / {{ commentCount(detail.unread_comment_count) }}
              </ResourceNameLink>
              <span v-else class="work-missing">—</span>
            </t-descriptions-item>
            <t-descriptions-item label="评论置顶">
              <ResourceStatusBadge :label="detail.has_pinned_comment ? '已置顶' : '未置顶'" :tone="detail.has_pinned_comment ? 'info' : 'neutral'" />
            </t-descriptions-item>
            <t-descriptions-item v-if="detail.has_pinned_comment && detail.pinned_comment_summary" label="置顶摘要" full>
              {{ detail.pinned_comment_summary }}
            </t-descriptions-item>
          </ResourceDescriptions>
        </ResourceSection>
      </ResourceCard>
      <ResourceCard v-if="metricsSupported(detail)" class="detail-card">
        <ResourceSection title="作品指标">
          <template #actions>
            <t-button class="work-refresh-metrics" theme="default" variant="outline" :loading="refreshing.includes(String(detail.id))"
              @click="refreshMetrics(detail)">刷新指标</t-button>
          </template>
          <ResourceStatGrid
            :items="
              detailMetricColumns.map((col) => ({
                key: col.colKey,
                label: col.title,
                value: metricValue(detail, col.colKey),
              }))
            "
          />
          <ResourceDescriptions>
            <t-descriptions-item label="最后更新">{{
              detail.metrics?.collected_at
                ? date(detail.metrics.collected_at)
                : "尚未获取"
            }}</t-descriptions-item>
            <t-descriptions-item label="更新状态">{{
              metricStatus(detail) || "已更新"
            }}</t-descriptions-item>
          </ResourceDescriptions>
        </ResourceSection>
      </ResourceCard>
      <ResourceCard v-if="metricsSupported(detail)" class="detail-card">
        <ResourceSection title="播放增量趋势">
          <t-loading v-if="!trendError && trendLoading" text="正在加载趋势" />
          <WorkMetricTrend v-else-if="!trendError" :snapshots="metricSnapshots" />
        </ResourceSection>
      </ResourceCard>
      <ResourceCard class="detail-card"
        ><ResourceSection title="来源信息"
          ><ResourceDescriptions>
            <t-descriptions-item label="发布任务">
              <ResourceNameLink @click="sourceTask(detail)">任务 {{ detail.publication_id }}</ResourceNameLink>
            </t-descriptions-item>
            <t-descriptions-item label="成片 ID">{{
              detail.composite_output_id
            }}</t-descriptions-item>
          </ResourceDescriptions></ResourceSection
        ></ResourceCard
      >
    </ResourceDetailPage>
    <ResourceOverlay v-model:visible="tagsVisible" title="编辑标签" :busy="savingTags" form-actions>
      <template #alert><FeedbackAlert v-if="tagError" theme="error" :message="tagError" /></template>
      <ResourceForm @submit="saveTags">
        <t-form-item label="表现标签">
          <t-select v-model="tagInput" :options="tagOptions" :disabled="savingTags" multiple aria-label="表现标签" placeholder="选择标签" />
        </t-form-item>
      </ResourceForm>
      <template #footer>
        <t-button theme="default" variant="outline" :disabled="savingTags" @click="tagsVisible = false">取消</t-button>
        <t-button theme="primary" :loading="savingTags" @click="saveTags">保存</t-button>
      </template>
    </ResourceOverlay>
    <MediaPreview
      v-model:visible="preview"
      :images="previewImages"
      title="作品封面"
    />
    <WorkCommentPreviewDialog :work="commentPreviewWork" @close="commentPreviewWork = null" @manage="openCommentManagement" />
    <WorkInteractionDialog :visible="Boolean(interactionWork)" :work="interactionWork" :actor="interactionActor"
      @update:visible="visible => { if (!visible) interactionWork = null }" @saved="onInteractionSaved" />
    <ReplicationEditor v-if="replicatingWork && interactionActor" :source-id="String(replicatingWork.id)"
      :actor="interactionActor" :categories="categories"
      @close="replicatingWork = null" @saved="onReplicationSaved" />
    <ResourceOverlay v-if="replicationSavedGuide" visible title="复刻任务已保存" :width="440" form-actions @close="closeReplicationSavedGuide(false)">
      <p class="work-replication-saved-msg">「{{ replicationSavedGuide.name }}」已保存，可前往复刻任务查看或执行。</p>
      <template #footer>
        <t-button theme="default" variant="base" @click="closeReplicationSavedGuide(false)">留在当前页</t-button>
        <t-button theme="primary" @click="closeReplicationSavedGuide(true)">去复刻任务查看</t-button>
      </template>
    </ResourceOverlay>
    <AccountSummaryDialog
      v-model:visible="accountSummaryVisible"
      :account-id="accountSummaryId"
    />
  </div>
</template>
<style scoped>
.work-tags { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; }
.work-comments-summary { display: grid; gap: 4px; justify-items: start; }
.work-page {
  min-width: 0;
}
.work-list-panel { container-type: inline-size; }
.work-primary-filters {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr)) auto;
  align-items: end;
  gap: 16px 24px;
  width: 100%;
}
@container (max-width: 600px) {
  .work-primary-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 320px) {
  .work-primary-filters { grid-template-columns: minmax(0, 1fr); }
}
.work-row-actions { flex-wrap: nowrap; white-space: nowrap; }
:deep(.work-id) { min-width: 0; max-width: 100%; }
:deep(.work-id .resource-id-value) {
  display: block;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.work-title {
  display: flex;
  align-items: center;
  gap: 12px;
}
.work-cover,
.work-detail-cover {
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
  flex-shrink: 0;
}
.work-cover img {
  display: block;
  width: 56px;
  height: 56px;
  object-fit: cover;
  border-radius: var(--wt-radius, 6px);
}
.work-detail-cover img {
  display: block;
  max-width: 240px;
  max-height: 280px;
  object-fit: contain;
  border-radius: var(--wt-radius, 6px);
}
.work-metrics-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px 12px;
  font-variant-numeric: tabular-nums;
}
.work-metrics-delta { grid-column: 1 / -1; white-space: nowrap; }
.work-metrics-label {
  color: var(--wt-color-text-secondary);
}
.work-metrics-status {
  font-size: var(--wt-font-size-assist);
  color: var(--wt-color-text-secondary);
}
.work-missing { color: var(--wt-color-text-assist); }
.work-identity :deep(.resource-descriptions[data-columns="2"] .t-descriptions__body) {
  --resource-description-label-width: 128px;
}
.work-refresh-metrics {
  min-height: 36px;
  border-color: transparent;
  background: var(--wt-color-bg-secondary-action);
  color: var(--wt-color-text-secondary-action);
}
.work-refresh-metrics:hover:not(:disabled, .t-is-loading) {
  border-color: transparent;
  background: var(--wt-color-bg-secondary-action-hover);
  color: var(--wt-color-text-secondary-action);
}
.work-field-error {
  font-size: var(--wt-font-size-assist);
  color: var(--wt-color-danger-text);
}
.work-replication-saved-msg { margin: 0; overflow-wrap: anywhere; }
</style>
<style>
.replication-toast-inline { display: inline-flex; align-items: center; gap: 8px; }
.replication-toast-link { border: 0; padding: 0; background: transparent; cursor: pointer; color: var(--wt-color-brand, #0052d9); font: inherit; font-weight: 500; }
.replication-toast-link:hover { text-decoration: underline; }
</style>
