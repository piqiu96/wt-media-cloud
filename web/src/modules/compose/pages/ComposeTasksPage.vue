<script setup>
import ResourceDetailPage from '../../../shared/ui/resource/ResourceDetailPage.vue'
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue'
import ResourceId from '../../../shared/ui/resource/ResourceId.vue'
import ComposeRelatedDetail from '../components/ComposeRelatedDetail.vue'
import ComposeTaskDetailContent from '../components/ComposeTaskDetailContent.vue'
import ResourceFilterBar from '../../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceDateRange from '../../../shared/ui/resource/ResourceDateRange.vue'
import '../production.css'
import ResourceRowActions from '../../../shared/ui/resource/ResourceRowActions.vue'
import ComposeBatchProgress from '../components/ComposeBatchProgress.vue'
import ComposeStrategyPicker from '../components/ComposeStrategyPicker.vue'
import BusinessSelect from "../../../shared/ui/fields/BusinessSelect.vue"
import { feedback } from '../../../shared/ui/feedback/index.js'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { DialogPlugin } from 'tdesign-vue-next'
import { createComposeClient } from '../../../shared/api/compose.js'
import { createSessionClient } from '../../../shared/api/session.js'
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue'
import ResourcePageHeader from '../../../shared/ui/resource/ResourcePageHeader.vue'
import BusinessStatus from '../../../shared/ui/BusinessStatus.vue'
import { opColumnWidth } from '../../../shared/ui/resource/opColumnWidth.js'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { createdRangeParams } from '../createdRange.js'
import { TRIGGER_TYPE_OPTIONS, triggerLabel } from '../labels.js'
import { missingOperatorOption, operatorIdFromOption } from '../operatorFilter.js'
import { isRetryableTask, taskCheckProps } from '../retryPolicy.js'
import {formatDurationMs} from '../../../shared/utils/units.js'
import { useTaskPolling } from '../useTaskPolling.js'
import { useAutoRefresh } from '../../../shared/utils/useAutoRefresh.js'
import ComposeTaskSelectionActions from '../components/ComposeTaskSelectionActions.vue'
import ComposeTaskBatchDetail from '../components/ComposeTaskBatchDetail.vue'
import { platformText } from '../strategySettings.js'
import { taskStatus, TASK_STATUS_LABELS, batchLabels, batchState } from '../batchActions.js'
import ComposeTaskCreateDialog from '../components/ComposeTaskCreateDialog.vue'

const client = createComposeClient()
const sessionClient = createSessionClient()
const router = useRouter()
const route = useRoute()

const rows = ref([])
const total = ref(0)
const selectedTaskKeys = ref([]), knownTaskRows = ref({}), bulkBusy = ref(false)
const selectedTaskRows = computed(() => selectedTaskKeys.value.map(id => knownTaskRows.value[id]).filter(Boolean))
const activeView = ref('tasks')
const batchVisible = ref(false)
const batchID = ref(null)
const related=ref({visible:false,kind:'task',id:null})
function openRelated(kind,id){related.value={visible:true,kind,id:Number(id)}}
const viewPages = { batches: { current: 1, pageSize: 10 }, tasks: { current: 1, pageSize: 10 } }
function openBatch(row) { batchID.value = row.id; batchVisible.value = true }
const templates = ref([])
const categories = ref([])
const teams = ref([])
const operatorOptions = ref([])
const operatorsLoading = ref(false)
let operatorRequest = 0, loadSequence = 0
const loading = ref(false)
const error = ref('')
const filters = ref({ search: '', status: '', trigger_type: '', compose_strategy_id: '', created_range: [], team_id: '', operator: '' })
const pagination = ref({ current: 1, pageSize: 10 })
const createVisible = ref(false)

const batchColumns = [
  { colKey: 'id', title: 'ID', width: 108 },
  { colKey: 'name', title: '批次名称', width: 260 },
  { colKey: 'progress', title: '全批进度', width: 256 },
  { colKey: 'strategy', title: '合成策略', width: 180 },
  { colKey: 'trigger_type', title: '触发来源', width: 112 },
  { colKey: 'operator', title: '负责人', width: 108 },
  { colKey: 'created_at', title: '创建时间', width: 144 },
  { colKey: 'op', title: '操作', width: opColumnWidth(['详情'], {variant:'text'}), fixed: 'right' },
]
const taskColumns = computed(() => [
  { colKey:'row-select',type:'multiple', fixed: 'left',width:44,checkProps:taskCheckProps },
  { colKey: 'id', title: '任务 ID', width: 104 },
  { colKey: 'name', title: '任务名称', width: 232 },
  { colKey: 'status', title: '状态与进度', width: 196 },
  { colKey: 'output', title: '成片', width: 244 },
  { colKey: 'strategy', title: '合成策略', width: 176 },
  { colKey: 'material_id', title: '关联素材', width: 224 },
  { colKey: 'operator', title: '负责人', width: 104 },
  { colKey: 'created_at', title: '创建时间', width: 144 },
  { colKey: 'op', title: '操作', width: opColumnWidth(['详情', '重试'], {variant:'text'}), fixed: 'right' },
])

const columns = computed(() => activeView.value === 'batches' ? batchColumns : taskColumns.value)
const tableScroll = computed(() => ({
  x: `${columns.value.reduce((sum, col) => sum + (col.width || 0), 0)}px`,
}))

const pagedRows = computed(() => rows.value)
watch(activeView, (next, previous) => {
  selectedTaskKeys.value = []; filters.value.status=''; if(appliedFilters.value) appliedFilters.value.status=''
  viewPages[previous] = { ...pagination.value }
  pagination.value = { ...viewPages[next] }
  load()
})
function query() { selectedTaskKeys.value = []; pagination.value.current = 1; return load({ applyFilters: true }) }
function onPageChange() { load() }
function onPageSizeChange() { pagination.value.current = 1; load() }

const statusOptions = computed(() => Object.entries(activeView.value==='tasks'?TASK_STATUS_LABELS:batchLabels).map(([value,label])=>({value,label})))
function strategyName(row) { return row.strategy_name || `策略 ${row.compose_strategy_id}` }

function taskName(row) { return row.display_name?.trim() || `合成任务 ${row.id}` }
function outputID(row) { return row.status === 'success' ? row.composite_output_id : null }
function canRetryTask(row) { return canRetry.value && isRetryableTask(row) }
function canCancelTask(row) { return row.status === 'pending' || (row.status === 'running' && !row.cancel_requested) }
/**
 * 读列表。
 *
 * `quiet` 是轮询那一遍：不掀整页 Loading、不把用户正在看的页码拨回第一页、读失败也不
 * 换掉已经拿到的那一屏（一次网络抖动不该把列表清成错误页）。
 */
const appliedFilters = ref(null)
async function load({ quiet = false, applyFilters = false } = {}) {
  if (applyFilters || !appliedFilters.value) appliedFilters.value = JSON.parse(JSON.stringify(filters.value))
  const criteria = appliedFilters.value
  const sequence = ++loadSequence
  if (!quiet) loading.value = true
  if (!quiet) error.value = ''
  try {
    const params = { page: pagination.value.current, page_size: pagination.value.pageSize, search: criteria.search.trim() }
    if (criteria.status) params.status = criteria.status
    if (criteria.trigger_type) params.trigger_type = criteria.trigger_type
    if (criteria.compose_strategy_id) params.compose_strategy_id = criteria.compose_strategy_id
    Object.assign(params, createdRangeParams(criteria.created_range))
    // 负责人筛选只按团队成员收窄：普通运营没有这个控件（服务端固定本人）；
    // 高级运营不发参数就是本团队全部，选中成员只发 operator_id；管理员按团队筛选。
    const namedOperator = operatorIdFromOption(criteria.operator)
    if (isAdmin.value && criteria.team_id) params.team_id = Number(criteria.team_id)
    if ((isAdmin.value || isSenior.value) && namedOperator) params.operator_id = namedOperator
    const data = await (activeView.value === 'batches' ? client.listComposeTaskBatches(params) : client.listComposeTasks(params))
    if (sequence !== loadSequence) return
    rows.value = data.items || []
    total.value = data.total || 0
    if (activeView.value === 'tasks') for (const row of rows.value) knownTaskRows.value[row.id] = row
  } catch (e) {
    if (!quiet && sequence === loadSequence) error.value = e?.message || '读取合成任务失败'
  } finally {
    if (!quiet && sequence === loadSequence) loading.value = false
  }
}

function reset() {
  filters.value = { search: '', status: '', trigger_type: '', compose_strategy_id: '', created_range: [], team_id: '', operator: '' }
  query()
}

// 新建走创建抽屉（它自己取「使用中的素材」当候选：入口只剩这一处了）。创建后回到第一屏
// 重读 —— 新的排队中任务会被列表轮询接管，不需要这一页自己再起一个 timer。
async function onCreated(result) {
  const created = result.created || [], failed = result.failed || []
  if (failed.length) feedback.toast.info(`已创建 ${created.length} 个任务，${failed.length} 项未受理`)
  else feedback.toast.success(`已创建 ${created.length} 个合成任务`)
  await query()
  if (result.batch?.id) openBatch(result.batch)
}

async function loadTemplates() {
  try { templates.value = await client.listTemplates() || [] } catch { templates.value = [] }
}

// 关联抽屉要用的两张表：类目名与团队名。读不到只影响那两行的说法，不拦页面。
async function loadLookups() {
  const [categoryRows, teamRows] = await Promise.all([client.listCategories().catch(() => []), client.listTeams().catch(() => [])])
  categories.value = Array.isArray(categoryRows) ? categoryRows : []
  teams.value = Array.isArray(teamRows) ? teamRows : []
}
function categoryLabel(id) { return categories.value.find((category) => category.id === id)?.name || String(id ?? '—') }
function teamLabel(id) { return teams.value.find((team) => team.id === id)?.name || (id === undefined || id === null ? '—' : `团队 ${id}`) }

// 负责人候选目录：高级运营固定本团队，管理员按所选团队取；普通运营没有这个筛选。
async function loadOperators() {
  const request = ++operatorRequest
  operatorOptions.value = []
  operatorsLoading.value = false
  if (!canFilterOperators.value) return
  if (isAdmin.value && !filters.value.team_id) {
    operatorOptions.value = []
    filters.value.operator = ''
    return
  }
  operatorsLoading.value = true
  try {
    const data = await client.listComposeOperators({ team_id: isAdmin.value ? Number(filters.value.team_id) : undefined })
    if (request !== operatorRequest) return
    operatorOptions.value = Array.isArray(data) ? data : []
    if (missingOperatorOption(filters.value.operator, operatorFilterOptions.value)) filters.value.operator = ''
  } catch {
    if (request === operatorRequest) operatorOptions.value = []
  } finally {
    if (request === operatorRequest) operatorsLoading.value = false
  }
}

function onTeamFilterChange() {
  filters.value.operator = ''
  loadOperators()
}

const activeRows = computed(() => rows.value.some(row => ['pending','running'].includes(row.status || batchState(row.counts))))
const paused = () => loading.value || createVisible.value || detailVisible.value || batchVisible.value || related.value.visible || bulkBusy.value || selectedTaskKeys.value.length > 0
const refresh = () => load({quiet:true})
useAutoRefresh(refresh,{intervalMs:3000,shouldSkip:()=> paused() || !activeRows.value})
useAutoRefresh(() => load({ quiet: true }), { shouldSkip: () => paused() || activeRows.value })

const detailVisible = ref(false)
const detail = ref(null)
const attempts = ref([])
const attemptsError = ref('')
// 与 ComposeStrategyPage 同一规则：页面据此藏重试入口；真正的授权判定在服务层，
// 藏按钮只是少一次必失败请求。
const currentUser = ref(null)
const canRetry = computed(() => Boolean(currentUser.value))
const isSenior = computed(() => currentUser.value?.role === 'senior_operator')
const isAdmin = computed(() => currentUser.value?.role === 'admin')
const canFilterOperators = computed(() => isSenior.value || isAdmin.value)
// 负责人候选只有本团队启用的成员（含本人）：未选择就是团队全部，不造伪选项。
const operatorFilterOptions = computed(() => operatorOptions.value.map((option) => ({ value: `op:${option.id}`, label: option.display_name })))

// 详情这一份：抽屉开着且任务还在跑时才轮询；关抽屉、到终态、离开页面都停。
const detailPolling = useTaskPolling(() => (detail.value ? reloadDetail(detail.value.id) : Promise.resolve()))
function syncDetailPolling() {
  if (detailVisible.value && (detail.value?.status === 'pending' || detail.value?.status === 'running')) detailPolling.start()
  else detailPolling.stop()
}

// 「哪些任务能重试」与「为什么没有按钮」都在 retryPolicy 一处：页面据此决定给不给入口，
// 详情据此说明理由，两句话不会各说各话。

async function openDetail(row) {
  related.value.visible=false
  detailVisible.value = true
  detail.value = null
  attempts.value = []
  attemptsError.value = ''
  try {
    // 按 id 重取：详情里的快照必须是库里存的那份，不是列表加载那一刻的副本。
    // 执行记录一起取：详情要按「任务状态 → 快照 → 执行记录 → 成片」组织，逐次记录
    // 不能拿任务摘要冒充。
    detail.value = await client.getComposeTask(row.id)
    attempts.value = []
    attemptsError.value = ''
    attempts.value = (await client.listComposeTaskAttempts(row.id) || []).sort((a,b) => b.attempt-a.attempt)
  } catch (e) {
    // 任务读不到才关弹窗；执行记录读不到走 attemptsError 就地提示，不掀桌子。
    if (!detail.value) {
      feedback.toast.error(e?.message || '打开任务失败')
      detailVisible.value = false
      return
    }
    attemptsError.value = e?.message || '执行记录读取失败'
  } finally {
    syncDetailPolling()
  }
}

// 重试成败都重读详情与记录：409（状态已变、不可重试）也只有重读才看得出任务现在
// 真实的样子，不能让对话框停在重试前的旧快照上。
async function reloadDetail(id) {
  try {
    detail.value = await client.getComposeTask(id)
    attemptsError.value = ''
    attempts.value = (await client.listComposeTaskAttempts(id) || []).sort((a,b) => b.attempt-a.attempt)
  } catch (e) {
    attemptsError.value = e?.message || '执行记录读取失败'
  } finally {
    syncDetailPolling()
  }
}

function closeDetail() {
  detailVisible.value = false
  detail.value = null
  syncDetailPolling()
}

function retry(item) {
  const dialog = DialogPlugin.confirm({
    header: '重试任务',
    body: `确认重试任务 ${item.id}？任务将回到排队中，按创建时的策略快照重新执行；自动容错重试机会重新计算。`,
    confirmBtn: { content: '重试', theme: 'primary' },
    onConfirm: async () => {
      dialog.destroy()
      try {
        await client.retryComposeTask(item.id)
        feedback.toast.success('重试任务已提交')
      } catch (e) {
        feedback.toast.error(e?.message || '重试失败')
      }
      await load()
      if (detailVisible.value) await reloadDetail(item.id)
    },
  })
}

function cancel(row) {
  const dialog = DialogPlugin.confirm({
    header: '取消合成任务',
    body: row.status === 'running' ? `确认取消任务 ${row.id}？取消后不可重试。` : `确认取消任务 ${row.id}？排队中的任务取消后不再执行。`,
    confirmBtn: { content: '取消任务', theme: 'danger' },
    onConfirm: async () => {
      dialog.destroy()
      try {
        const result = await client.cancelComposeTask(row.id)
        feedback.toast.success(result.status === 'cancelled' ? '已取消' : '取消请求已提交')
      } catch (e) {
        feedback.toast.error(e?.message || '取消失败')
      }
      // 成败都重读：409（已被领取）也只有重读才看得出任务现在是什么状态。
      await load()
      if (detailVisible.value) await reloadDetail(row.id)
    },
  })
}

onMounted(() => {
  load()
  loadTemplates()
  loadLookups()
  // 只为藏/显重试按钮；读失败不拦页面，角色判定由服务端兜底。
  sessionClient.me().then((me) => {
    currentUser.value = me
    loadOperators()
  }).catch(() => {})
  const routedBatch = String(route.query.batch_id || '')
  if (/^\d+$/.test(routedBatch)) openBatch({ id: Number(routedBatch) })
  const taskID = String(route.query.task_id || '')
  if (/^\d+$/.test(taskID)) openDetail({ id: Number(taskID) })
})
</script>

<template>
  <t-loading :loading="loading" :show-overlay="true">
    <div class="wt-resource-page resource-visual-approved resource-list-page production-page compose-tasks-page">
      <template v-if="!detailVisible && !batchVisible && !createVisible">
      <FeedbackAlert v-if="error" theme="error" :message="error" closable style="margin-bottom:16px" @close="error=''" />
      <ResourcePageHeader title="合成任务">
        <template #actions>
          <t-button theme="primary" @click="createVisible = true">新增合成任务</t-button>
        </template>
      </ResourcePageHeader>
      <ResourceCard class="resource-list-panel compose-tasks-card">
        <t-tabs v-model="activeView" class="compose-workspace-tabs"><t-tab-panel value="tasks" label="任务列表" /><t-tab-panel value="batches" label="任务批次" /></t-tabs>
        <ResourceFilterBar>
          <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">综合搜索</span><t-input v-model="filters.search" clearable placeholder="搜索名称或 ID" @enter="query" /></label>
          <label v-if="isAdmin" class="wt-filter-field"><span class="wt-filter-field__label">运营团队</span><BusinessSelect kind="team" filter v-model="filters.team_id" clearable @change="onTeamFilterChange"><t-option v-for="team in teams" :key="team.id" :value="team.id" :label="team.name" /></BusinessSelect></label>
          <label v-if="canFilterOperators" class="wt-filter-field"><span class="wt-filter-field__label">负责人</span><BusinessSelect kind="member" filter v-model="filters.operator" :options="operatorFilterOptions" clearable :loading="operatorsLoading" :disabled="operatorsLoading || (isAdmin && !filters.team_id)" /></label>
          <label class="wt-filter-field"><span class="wt-filter-field__label">状态</span><t-select v-model="filters.status" :options="statusOptions" clearable placeholder="全部" /></label>
          <label class="wt-filter-field compose-date-filter"><span class="wt-filter-field__label">创建时间</span><ResourceDateRange v-model="filters.created_range" value-type="YYYY-MM-DD" clearable /></label>
<label class="wt-filter-field"><span class="wt-filter-field__label">合成策略</span><ComposeStrategyPicker v-model="filters.compose_strategy_id" :filters="{ team_id: filters.team_id, operator_id: operatorIdFromOption(filters.operator) || undefined }" placeholder="全部" /></label>




            <label class="wt-filter-field"><span class="wt-filter-field__label">触发方式</span><t-select v-model="filters.trigger_type" :options="TRIGGER_TYPE_OPTIONS" clearable placeholder="全部" /></label>


        <div class="wt-filter-actions"><t-button theme="primary" @click="query">查询</t-button><t-button class="wt-secondary-button" variant="outline" @click="reset">重置</t-button></div>
</ResourceFilterBar>
        <ComposeTaskSelectionActions v-if="activeView === 'tasks'" :tasks="selectedTaskRows" :can-retry="canRetry" @clear="selectedTaskKeys = []" @busy="bulkBusy = $event" @changed="load({quiet:true})" />
        <div class="table-scroll-wrap resource-data-table">
          <t-table class="wt-resource-table" :data="pagedRows" :columns="columns" row-key="id" v-model:selected-row-keys="selectedTaskKeys" reserve-selected-row-on-paginate hover size="small" :scroll="tableScroll" empty="还没有合成任务">
            <template #id="{row}"><ResourceId :value="row.id" /></template>
            <template #name="{ row }"><span class="compose-task-name" :title="activeView === 'batches' ? row.name : taskName(row)">{{ activeView === 'batches' ? row.name : taskName(row) }}</span><span v-if="activeView === 'tasks'" class="compose-task-subline">{{ row.setting_name || '—' }}，{{ triggerLabel(row.trigger_type) }}</span></template>
            <template #trigger_type="{ row }">{{ triggerLabel(row.trigger_type) }}</template>
            <template #material_id="{row}"><ResourceNameLink behavior="preview" :title="row.material_title" @click="openRelated('material',row.material_id)">{{row.material_title}}</ResourceNameLink></template>
            <template #strategy="{row}"><ResourceNameLink behavior="preview" @click="openRelated('strategy',row.compose_strategy_id)">{{strategyName(row)}}</ResourceNameLink></template>
            <template #operator="{ row }">{{ row.operator_name || '未记录' }}</template>
            <template #output="{row}"><div v-if="outputID(row)" class="compose-output-cell"><img v-if="row.output_thumbnail_url" class="compose-output-thumb" :src="row.output_thumbnail_url" width="44" height="26" alt="" /><ResourceNameLink behavior="preview" :title="row.output_name" @click="openRelated('output',outputID(row))">{{ row.output_name }}</ResourceNameLink></div><span v-else class="compose-task-empty">—</span></template>
            <template #progress="{row}"><ComposeBatchProgress :counts="row.counts" compact><template #status><BusinessStatus :status="batchState(row.counts) === 'pending' ? 'warning' : batchState(row.counts)" :label="batchLabels[batchState(row.counts)]" /></template></ComposeBatchProgress></template>
            <template #status="{ row }">
              <div v-if="row.status==='running'" class="compose-status-running">
                <div class="compose-status-running__head">
                  <span class="compose-status-running__stage">{{ taskStatus(row) }}</span>
                  <span class="compose-status-running__pct">{{ row.progress || 0 }}%</span>
                </div>
                <t-progress :percentage="row.progress || 0" :label="false" />
              </div>
              <div v-else-if="row.status==='success'" class="compose-status-inline">
                <BusinessStatus status="success" :label="taskStatus(row)" />
                <span v-if="row.started_at && row.finished_at" class="compose-task-duration">耗时 {{ formatDurationMs(Date.parse(row.finished_at)-Date.parse(row.started_at)) }}</span>
              </div>
              <div v-else class="compose-status-cell">
                <BusinessStatus :status="row.status === 'pending' ? 'warning' : row.status" :label="taskStatus(row)" />
                <div v-if="row.status==='failed'" class="compose-task-error" :title="row.error_message">{{ row.error_message }}</div>
              </div>
            </template>
            <template #created_at="{ row }">{{ formatDateTime(row.created_at) }}</template>
            <template #finished_at="{ row }">{{ formatDateTime(row.finished_at) }}</template>
            <template #op="{ row }">
              <ResourceRowActions>
                <t-button size="small" variant="text" @click="activeView === 'batches' ? openBatch(row) : openDetail(row)">详情</t-button>
                <t-button v-if="activeView === 'tasks' && canCancelTask(row)" size="small" class="is-danger" variant="text" @click="cancel(row)">取消</t-button>
                <t-button v-if="activeView === 'tasks' && canRetryTask(row)" size="small" variant="text" @click="retry(row)">重试</t-button>
              </ResourceRowActions>
            </template>
          </t-table>
        </div>
        <div class="pagination-bar"><t-pagination :show-jumper="false" v-model:current="pagination.current" v-model:pageSize="pagination.pageSize" :total="total" :page-size-options="[10, 20, 50]" @current-change="onPageChange" @page-size-change="onPageSizeChange" /></div>
      </ResourceCard>

      </template>
      <ComposeRelatedDetail v-if="related.visible" v-model:visible="related.visible" :kind="related.kind" :entity-id="related.id" />
      <ComposeTaskBatchDetail v-if="batchVisible" v-model:visible="batchVisible" :paused="detailVisible" :batch-id="batchID" :can-retry="canRetry" @task="openDetail" @changed="load({quiet:true})" />
      <ResourceDetailPage v-if="detailVisible" title="任务详情" @back="closeDetail">
        <ComposeTaskDetailContent v-if="detail" :detail="detail" :templates="templates" :attempts="attempts" :attempts-error="attemptsError" @material="openRelated('material',$event)" @strategy="openRelated('strategy',$event)" @output="openRelated('output',$event)" @batch="openRelated('batch',$event)" />
        <template v-if="detail" #footer>
          <t-button v-if="canCancelTask(detail)" theme="danger" @click="cancel(detail)">取消任务</t-button>
          <t-button v-if="canRetryTask(detail)" theme="primary" @click="retry(detail)">重试</t-button>
        </template>
      </ResourceDetailPage>
      <ComposeTaskCreateDialog v-model:visible="createVisible" @created="onCreated" />
    </div>
  </t-loading>
</template>

<style scoped>


.compose-date-filter :deep(.t-date-range-picker) { min-width: 0; width: 100%; }
.compose-task-id { color: var(--wt-text-primary); font-weight: 400; font-variant-numeric: tabular-nums; }
.compose-task-name { display: block; overflow: hidden; color: var(--wt-text-primary); font-weight: 400; text-overflow: ellipsis; white-space: nowrap; }
/* 策略名长起来会把行撑成两行；与成片页同一处理：一行截断，全名挂在 title 上。 */
.compose-strategy-link { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.compose-list-limit { margin: 8px 0 0; color: var(--wt-text-secondary); font-size: 12px; }
.compose-task-subline{display:block;margin-top:4px;font-size:12px;color:var(--wt-text-tertiary);}
.compose-status-cell{display:flex;flex-direction:column;align-items:flex-start;gap:4px;min-width:0;}
.compose-status-inline{display:inline-flex;align-items:center;gap:8px;white-space:nowrap;}
.compose-task-duration{font-size:12px;color:var(--wt-text-tertiary);font-variant-numeric:tabular-nums;}
.compose-status-running{display:grid;gap:4px;min-width:0;}
.compose-status-running__head{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12px;}
.compose-status-running__stage{color:var(--wt-primary);}
.compose-status-running__pct{color:var(--wt-text-secondary);font-variant-numeric:tabular-nums;}
.compose-task-error{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:12px;color:var(--wt-danger);}
.compose-output-cell{display:flex;align-items:center;gap:8px;min-width:0;}
.compose-output-thumb{width:44px;height:26px;flex:none;border-radius:4px;object-fit:cover;border:1px solid var(--wt-border);background:var(--wt-color-bg-subtle);}
.compose-task-empty{color:var(--wt-text-tertiary);}
/* 失败态用 --wt-danger：它定义在入口加载的 design-token.css 里，
   且与紧邻「当前状态」的失败徽标（failed=danger）同色。 */
@media (max-width: 760px) { .compose-detail__grid { grid-template-columns: 1fr; } }
</style>
