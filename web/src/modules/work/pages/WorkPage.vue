<script setup>
import {
  computed,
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
import { useMediaQuery } from "../../../shared/composables/useMediaQuery.js";
import { platformLabel } from "../../../shared/utils/platforms.js";
import {
  publicationCreatedRangeParams,
  publicationScheduleInput,
  formatPublicationTime as date,
} from "../../publication/dateTime.js";
import { usePublicationPlatforms } from "../../publication/usePublicationPlatforms.js";
import FileThumbnail from "../../../shared/ui/resource/FileThumbnail.vue";
import ResourcePageHeader from "../../../shared/ui/resource/ResourcePageHeader.vue";
import ResourceStatGrid from "../../../shared/ui/resource/ResourceStatGrid.vue";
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
import InteractionTaskEditor from "../../interaction/InteractionTaskEditor.vue";
import {
  interactionCommentsPath, interactionTasksPath, interactionPlatforms, workInteractionReason,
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
const wideWorkList = useMediaQuery("(min-width: 1920px)");
const filters = ref(blank()),
  applied = ref({}),
  advanced = ref(false),
  rows = ref([]),
  page = ref(1),
  pageSize = ref(10),
  total = ref(0),
  loading = ref(false),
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
const summary = ref(null);
const today = () => publicationScheduleInput(Date.now()).slice(0, 10);
const todayActive = computed(
  () =>
    applied.value.published_range?.[0] === today() &&
    applied.value.published_range?.[1] === today(),
);
function showToday() {
  filters.value.published_range = [today(), today()];
  advanced.value = true;
  query();
}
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
const commentPreviewWork = ref(null), firstCommentWork = ref(null);
const pinnedOptions = [{ value: "true", label: "已置顶" }, { value: "false", label: "未置顶" }];
const canOfferFirstComment = row => canRunLocalAgent(interactionActor.value) && interactionPlatforms.includes(row.platform);
const firstCommentReason = row => workInteractionReason(row, interactionActor.value);
const commentCount = count => Number.isSafeInteger(count) && count >= 0 ? count.toLocaleString("zh-CN") : "—";
async function loadInteractionActor() {
  try {
    const actor = await createSessionClient().me();
    if (!disposed) interactionActor.value = actor;
  } catch {
    // 会话不可用时不展示写入口，作品仍沿用原有读取与错误反馈。
  }
}
const canReplicateWork = row => Boolean(row?.id && row.tags?.some(tag => tag.tag === 'viral') &&
  canRunLocalAgent(interactionActor.value) && interactionPlatforms.includes(row.platform));
function replicateWork(row) {
  if (!canReplicateWork(row)) return;
  return router.push({ path: '/work-replication', query: { source_work_id: String(row.id) } });
}

function openFirstComment(row) {
  if (canOfferFirstComment(row) && !firstCommentReason(row)) firstCommentWork.value = row;
}
function openCommentManagement() {
  const work = commentPreviewWork.value;
  if (!work) return;
  commentPreviewWork.value = null;
  return router.push({ path: interactionCommentsPath, query: { work_id: work.id } });
}
function openSavedInteraction(task) {
  firstCommentWork.value = null;
  return router.push({ path: interactionTasksPath, query: { interaction_task_id: task.id } });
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
function metricStatus(row) {
  if (!metricsSupported(row)) return "暂不支持";
  const m = row.metrics;
  if (!m || m.status === "queued") return "等待更新（负责人需登录桌面端）";
  if (m.status === "refreshing")
    return Date.now() - new Date(m.last_attempt_at).getTime() > 120000
      ? "等待重试（负责人需登录桌面端）"
      : "更新中";
  if (m.status === "failed")
    return (
      {
        rate_limited: "平台请求受限，稍后自动重试",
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
async function refreshMetrics(row) {
  const id = String(row.id);
  if (refreshing.value.includes(id)) return;
  refreshing.value = [...refreshing.value, id];
  error.value = "";
  try {
    const metrics = await client.refreshMetrics(id);
    if (disposed) return;
    feedback.toast.info("任务已提交");
    rows.value = rows.value.map((r) =>
      String(r.id) === id ? { ...r, metrics } : r,
    );
    if (String(detail.value?.id) === id)
      detail.value = { ...detail.value, metrics };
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
    const { queued_work_ids: queued, skipped_work_ids: skipped } = await client.refreshSelectedMetrics(ids);
    if (disposed) return;
    selectedRows.value = selectedRows.value.filter((id) => !ids.includes(String(id)));
    const message = queued.length === 0
      ? `未提交刷新，已跳过 ${skipped.length} 条`
      : skipped.length ? `已提交 ${queued.length} 条，跳过 ${skipped.length} 条` : "任务已提交";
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
    commentPreviewWork.value ||
    firstCommentWork.value ||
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
  { colKey: "id", title: "作品 ID", width: 150 },
  { colKey: "title", title: "作品", width: 320 },
  { colKey: "platform", title: "平台", width: 100 },
  { colKey: "work_status", title: "作品状态", width: 140 },
  { colKey: "tags", title: "表现标签", width: 160 },
  { colKey: "metrics", title: "作品指标", width: 250 },
  { colKey: "comments", title: "评论", width: 186 },
  { colKey: "account", title: "发布账号", width: 180 },
  { colKey: "category", title: "内容类目", width: 130 },
  { colKey: "published_at", title: "平台发布时间", width: 180 },
  {
    colKey: "op",
    title: "操作",
    width: opColumnWidth(["详情", "发起复刻", "发首评/置顶"], { variant: "text" }),
    fixed: wideWorkList.value ? "right" : undefined,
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
  try {
    const input = params();
    const [data, counts] = await Promise.all([
      client.list(input),
      client.summary(input),
    ]);
    if (!disposed && n === listSequence) {
      rows.value = data.items;
      total.value = data.total;
      summary.value = counts;
    }
  } catch (e) {
    if (!disposed && n === listSequence) error.value = e.message;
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
  query();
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
    :class="{ 'resource-list-page': !detail }"
  >
    <template v-if="!detail">
      <ResourcePageHeader title="作品列表" />
      <ResourceStatGrid
        :items="[
          {
            key: 'today',
            label: '今日已发布',
            value: summary?.today ?? '—',
            tone: 'success',
          },
        ]"
        interactive
        :active-key="todayActive ? 'today' : ''"
        @select="showToday"
      />
      <FeedbackAlert v-if="detailError" theme="error" :message="detailError"
        ><t-button variant="text" @click="retryDetail">重试打开作品</t-button
        ><t-button variant="text" @click="back"
          >返回作品列表</t-button
        ></FeedbackAlert
      >
      <FeedbackAlert v-if="error" theme="error" :message="error"
        ><t-button variant="text" @click="load">重试</t-button></FeedbackAlert
      >
      <FeedbackAlert v-if="catalogError" theme="error" :message="catalogError"
        ><t-button variant="text" @click="loadCatalog"
          >重试加载类目</t-button
        ></FeedbackAlert
      >
      <ResourceCard class="resource-list-panel">
        <ResourceFilterBar>
          <label class="wt-filter-field wt-filter-field--wide"
            ><span class="wt-filter-field__label">作品</span
            ><t-input
              v-model="filters.search"
              placeholder="搜索标题或作品 ID"
              clearable
              @enter="query"
          /></label>
          <label class="wt-filter-field"
            ><span class="wt-filter-field__label">平台</span
            ><t-select
              v-model="filters.platform"
              clearable
              placeholder="全部"
              :options="publicationPlatforms.options.value"
              :loading="publicationPlatforms.loading.value"
          /></label>
          <label class="wt-filter-field"
            ><span class="wt-filter-field__label">发布账号</span
            ><t-select
              v-model="filters.media_account_id"
              filterable
              remote
              clearable
              placeholder="全部"
              :loading="accountLoading"
              :options="accountOptions"
              @search="searchAccount"
            /><span v-if="accountError" class="work-field-error"
              >{{ accountError
              }}<t-button variant="text" size="small" @click="searchAccount()"
                >重试</t-button
              ></span
            ></label
          >
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">作品状态</span>
            <t-select v-model="filters.work_status" :options="statusOptions" clearable placeholder="全部" />
          </label>
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">表现标签</span>
            <t-select v-model="filters.tag" :options="tagOptions" clearable placeholder="全部" />
          </label>
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">排序</span>
            <t-select v-model="filters.sort_by" :options="sortOptions" placeholder="全部" />
          </label>
          <div class="wt-filter-actions">
            <t-button @click="query">查询</t-button
            ><t-button theme="default" variant="outline" @click="reset"
              >重置</t-button
            >
          </div>
          <ResourceAdvancedToggle v-model="advanced" />
          <div v-if="advanced" class="wt-advanced-filters">
            <label class="wt-filter-field">
              <span class="wt-filter-field__label">评论置顶</span>
              <t-select v-model="filters.has_pinned_comment" :options="pinnedOptions" clearable placeholder="全部" aria-label="评论置顶" />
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
          <t-button size="small" :loading="refreshingSelection" @click="refreshSelection">批量刷新指标</t-button>
        </ResourceSelectionToolbar>
        <t-table
          v-model:selected-row-keys="selectedRows"
          class="resource-data-table"
          row-key="id"
          :data="rows"
          :columns="columns"
          :loading="loading || detailLoading"
          :pagination="{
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
          <template #title="{ row }"
            ><div class="work-title">
              <button
                v-if="coverURL(row)"
                class="work-cover"
                type="button"
                :aria-label="`预览作品封面 ${row.title}`"
                @click="previewCover(row)"
              >
                <FileThumbnail :id="row.id" :load-thumbnail="client.readThumbnail" :preferred-src="row.platform_cover_url" /></button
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
          <template #account="{ row }"
            ><t-button
              variant="text"
              size="small"
              @click="viewAccount(row.media_account_id)"
              >{{
                row.account_name || `账号 ${row.media_account_id}`
              }}</t-button
            ></template
          >
          <template #category="{ row }">{{
            categoryName(row.category_id)
          }}</template>
          <template #metrics="{ row }">
            <template v-if="metricsSupported(row)">
              <div class="work-metrics-grid">
                <span v-for="col in listMetricColumns" :key="col.colKey"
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
                  'work-field-error': row.metrics?.status === 'failed',
                }"
              >
                {{ metricStatus(row) }}
              </div>
            </template>
            <span v-else>—</span>
          </template>
          <template #comments="{ row }">
            <div class="work-comments-summary">
              <ResourceNameLink v-if="interactionPlatforms.includes(row.platform)" @click="commentPreviewWork = row"
                :aria-label="`评论速览 ${row.title}`">{{ commentCount(row.comment_count) }} 条评论 · {{ commentCount(row.unread_comment_count) }} 条未回复</ResourceNameLink>
              <span v-else>—</span>
              <ResourceStatusBadge v-if="row.has_pinned_comment" label="已置顶" tone="info" />
            </div>
          </template>
          <template #published_at="{ row }">{{
            date(row.published_at)
          }}</template>
          <template #op="{ row }">
            <ResourceRowActions>
              <t-button variant="text" size="small" @click="openDetail(row)">详情</t-button>
              <t-button v-if="canReplicateWork(row)" variant="text" size="small" @click="replicateWork(row)">发起复刻</t-button>
              <span v-if="canOfferFirstComment(row)" :title="firstCommentReason(row) || undefined">
                <t-button variant="text" size="small" :disabled="Boolean(firstCommentReason(row))"
                  :aria-description="firstCommentReason(row) || undefined" @click="openFirstComment(row)">发首评/置顶</t-button>
              </span>
            </ResourceRowActions>
          </template>
          <template #empty
            ><ResourceEmptyState title="暂无已公开作品" /></template>
        </t-table>
      </ResourceCard>
    </template>
    <ResourceDetailPage
      v-else
      title="作品详情"
      back-label="返回作品列表"
      :busy="detailLoading"
      @back="back"
    >
      <template #footer>
        <t-button theme="default" variant="outline" @click="editTags">编辑标签</t-button>
        <t-button v-if="canReplicateWork(detail)" theme="primary" @click="replicateWork(detail)">发起复刻</t-button>
        <span v-if="canOfferFirstComment(detail)" :title="firstCommentReason(detail) || undefined">
          <t-button theme="default" variant="outline" :disabled="Boolean(firstCommentReason(detail))" :aria-description="firstCommentReason(detail) || undefined"
            @click="openFirstComment(detail)">发首评/置顶</t-button>
        </span>
      </template>
      <FeedbackAlert v-if="detailError" theme="error" :message="detailError"
        ><t-button variant="text" @click="retryDetail">重试打开作品</t-button
        ><t-button variant="text" @click="back"
          >返回作品列表</t-button
        ></FeedbackAlert
      >
      <FeedbackAlert v-if="error" theme="error" :message="error" />
      <ResourceCard class="detail-card"
        ><ResourceSection title="作品信息"
          ><ResourceDescriptions>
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
            <t-descriptions-item label="发布账号"
              ><t-button
                variant="text"
                @click="viewAccount(detail.media_account_id)"
                >{{
                  detail.account_name || `账号 ${detail.media_account_id}`
                }}</t-button
              ></t-descriptions-item
            >
            <t-descriptions-item label="平台作品 ID">{{
              detail.platform_work_id
            }}</t-descriptions-item>
            <t-descriptions-item label="真实 UID">{{
              detail.platform_account_uid
            }}</t-descriptions-item>
            <t-descriptions-item label="标题" full>{{
              detail.title
            }}</t-descriptions-item>
            <t-descriptions-item label="封面" full
              ><button
                v-if="coverURL(detail)"
                class="work-detail-cover"
                type="button"
                aria-label="预览作品封面"
                @click="previewCover(detail)"
              >
                <img :src="coverURL(detail)" alt="作品封面" /></button
            ></t-descriptions-item>
            <t-descriptions-item label="公开链接" full
              ><a
                v-if="publicURL(detail)"
                :href="publicURL(detail)"
                target="_blank"
                rel="noopener noreferrer"
                >{{ detail.work_url }}</a
              ></t-descriptions-item
            >
            <t-descriptions-item label="平台实际发布时间">{{
              date(detail.published_at)
            }}</t-descriptions-item>
            <t-descriptions-item label="首次核实公开时间">{{
              date(detail.first_observed_at)
            }}</t-descriptions-item>
          </ResourceDescriptions></ResourceSection
        ></ResourceCard
      >
      <ResourceCard v-if="interactionPlatforms.includes(detail.platform)" class="detail-card">
        <ResourceSection title="作品评论">
          <ResourceDescriptions>
            <t-descriptions-item label="评论 / 未回复">
              <ResourceNameLink @click="commentPreviewWork = detail" aria-label="评论速览">
                {{ commentCount(detail.comment_count) }} / {{ commentCount(detail.unread_comment_count) }}
              </ResourceNameLink>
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
            <t-button theme="default" variant="outline" :loading="refreshing.includes(String(detail.id))"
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
          <FeedbackAlert v-if="trendError" theme="error" :message="trendError">
            <t-button variant="text" @click="loadTrend(String(detail.id))">重试</t-button>
          </FeedbackAlert>
          <t-loading v-else-if="trendLoading" text="正在加载趋势" />
          <WorkMetricTrend v-else :snapshots="metricSnapshots" />
        </ResourceSection>
      </ResourceCard>
      <ResourceCard class="detail-card"
        ><ResourceSection title="来源信息"
          ><ResourceDescriptions>
            <t-descriptions-item label="发布任务"
              ><t-button variant="text" @click="sourceTask(detail)"
                >任务 {{ detail.publication_id }}</t-button
              ></t-descriptions-item
            >
            <t-descriptions-item label="成片 ID">{{
              detail.composite_output_id
            }}</t-descriptions-item>
          </ResourceDescriptions></ResourceSection
        ></ResourceCard
      >
    </ResourceDetailPage>
    <ResourceOverlay v-model:visible="tagsVisible" title="编辑标签" :busy="savingTags" form-actions>
      <FeedbackAlert v-if="tagError" theme="error" :message="tagError" />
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
    <InteractionTaskEditor :visible="Boolean(firstCommentWork)" :work="firstCommentWork" :actor="interactionActor"
      @update:visible="visible => { if (!visible) firstCommentWork = null }" @saved="openSavedInteraction" />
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
.work-metrics-label {
  color: var(--wt-color-text-secondary);
}
.work-metrics-status {
  font-size: 12px;
  color: var(--wt-color-text-secondary);
}
.work-field-error {
  font-size: 12px;
  color: var(--wt-color-danger-text);
}
</style>
