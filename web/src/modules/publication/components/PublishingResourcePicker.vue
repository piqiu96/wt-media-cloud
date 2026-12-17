<script setup>
import FileThumbnail from "../../../shared/ui/resource/FileThumbnail.vue";
import { coverMatchesProfile, coverProfileProblem } from "../coverPreparation.js";
import { OutputVideoStatus } from "../../compose/outputStatus.js";
import { computed, onMounted, ref, watch } from "vue";
import ResourceRowActions from "../../../shared/ui/resource/ResourceRowActions.vue";
import ResourceNameLink from "../../../shared/ui/resource/ResourceNameLink.vue";
import ResourceOverlay from "../../../shared/ui/resource/ResourceOverlay.vue";
import ResourceFilterBar from "../../../shared/ui/resource/ResourceFilterBar.vue";
import ResourceEmptyState from "../../../shared/ui/resource/ResourceEmptyState.vue";
import { createComposeClient } from "../../../shared/api/compose.js";
import { createFilesClient } from "../../../shared/api/files.js";
import FeedbackAlert from "../../../shared/ui/feedback/FeedbackAlert.vue";
import { createMediaAccountClient } from "../../../shared/api/mediaAccounts.js";
import { createPublicationClient, createPublicationBatchClient } from "../../../shared/api/publication.js";
import { createImageClient } from "../../../shared/api/image.js";
import { batchOutputID, batchOutputProblem } from "../useBatchResourceCatalog.js";
import { accountUnavailable, isOwnOutputReservation, outputOccupancy, outputUnavailable } from "../eligibility.js";
import { formatBytes } from "../../../shared/utils/units.js";
import { formatPublicationTime } from "../dateTime.js";
const props = defineProps({
  visible: Boolean,
  kind: String,
  usage: {type:String, default:"cover"},
  aspect: Array,
  cropExisting: Boolean,
  category: String,
  account: Object,
  userId: String,
  batch: Boolean,
  batchId: String,
  platform: { type: String, default: "baidu" },
  teamId: String,
  excludedIds: { type: Array, default: () => [] },
});
const emit = defineEmits(["update:visible", "selected", "view-account"]);
const accounts = createMediaAccountClient(),
  publication = createPublicationClient(),
  images = createImageClient(),
  categories = createComposeClient(),
  files = createFilesClient();
const categoryNames = ref(new Map());
const rows = ref([]),
  total = ref(0),
  page = ref(1),
  search = ref(""),
  busy = ref(false),
  error = ref("");
const titles = {
  account: "选择发布账号",
  output: "选择成片",
  image: "选择发布封面",
};
const columns = computed(() => {
  if (props.kind === "output") {
    return [
      { colKey: "id", title: "ID", width: 76 },
      { colKey: "name", title: "成片名称", width: 440 },
      { colKey: "scope", title: "视频信息", width: 190 },
      { colKey: "op", title: "操作", width: 100, fixed: "right" },
    ];
  }
  return [
    { colKey: "id", title: "ID", width: 80 },
    {
      colKey: "name",
      title: props.kind === "account" ? "发布账号" : "名称",
      width: 240,
    },
    {
      colKey: "scope",
      title: props.kind === "account" ? "账号所属用户 / 真实 UID" : "资源信息",
      width: 200,
    },
    { colKey: "op", title: "选择", width: 240 },
  ];
});
function outputDurationText(row) {
  const ms = Number(row?.media?.duration_ms);
  const seconds = Number.isFinite(ms) && ms > 0
    ? ms / 1000
    : Number(row?.media?.duration ?? row?.media?.duration_seconds);
  if (!Number.isFinite(seconds) || seconds <= 0) return "";
  const totalSec = Math.round(seconds);
  const mins = Math.floor(totalSec / 60);
  const secs = totalSec % 60;
  return `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
}
function outputSpecParts(row) {
  const parts = [];
  const duration = outputDurationText(row);
  if (duration) parts.push(duration);
  const w = Number(row?.media?.width);
  const h = Number(row?.media?.height);
  if (Number.isFinite(w) && w > 0 && Number.isFinite(h) && h > 0) parts.push(`${w}×${h}`);
  const size = formatBytes(row?.file_size_bytes);
  if (size && size !== "-") parts.push(size);
  return parts;
}
function imageCategory(row) {
  const ids = row.category_ids || [];
  if (!ids.length) return "通用";
  return ids.map(id => categoryNames.value.get(String(id))).filter(Boolean).join("、");
}
function imageURL(row) {
  if (!row.resource_path) return '';
  try { return files.resourceURL(row); }
  catch { return ''; } // 旧记录的路径不可读时由缩略图接口提供预览。
}
async function loadImageCategories() {
  const data = await categories.listCategories({ scope: "all", enabled: true });
  categoryNames.value = new Map(data.map(category => [String(category.id), category.name]));
}
let sequence = 0;
async function load() {
  const n = ++sequence;
  busy.value = true;
  error.value = "";
  try {
    const params = { page: page.value, page_size: 10, search: search.value };
    let data;
    if (props.batch && props.kind === "account")
      data = await createPublicationBatchClient().accounts({ ...params, platform: props.platform, category_id: props.category });
    else if (props.kind === "account")
      data = await accounts.listPage({ ...params, platform: props.platform, user_id: props.userId });
    else if (props.kind === "output")
      data = await publication.outputs({
        ...params,
        platform: props.platform || "baidu",
        only_available: true,
        ...(props.category && { category_id: props.category }),
        ...(props.batchId && { exclude_batch_id: props.batchId }),
      });
    else data = await images.listImageAsset({ ...params, usage: props.usage, enabled: true, category_id: props.category });
    if (n !== sequence) return;
    if (!props.batch && props.kind === "output" && (data.items || []).some(row => !['none', 'soft_reserved', 'hard_occupied'].includes(outputOccupancy(row))))
      throw new Error("暂时无法确认成片占用，请重新查询");
    rows.value = (data.items || []).filter(row => props.kind !== 'output' ||
      outputOccupancy(row) !== 'soft_reserved' || isOwnOutputReservation(row, props.batchId));
    total.value = data.total || 0;
  } catch (e) {
    if (n === sequence) {
      rows.value = [];
      total.value = 0;
      error.value = e.message;
    }
  } finally {
    if (n === sequence) busy.value = false;
  }
}
function canCrop(row) {
  return props.cropExisting && props.kind === 'image' && props.usage === 'cover' &&
    props.aspect && row.file_id && row.resource_path &&
    !coverMatchesProfile(row, { aspect: props.aspect }, props.platform);
}
function reason(row) {
  if (props.batch && props.kind === "account") {
    if (props.excludedIds.includes(String(row.id))) return "已选择该账号";
    return row.eligible === true ? "" : row.reason || "账号资格未知";
  }
  if (props.batch && props.kind === "output") {
    if (props.excludedIds.includes(batchOutputID(row))) return "已选择";
    return batchOutputProblem(row, props.category, props.teamId, props.platform, props.batchId);
  }
  return props.kind === "account"
    ? accountUnavailable(row, props.category, props.userId, props.platform)
    : props.kind === "output"
      ? outputUnavailable(row, props.category, props.account, props.platform)
      : row.deleted_at
        ? "文件正在删除"
        : canCrop(row) ? ""
        : props.usage === "cover" && props.aspect ? coverProfileProblem(row, { aspect: props.aspect }, props.platform) : '';
}
function select(row) {
  if (busy.value || reason(row)) return;
  emit("selected", props.kind === "image" ? { ...row, image_asset_id: row.id, id: row.file_id } : row);
  emit("update:visible", false);
}
function resetPicker() {
  if (!props.visible) {
    sequence++;
    return;
  }
  page.value = 1;
  search.value = "";
  rows.value = [];
  total.value = 0;
  if (props.kind === "image" && !categoryNames.value.size) {
    loadImageCategories().catch(() => { categoryNames.value = new Map(); });
  }
  load();
}
watch(() => [props.visible, props.kind, props.category, props.platform, props.batchId], resetPicker);
onMounted(() => { if (props.visible) resetPicker(); });
</script>
<template>
  <ResourceOverlay
    form-actions
    :visible="visible"
    :title="titles[kind] || '选择资源'"
    :width="960"
    :footer="false"
    @update:visible="emit('update:visible', $event)"
  >
    <template #alert><FeedbackAlert v-if="error" theme="error" :message="error" /></template>
    <ResourceFilterBar
      ><label class="wt-filter-field wt-filter-field--wide"
        ><span class="wt-filter-field__label">搜索名称或 ID</span><t-input
          v-model="search"
          aria-label="搜索资源"
          @enter="
            page = 1;
            load();
          "
      /></label>
      <div class="wt-filter-actions">
        <t-button
          theme="primary"
          @click="
            page = 1;
            load();
          "
          >查询</t-button
        ><t-button
          variant="outline"
          @click="
            search = '';
            page = 1;
            load();
          "
          >重置</t-button
        >
      </div></ResourceFilterBar
    >
    <template v-if="kind === 'image'">
      <t-loading :loading="busy">
        <div v-if="rows.length" class="publication-image-grid">
          <button v-for="row in rows" :key="row.id" type="button" class="publication-image-option"
            :disabled="busy || !!reason(row)" @click="select(row)">
            <FileThumbnail v-if="!row.deleted_at" :thumbnail-url="row.thumbnail_url" :src="imageURL(row)" class="publication-image-option__visual" />
            <span v-else class="publication-image-option__visual" aria-hidden="true" />
            <span class="publication-image-option__name" :title="row.name">{{ row.name }}</span>
            <span class="publication-image-option__meta" :title="imageCategory(row)">
              {{ [row.width && row.height ? `${row.width} × ${row.height}` : '', imageCategory(row)].filter(Boolean).join(' · ') }}
            </span>
            <span v-if="reason(row)" class="publication-image-option__meta">{{ reason(row) }}</span>
          </button>
        </div>
        <ResourceEmptyState v-else-if="!busy && !error" title="没有符合条件的图片" />
      </t-loading>
    </template>
    <div v-else class="table-scroll-wrap resource-data-table resource-embedded-table is-flush">
      <t-table
        class="wt-resource-table"
        :data="rows"
        :columns="columns"
        :row-key="batch && kind === 'output' ? 'composite_output_id' : 'id'"
        :loading="busy"
        :empty="kind === 'output' ? '暂无可选成片（已占用或草稿预占的成片已自动隐藏）' : '没有符合当前范围的资源'"
        :scroll="{ x: '800px' }"
      >
        <template #name="{ row }">
          <span v-if="batch && kind === 'account'">{{ row.name }}</span>
          <ResourceNameLink v-else-if="kind === 'account'" behavior="preview" @click.stop="emit('view-account', String(row.id))">{{ row.platform_name || "未识别账号" }}</ResourceNameLink>
          <div v-else class="picker-output-text">
            <strong class="picker-output-title" :title="row.name || row.file_name || '未命名'">{{ row.name || row.file_name || "未命名" }}</strong>
            <div v-if="row.strategy_name || row.author_name" class="picker-output-meta">
              <span v-if="row.strategy_name">{{ row.strategy_name }}</span>
              <span v-if="row.author_name">{{ row.author_name }}</span>
            </div>
          </div>
        </template>
        <template #scope="{ row }"
          ><span v-if="batch && kind === 'account'">本人账号</span><span v-else-if="kind === 'account'"
            >{{ row.user_name || "—" }} ·
            {{ row.platform_account_id || "未识别" }}</span><div v-else-if="kind === 'output'" class="picker-output-spec">
              <div class="picker-output-spec-row">
                <template v-if="outputSpecParts(row).length">
                  <span v-for="(part, idx) in outputSpecParts(row)" :key="idx">{{ part }}</span>
                </template>
                <span v-else>—</span>
              </div>
              <small v-if="row.created_at" class="picker-output-sub">{{ formatPublicationTime(row.created_at) }}</small>
            </div></template>
        <template #op="{ row }"
          ><span v-if="reason(row)" class="picker-reason" :title="reason(row)">{{
            reason(row)
          }}</span><ResourceRowActions v-else><t-button
            :disabled="busy"
            size="small"
            variant="text"
            @click="select(row)"
            >选择</t-button
          ></ResourceRowActions></template
        >
      </t-table>
    </div>
    <div class="pagination-bar">
      <t-pagination
        :current="page"
        :page-size="10"
        :total="total"
        :show-jumper="false"
        :show-page-size="false"
        @current-change="
          page = $event;
          load();
        "
      />
    </div>
  </ResourceOverlay>
</template>
<style scoped>
.publication-image-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(158px, 100%), 1fr));
  gap: 12px;
}
.publication-image-option {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  padding: 8px;
  border: 1px solid var(--wt-border);
  border-radius: var(--wt-radius-md);
  background: var(--wt-bg-card);
  color: var(--wt-text-primary);
  text-align: left;
  cursor: pointer;
}
.publication-image-option:disabled { cursor: default; }
.publication-image-option:enabled:hover { border-color: var(--wt-primary); }
.publication-image-option:focus-visible { outline: 2px solid var(--wt-primary); outline-offset: 2px; }
.publication-image-option .publication-image-option__visual { width: 100%; height: auto; aspect-ratio: 4 / 3; background: var(--wt-bg-page); }
.publication-image-option__name, .publication-image-option__meta { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 100%; }
.publication-image-option__name { font-size: var(--wt-font-size-body); }
.publication-image-option__meta { color: var(--wt-text-tertiary); font-size: var(--wt-font-size-assist); }
.picker-output-text {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.picker-output-title {
  font-weight: 500;
  font-size: 13px;
  line-height: 1.45;
  color: var(--wt-text-primary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.picker-output-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 12px;
  color: var(--wt-text-tertiary);
  font-size: 12px;
  line-height: 1.4;
}
.picker-output-spec {
  display: flex;
  flex-direction: column;
  gap: 3px;
  font-size: 13px;
  color: var(--wt-text-primary);
  font-variant-numeric: tabular-nums;
}
.picker-output-spec-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px 8px;
}
.picker-output-sub {
  color: var(--wt-text-tertiary);
  font-size: 12px;
  line-height: 1.4;
}
.picker-reason {
  color: var(--wt-text-tertiary);
  font-size: 12px;
}
</style>
