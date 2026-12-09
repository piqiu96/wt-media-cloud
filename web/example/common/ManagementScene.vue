<script setup>
import { computed, nextTick, onActivated, onDeactivated, ref, watch } from 'vue'
import { useMediaQuery } from '../../src/shared/composables/useMediaQuery.js'
import ResourceCard from '../../src/shared/ui/resource/ResourceCard.vue'
import ResourceDescriptions from '../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceEmptyState from '../../src/shared/ui/resource/ResourceEmptyState.vue'
import ResourceFilterBar from '../../src/shared/ui/resource/ResourceFilterBar.vue'
import ResourceFilterToggle from '../../src/shared/ui/resource/ResourceFilterToggle.vue'
import ResourceForm from '../../src/shared/ui/resource/ResourceForm.vue'
import ResourceNameLink from '../../src/shared/ui/resource/ResourceNameLink.vue'
import ResourceOverlay from '../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourcePageLayout from '../../src/shared/ui/resource/ResourcePageLayout.vue'
import ResourceRowActions from '../../src/shared/ui/resource/ResourceRowActions.vue'
import ResourceSelectionToolbar from '../../src/shared/ui/resource/ResourceSelectionToolbar.vue'
import ResourceStatGrid from '../../src/shared/ui/resource/ResourceStatGrid.vue'
import ResourceStatusBadge from '../../src/shared/ui/resource/ResourceStatusBadge.vue'
import { opColumnWidth } from '../../src/shared/ui/resource/opColumnWidth.js'
import FormError from '../../src/shared/ui/feedback/FormError.vue'
import { feedback } from '../../src/shared/ui/feedback/index.js'
import { batchStatuses, categories, createBatch, managementRows, platforms, updateBatch } from './managementData.js'

const emit = defineEmits(['navigate'])
const allColumns = [
  { colKey: 'selection', type: 'multiple', width: 48 },
  { colKey: 'id', title: '批次 ID', width: 84 },
  { colKey: 'name', title: '批次名称', width: 158, ellipsis: true },
  { colKey: 'category', title: '内容类目', width: 92 },
  { colKey: 'account', title: '发布账号', width: 130 },
  { colKey: 'status', title: '状态', width: 108 },
  { colKey: 'autoPublish', title: '自动发布', width: 110 },
  { colKey: 'updatedAt', title: '最近更新', width: 148 },
  { colKey: 'op', title: '操作', fixed: 'right', width: opColumnWidth(['详情', '编辑', '删除'], { variant: 'text', primary: true }) },
]
const compactColumns = useMediaQuery('(max-width: 1100px)')
const columns = computed(() => compactColumns.value ? allColumns.filter(column => column.colKey !== 'updatedAt') : allColumns)
const tableScroll = computed(() => ({ x: `${columns.value.reduce((width, column) => width + column.width, 0)}px` }))
const statuses = Object.entries(batchStatuses).map(([value, status]) => ({ value, label: status.label }))
const categoryOptions = categories.map(value => ({ value, label: value }))
const dataStates = [
  { value: 'ready', label: '有数据' }, { value: 'empty', label: '无数据' },
  { value: 'error', label: '加载失败' }, { value: 'forbidden', label: '无权限' },
]
const emptyTitles = {
  empty: '暂无发布批次', 'filtered-empty': '没有符合筛选条件的批次',
  error: '发布批次加载失败', forbidden: '无权查看发布批次',
}
const extraActions = [
  { value: 'copy', content: '复制' }, { value: 'records', content: '发布记录' },
  { value: 'copy-id', content: '复制 ID' }, { value: 'delete', content: '删除', theme: 'error' },
]
const pageSizes = [10, 20, 50]
const blankFilters = () => ({ keyword: '', platform: '', status: '', category: '' })
const dataState = ref('ready'), advanced = ref(false)
const filters = ref(blankFilters()), applied = ref(blankFilters()), activeMetric = ref('')
const page = ref(1), pageSize = ref(pageSizes[0]), selected = ref([])
const panel = ref(null), scrollPositions = ref(null)
const preview = ref(null), records = ref(null), editor = ref(null), configuration = ref(null)
const confirmation = ref(null), nameError = ref(''), switching = ref('')

const filteredRows = computed(() => {
  const { keyword, platform, status, category } = applied.value
  const term = keyword.toLowerCase()
  return managementRows.value.filter(row =>
    (!term || row.id.includes(term) || row.name.toLowerCase().includes(term)) &&
    (!platform || row.platform === platform) && (!status || row.status === status) && (!category || row.category === category))
})
const pageRows = computed(() => filteredRows.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value))
const visibleSelection = computed(() => selected.value.filter(id => pageRows.value.some(row => row.id === id)))
const emptyState = computed(() => {
  if (dataState.value !== 'ready') return dataState.value
  if (!managementRows.value.length) return 'empty'
  if (!filteredRows.value.length) return 'filtered-empty'
  return ''
})
const metrics = computed(() => statuses.slice(0, 3).map(({ value, label }) => ({
  key: value, label, value: managementRows.value.filter(row => row.status === value).length,
  unit: '批', tone: batchStatuses[value].tone,
})))
watch(filteredRows, rows => {
  page.value = Math.min(page.value, Math.max(1, Math.ceil(rows.length / pageSize.value)))
  const ids = new Set(rows.map(row => row.id))
  selected.value = selected.value.filter(id => ids.has(id))
})

function applyFilters(metric = '') {
  applied.value = { ...filters.value, keyword: filters.value.keyword.trim() }
  activeMetric.value = metric
  page.value = 1
  tableScrollHost()?.scrollTo({ top: 0 })
}
function resetFilters() {
  filters.value = blankFilters()
  applyFilters()
}
function filterByMetric(status) {
  filters.value.status = activeMetric.value === status ? '' : status
  applyFilters(filters.value.status)
}
function changeDataState(value) {
  dataState.value = value
  if (value !== 'ready') selected.value = []
}
function recoverEmptyState() {
  if (emptyState.value === 'filtered-empty') resetFilters()
  if (emptyState.value === 'error') dataState.value = 'ready'
}
function changePage({ current, pageSize: size }) {
  page.value = size === pageSize.value ? current : 1
  pageSize.value = size
  tableScrollHost()?.scrollTo({ top: 0 })
}
function selectRows(keys) {
  const ids = new Set(pageRows.value.map(row => row.id))
  selected.value = [...selected.value.filter(id => !ids.has(id)), ...keys]
}
function scrollHost() {
  let host = panel.value?.$el.parentElement
  while (host && !/(auto|scroll)/.test(getComputedStyle(host).overflowY)) host = host.parentElement
  return host || document.scrollingElement
}
function tableScrollHost() {
  return panel.value?.$el.querySelector('.t-table__content')
}
function openDetail(row, event) {
  if (event) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
  }
  const table = tableScrollHost()
  scrollPositions.value = { top: scrollHost()?.scrollTop || 0, tableTop: table?.scrollTop || 0, tableLeft: table?.scrollLeft || 0 }
  emit('navigate', 'detail', row.id)
}
onActivated(async () => {
  if (!scrollPositions.value) return
  await nextTick()
  const host = scrollHost()
  const { top, tableTop, tableLeft } = scrollPositions.value
  if (host) host.scrollTop = top
  tableScrollHost()?.scrollTo({ top: tableTop, left: tableLeft })
  scrollPositions.value = null
})

onDeactivated(() => {
  preview.value = null
  records.value = null
  editor.value = null
  configuration.value = null
  confirmation.value = null
})

function requestSwitch(row, enabled) {
  if (switching.value || confirmation.value) return
  const verb = enabled ? '启用' : '暂停'
  confirmation.value = {
    title: `${verb}自动发布`, message: `为「${row.name}」${verb}自动发布。`, label: verb,
    apply: () => saveSwitch(row, enabled, verb),
  }
}
async function saveSwitch(row, enabled, verb) {
  switching.value = row.id
  try {
    await new Promise(resolve => setTimeout(resolve, 240))
    updateBatch(row, { autoPublish: enabled })
    feedback.toast.success(`自动发布已${verb}`)
  } finally {
    switching.value = ''
  }
}
function applyConfirmation() {
  const pending = confirmation.value
  confirmation.value = null
  pending?.apply()
}
function openEditor(mode, row) {
  nameError.value = ''
  editor.value = { mode, row, name: mode === 'copy' ? `${row.name} 副本` : row?.name ?? '' }
}
function saveEditor() {
  const draft = editor.value
  if (!draft) return
  const name = draft.name.trim()
  if (!name) {
    nameError.value = '请输入批次名称'
    return
  }
  if (draft.mode === 'edit') updateBatch(draft.row, { name })
  else {
    managementRows.value.unshift(createBatch(name, draft.row))
    dataState.value = 'ready'
    resetFilters()
  }
  editor.value = null
  feedback.toast.success('已保存')
}
function requestRemoval(ids) {
  const rows = managementRows.value.filter(row => ids.includes(row.id))
  if (!rows.length) return
  const target = rows.length === 1 ? `「${rows[0].name}」` : `选中的 ${rows.length} 个批次`
  confirmation.value = {
    title: rows.length === 1 ? '删除批次' : '批量删除',
    message: `将删除${target}及其配置，已公开的稿件仍可查看。删除后无法恢复。`, label: '删除', danger: true,
    apply() {
      managementRows.value = managementRows.value.filter(row => !ids.includes(row.id))
      feedback.toast.success('已删除')
    },
  }
}
async function selectAction(action, row) {
  if (action.value === 'copy') openEditor('copy', row)
  if (action.value === 'records') records.value = row
  if (action.value === 'delete') requestRemoval([row.id])
  if (action.value === 'copy-id') {
    try {
      await navigator.clipboard.writeText(row.id)
      feedback.toast.success('已复制批次 ID')
    } catch {
      feedback.toast.error('复制失败，请重试')
    }
  }
}
function saveConfiguration() {
  updateBatch(configuration.value.row, { autoPublish: configuration.value.enabled })
  configuration.value = null
  feedback.toast.success('已保存')
}
</script>

<template>
  <ResourcePageLayout title="发布批次" data-testid="management-scene">
    <template #actions>
      <label class="management-source">
        <span>示例状态</span>
        <t-select class="management-state-select" :value="dataState" :options="dataStates" data-testid="management-data-state" @change="changeDataState" />
      </label>
      <t-button v-if="dataState !== 'forbidden'" theme="primary" variant="base" data-testid="management-create" @click="openEditor('create')">新增</t-button>
    </template>

    <ResourceStatGrid v-if="dataState === 'ready' && managementRows.length" :items="metrics" interactive :active-key="activeMetric" @select="filterByMetric" />
    <ResourceCard ref="panel" class="resource-list-panel">
      <ResourceFilterBar v-if="dataState === 'ready'">
        <label class="wt-filter-field wt-filter-field--wide">
          <span class="wt-filter-field__label">关键词</span>
          <t-input v-model="filters.keyword" data-testid="management-keyword" placeholder="输入批次名称或 ID" clearable @enter="applyFilters()" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">发布平台</span>
          <t-select v-model="filters.platform" data-testid="management-platform" :options="platforms" placeholder="全部" clearable />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">状态</span>
          <t-select v-model="filters.status" data-testid="management-status" :options="statuses" placeholder="全部" clearable />
        </label>
        <div class="wt-filter-actions">
          <t-button theme="primary" data-testid="management-search" @click="applyFilters()">查询</t-button>
          <t-button theme="default" variant="base" data-testid="management-reset" @click="resetFilters">重置</t-button>
        </div>
        <ResourceFilterToggle v-model="advanced" controls="management-advanced-filters" :count="applied.category ? 1 : 0" data-testid="management-advanced-toggle" />
        <div v-if="advanced" id="management-advanced-filters" class="wt-advanced-filters">
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">内容类目</span>
            <t-select v-model="filters.category" data-testid="management-category" :options="categoryOptions" placeholder="全部" clearable />
          </label>
        </div>
      </ResourceFilterBar>

      <ResourceEmptyState v-if="emptyState" :variant="emptyState" :title="emptyTitles[emptyState]" :data-testid="`management-empty-${emptyState}`" @action="recoverEmptyState" />
      <template v-else>
        <ResourceSelectionToolbar :count="selected.length" unit="个批次" data-testid="management-selection" @clear="selected = []">
          <t-button theme="danger" variant="text" @click="requestRemoval(selected)">批量删除</t-button>
        </ResourceSelectionToolbar>
        <t-table class="resource-data-table management-table" data-testid="management-table" row-key="id" table-layout="fixed" :data="pageRows" :columns="columns"
          :max-height="440" :scroll="tableScroll" :row-attributes="({ row }) => ({ 'data-testid': `management-row-${row.id}` })"
          :selected-row-keys="visibleSelection" @select-change="selectRows">
          <template #name="{ row }">
            <ResourceNameLink behavior="navigate" as="a" :href="`?scene=detail&id=${row.id}`" :data-testid="`management-detail-${row.id}`" @click="openDetail(row, $event)">{{ row.name }}</ResourceNameLink>
          </template>
          <template #category="{ row }"><t-tag theme="default" variant="light-outline">{{ row.category }}</t-tag></template>
          <template #account="{ row }">
            <ResourceNameLink behavior="preview" :data-testid="`management-preview-${row.id}`" @click="preview = row">{{ row.account }}</ResourceNameLink>
          </template>
          <template #status="{ row }"><ResourceStatusBadge v-bind="batchStatuses[row.status]" /></template>
          <template #autoPublish="{ row }">
            <ResourceRowActions v-if="row.autoPublish === null">
              <t-button theme="primary" variant="text" size="small" :data-testid="`management-configure-${row.id}`" @click="configuration = { row, enabled: true }">配置</t-button>
            </ResourceRowActions>
            <t-switch v-else :value="row.autoPublish" :label="['启用', '暂停']" :loading="switching === row.id" :disabled="Boolean(switching)"
              role="switch" tabindex="0" :aria-checked="row.autoPublish" :aria-disabled="Boolean(switching)"
              :aria-label="`${row.name}自动发布`" :data-testid="`management-switch-${row.id}`" @change="requestSwitch(row, $event)"
              @keydown.enter.prevent="requestSwitch(row, !row.autoPublish)" @keydown.space.prevent="requestSwitch(row, !row.autoPublish)" />
          </template>
          <template #op="{ row }">
            <ResourceRowActions>
              <t-button theme="primary" variant="text" size="small" class="is-primary" @click="openDetail(row)">详情</t-button>
              <t-button theme="primary" variant="text" size="small" @click="openEditor('edit', row)">编辑</t-button>
              <t-dropdown v-if="row.extendedActions" :options="extraActions" trigger="click" :min-column-width="160" @click="selectAction($event, row)">
                <t-button theme="primary" variant="text" size="small" :data-testid="`management-more-${row.id}`">更多</t-button>
              </t-dropdown>
              <t-button v-else theme="danger" variant="text" size="small" @click="requestRemoval([row.id])">删除</t-button>
            </ResourceRowActions>
          </template>
        </t-table>
        <div class="management-pagination" data-testid="management-pagination">
          <t-pagination :current="page" :page-size="pageSize" :total="filteredRows.length" :page-size-options="pageSizes" :show-jumper="false" @change="changePage" />
        </div>
      </template>
    </ResourceCard>

    <ResourceOverlay v-if="preview" visible title="账号速览" @close="preview = null">
      <ResourceDescriptions>
        <t-descriptions-item label="发布账号">{{ preview.account }}</t-descriptions-item>
        <t-descriptions-item label="发布平台">{{ platforms.find(item => item.value === preview.platform)?.label }}</t-descriptions-item>
        <t-descriptions-item label="所属运营">{{ preview.owner }}</t-descriptions-item>
      </ResourceDescriptions>
      <template #footer><t-button theme="default" variant="base" @click="preview = null">关闭</t-button></template>
    </ResourceOverlay>
    <ResourceOverlay v-if="records" visible title="发布记录" @close="records = null">
      <ResourceDescriptions>
        <t-descriptions-item label="发布批次">{{ records.name }}</t-descriptions-item>
        <t-descriptions-item label="已公开">{{ records.published }} 条</t-descriptions-item>
        <t-descriptions-item label="最近更新">{{ records.updatedAt }}</t-descriptions-item>
      </ResourceDescriptions>
      <template #footer><t-button theme="default" variant="base" @click="records = null">关闭</t-button></template>
    </ResourceOverlay>
    <ResourceOverlay v-if="editor" visible :title="{ create: '新增批次', edit: '编辑批次', copy: '复制批次' }[editor.mode]" @close="editor = null">
      <ResourceForm @submit="saveEditor">
        <t-form-item label="批次名称" required-mark>
          <t-input v-model="editor.name" aria-label="批次名称" :maxlength="60" :aria-describedby="nameError ? 'management-name-error' : undefined" @change="nameError = ''" />
          <FormError id="management-name-error" :message="nameError" />
        </t-form-item>
      </ResourceForm>
      <template #footer>
        <t-button theme="default" variant="base" @click="editor = null">取消</t-button>
        <t-button theme="primary" variant="base" @click="saveEditor">保存</t-button>
      </template>
    </ResourceOverlay>
    <ResourceOverlay v-if="configuration" visible title="配置自动发布" @close="configuration = null">
      <ResourceForm @submit="saveConfiguration">
        <t-form-item label="自动发布" required-mark>
          <t-radio-group v-model="configuration.enabled" aria-label="自动发布" :options="[{ label: '启用', value: true }, { label: '暂停', value: false }]" />
        </t-form-item>
      </ResourceForm>
      <template #footer>
        <t-button theme="default" variant="base" @click="configuration = null">取消</t-button>
        <t-button theme="primary" variant="base" @click="saveConfiguration">保存</t-button>
      </template>
    </ResourceOverlay>
    <ResourceOverlay v-if="confirmation" visible :title="confirmation.title" :width="440" @close="confirmation = null">
      <p class="management-confirmation">{{ confirmation.message }}</p>
      <template #footer>
        <t-button theme="default" variant="base" @click="confirmation = null">取消</t-button>
        <t-button :theme="confirmation.danger ? 'danger' : 'primary'" variant="base" @click="applyConfirmation">{{ confirmation.label }}</t-button>
      </template>
    </ResourceOverlay>
  </ResourcePageLayout>
</template>

<style scoped>
.management-source { display: flex; align-items: center; gap: 8px; white-space: nowrap; font-size: var(--wt-font-size-table); }
.management-state-select { width: 128px; }
.resource-list-panel:has(.management-table) {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  /* Leave room for the gallery header, page heading, statistics, and bottom padding. */
  max-height: max(440px, calc(100dvh - 304px));
}
.resource-list-panel > :not(.management-table) { flex-shrink: 0; }
.management-table { display: flex; flex-direction: column; min-height: 0; }
.management-table :deep(.t-table__content) { min-height: 0; }
.management-pagination { margin-top: 16px; }
.management-confirmation { margin: 0; }
</style>
