<script setup>
import { computed, ref } from "vue";
import { usePublicationPlatforms } from "../usePublicationPlatforms.js";
// Layout and slots adapted from example/proto/publishing-design/plan/PlanList.vue.
import ResourceNameLink from "../../../shared/ui/resource/ResourceNameLink.vue";
import ResourceId from "../../../shared/ui/resource/ResourceId.vue";
import { formatDateTime } from "../../../shared/utils/datetime.js";
import ResourceStatusBadge from "../../../shared/ui/resource/ResourceStatusBadge.vue";
import { Button, Input, Select, Table, Progress } from "tdesign-vue-next";
import ResourcePageHeader from "../../../shared/ui/resource/ResourcePageHeader.vue";
import ResourceCard from "../../../shared/ui/resource/ResourceCard.vue";
import ResourceFilterBar from "../../../shared/ui/resource/ResourceFilterBar.vue";
import ResourceRowActions from "../../../shared/ui/resource/ResourceRowActions.vue";
import ResourceEmptyState from "../../../shared/ui/resource/ResourceEmptyState.vue";
import ResourceAdvancedToggle from "../../../shared/ui/resource/ResourceAdvancedToggle.vue";
import { platformLabel } from "../../../shared/utils/platforms.js";

const props = defineProps({
  rows: Array,
  filters: Object,
  categories: Array,
  page: Number,
  pageSize: Number,
  total: Number,
  loading: Boolean,
  canCreate: Boolean,
  filtered: Boolean,
  categoryFilterActive: Boolean,
  failure: String,
});
const emit = defineEmits(["open", "query", "reset", "action", "retry"]);
const advanced = ref(props.categoryFilterActive);
const platforms = usePublicationPlatforms();
const platformOptions = computed(() =>
  platforms.options.value.map(option => ({ ...option, label: platformLabel(option.value, option.label) })),
);
const count = (row) =>
  (row.goals || []).reduce((n, g) => n + g.target_count, 0);
const rate = (row) =>
  count(row) ? Math.round((row.published_count / count(row)) * 10000) / 100 : 0;
const states = {
  not_started: "待执行",
  running: "进行中",
  paused: "进行中",
  stopping: "停止中",
  ended: "已结束",
};
const tone = (row) => row.status === "ended"
  ? (row.end_reason === "achieved" ? "success" : "neutral")
  : row.status === "not_started" ? "neutral" : "info";
const ends = {
  achieved: "目标达成",
  unmet: "未达成结束",
  cancelled: "已终止",
  terminated: "已终止",
};
const statuses = Object.entries(states)
  .filter(([value]) => value !== "paused")
  .map(([value, label]) => ({ value, label }));
const operations = (row) => {
  const allowed = row.allowed_actions || [];
  return [
    ...(row.status === 'not_started' && allowed.includes('execute') ? ['execute'] : []),
    'detail', ...['edit','cancel','copy'].filter(a => allowed.includes(a)),
  ];
};
const labels = {
  detail: "详情",
  edit: "编辑",
  execute: "去执行",
  cancel: "终止",
  copy: "复制",
};
function operation(row, key) {
  if (key === "cancel" || key === "execute") emit("action", row, key);
  else emit("open", key === "copy" ? "copy" : key, row.id);
}
const columns = [
  { colKey: "id", title: "计划ID", width: 190 },
  { colKey: "identity", title: "计划名称", width: 240 },
  { colKey: "status", title: "计划状态", width: 100 },
  { colKey: "progress", title: "发布进度", width: 170 },
  { colKey: "batches", title: "批次进度", width: 100 },
  { colKey: "dates", title: "执行周期", width: 130 },
  { colKey: "updated", title: "更新时间", width: 155 },
  { colKey: "operation", title: "操作", width: 224, fixed: "right" },
];
const tableWidth = `${columns.reduce((width, column) => width + column.width, 0)}px`;
</script>

<template>
  <ResourcePageHeader title="发布计划">
    <template v-if="canCreate" #actions
      ><Button theme="primary" @click="emit('open', 'create')"
        >新增发布计划</Button
      ></template
    >
  </ResourcePageHeader>
  <ResourceCard class="resource-list-panel plan-list-panel">
    <ResourceFilterBar>
      <div class="plan-primary-filters">
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">综合搜索</span>
          <Input v-model="filters.search" placeholder="输入计划名称或 ID" clearable @enter="emit('query')" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">计划状态</span>
          <Select v-model="filters.status" :options="statuses" clearable placeholder="全部" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">发布平台</span>
          <Select v-model="filters.platform" :options="platformOptions" clearable placeholder="全部" />
        </label>
        <div class="wt-filter-actions">
          <Button id="plan-query" theme="primary" @click="emit('query')">查询</Button>
          <Button theme="default" variant="outline" @click="emit('reset')">重置</Button>
        </div>
      </div>
      <ResourceAdvancedToggle v-model="advanced" :count="Number(categoryFilterActive)" controls="plan-advanced-filters" />
      <div v-if="advanced" id="plan-advanced-filters" class="wt-advanced-filters">
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">发布类目</span>
          <Select v-model="filters.category_id"
            :options="categories.map(c => ({ value: String(c.id), label: c.name }))"
            filterable clearable placeholder="全部" />
        </label>
      </div>
    </ResourceFilterBar>
    <Table
      class="resource-data-table"
      row-key="id"
      :data="failure ? [] : rows"
      :loading="loading"
      disable-data-page
      :scroll="{ x: tableWidth }"
      :columns="columns"
      table-layout="fixed"
      :hover="true"
      :pagination="!failure && {
        current: page,
        pageSize,
        total,
        pageSizeOptions: [10, 20, 50],
        showJumper: false,
      }"
      @page-change="(p) => emit('query', p.current, p.pageSize)"
    >
      <template #id="{ row }"
        ><ResourceId :value="row.id" label="计划ID"
      /></template>
      <template #identity="{ row }"
        ><ResourceNameLink
          class="plan-list-name"
          :title="row.name"
          @click="emit('open', 'detail', row.id)"
          >{{ row.name }}</ResourceNameLink
        ></template
      >
      <template #updated="{ row }">{{
        formatDateTime(row.updated_at)
      }}</template>
      <template #status="{ row }"
        ><ResourceStatusBadge
          :tone="tone(row)"
          :label="states[row.status] || row.status"
        /><small v-if="row.end_reason">{{
          ends[row.end_reason] || row.end_reason
        }}</small></template
      >
      <template #progress="{ row }"
        ><div class="plan-list-progress">
          <span>{{ row.published_count }} / {{ count(row) }}</span
          ><span>{{ rate(row) }}%</span>
        </div>
        <Progress
          :percentage="Math.min(rate(row), 100)"
          :label="false"
          :stroke-width="6"
          color="var(--wt-primary)"
      /></template>
      <template #batches="{ row }"
        ><span class="plan-list-number"
          >{{ row.processed_batch_count }} / {{ row.batch_count }} 批</span
        ></template
      >
      <template #dates="{ row }"
        ><span class="plan-list-date">{{ row.date_start }}</span
        ><small class="plan-list-date">{{ row.date_end }}</small></template
      >
      <template #operation="{ row }"
        ><ResourceRowActions
          ><template v-for="(key, i) in operations(row)" :key="key">
            <Button variant="text" :theme="key === 'cancel' ? 'danger' : 'primary'" :class="{ 'is-primary': i === 0 && key !== 'cancel' }"
              @click="operation(row, key)">{{ labels[key] }}</Button>
          </template></ResourceRowActions
        ></template
      >
      <template #empty
        ><ResourceEmptyState v-if="!loading"
          :variant="failure || (filtered ? 'filtered-empty' : 'empty')"
          :title="failure ? '' : filtered ? '没有符合条件的计划' : '暂无发布计划'"
          @action="emit(failure ? 'retry' : 'reset')"
        /></template>
    </Table>
  </ResourceCard>
</template>

<style scoped>
.plan-list-name {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
}
.plan-list-progress {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.plan-list-progress span:last-child {
  color: var(--wt-text-tertiary);
}
.plan-list-number,
.plan-list-date {
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.plan-list-panel :deep(.resource-data-table .t-table__empty) {
  padding: 0;
}
.plan-list-panel :deep(.resource-row-actions) { flex-wrap: nowrap; white-space: nowrap; }
.plan-list-panel { container-type: inline-size; }
.plan-primary-filters {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr)) auto;
  align-items: end;
  gap: 16px 24px;
  width: 100%;
}
@container (max-width: 600px) {
  .plan-primary-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 320px) {
  .plan-primary-filters { grid-template-columns: minmax(0, 1fr); }
}
</style>
