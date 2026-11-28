<script setup>
import { computed, ref } from 'vue'
import ResourceDescriptions from '../../../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceSection from '../../../../src/shared/ui/resource/ResourceSection.vue'
import ResourceDetailPage from '../../../../src/shared/ui/resource/ResourceDetailPage.vue'
import ResourceStatusBadge from '../../../../src/shared/ui/resource/ResourceStatusBadge.vue'
import ResourceEmptyState from '../../../../src/shared/ui/resource/ResourceEmptyState.vue'
import ResourceCard from '../../../../src/shared/ui/resource/ResourceCard.vue'
import OperationsFilters from '../works/OperationsFilters.vue'
import OperationsTable from '../works/OperationsTable.vue'
import ResourceRowActions from '../../../../src/shared/ui/resource/ResourceRowActions.vue'
import ResourceId from '../../../../src/shared/ui/resource/ResourceId.vue'
import ResourcePageHeader from '../../../../src/shared/ui/resource/ResourcePageHeader.vue'
import ResourceNameLink from '../../../../src/shared/ui/resource/ResourceNameLink.vue'
import ResourceOverlay from '../../../../src/shared/ui/resource/ResourceOverlay.vue'
import { operationURL } from '../routes.js'
import { accountName, canEditTask, canSeeTask, dateText, interactionState, statusTone, worksList } from '../works/operationsModel.js'
import { useOperationsList } from '../works/useOperationsList.js'
import InteractionComposer from './InteractionComposer.vue'

const props = defineProps({ db: Object, actor: Object, route: Object, persist: Function })
const emit = defineEmits(['navigate'])
const detail = computed(() => Boolean(props.route.interactionTaskId || props.route.invalidDetail))
const task = computed(() => props.db.operations.interactions.find(item => item.id === props.route.interactionTaskId && canSeeTask(item, props.actor)))
const edit = computed(() => canEditTask(task.value, props.actor))
const works = computed(() => worksList(props.db, props.actor))
const target = computed(() => works.value.find(work => work.id === task.value?.workId))
const statuses = ['待执行', '部分完成', '需处理', '已完成', '已暂停']
const filtered = computed(() => props.db.operations.interactions.filter(item => canSeeTask(item, props.actor) &&
  (!list.applied.search || `${item.id} ${item.title}`.includes(list.applied.search.trim())) && (!list.applied.status || interactionState(item) === list.applied.status)).sort((a, b) => b.id - a.id))
const list = useOperationsList('interaction-tasks', { search: '', status: '' }, () => filtered.value, () => !detail.value)
const { filters, page, pageSize, visible } = list
const columns = [
  { colKey: 'id', title: '任务 ID', width: 128 },
  { colKey: 'title', title: '目标作品', width: 240 },
  { colKey: 'platform', title: '平台', width: 93 },
  { colKey: 'source', title: '任务来源', width: 115 },
  { colKey: 'accounts', title: '参与账号', width: 100 },
  { colKey: 'result', title: '动作结果', width: 115 },
  { colKey: 'stage', title: '任务状态', width: 115 },
  { colKey: 'created', title: '创建时间', width: 155 },
  { colKey: 'actions', title: '操作', width: 82, fixed: 'right' },
]
const resultColumns = [
  { colKey: 'account', title: '账号', width: 136 }, { colKey: 'action', title: '动作', width: 70 },
  { colKey: 'message', title: '评论文案', width: 165 }, { colKey: 'state', title: '结果', width: 160 },
  { colKey: 'actions', title: '操作', width: 192, fixed: 'right' },
]
const demoResults = [
  { content: '演示成功', value: '成功' },
  { content: '演示失败', value: '失败' },
  { content: '演示结果待核对', value: '待核对' },
]
const composer = ref(false), busy = ref(false)
const historyOpen = ref(false), checkOpen = ref(false), activeResult = ref(null), checkResult = ref('待核对')
const success = item => item.results.filter(result => result.state === '成功').length
const summary = computed(() => task.value ? ['待执行', '成功', '失败', '待核对'].map(state => ({
  state, count: task.value.results.filter(row => row.state === state).length,
})) : [])
const count = item => new Set(item.results.map(result => result.accountId)).size
function go(name, params) { if (!detail.value) list.remember(); emit('navigate', operationURL(name, params)) }
function back() { go('interaction-tasks'); list.restore() }
async function mutate(change, undo) {
  if (!edit.value || busy.value) return false
  busy.value = true
  try {
    change()
    if (await props.persist()) return true
    undo()
    return false
  } finally { busy.value = false }
}
const failureReason = row => row.action === '评论' ? '未能提交评论（演示回执）' : '动作提交失败（演示回执）'
function result(row, state, source) {
  if (task.value.paused) return false
  const before = { ...row }
  const at = new Date().toISOString()
  const reason = state === '待核对' ? '提交后尚未取得可确认的结果' : state === '失败' ? failureReason(row) : ''
  const attempt = (row.attempt || 1) + Number(state === '待执行')
  const note = source === '重新检查' && state === '失败' ? '检查未发现已完成的动作' : reason
  const previous = row.history || (row.updatedAt ? [{ at: row.updatedAt, state: row.state, source: '原演示记录', attempt: row.attempt || 1 }] : [])
  return mutate(() => {
    Object.assign(row, { state, reason: note, updatedAt: at, attempt, history: [...previous, { at, state, reason: note, source, attempt }] })
  }, () => {
    for (const key of ['state', 'reason', 'updatedAt', 'attempt', 'history']) {
      if (key in before) row[key] = before[key]
      else delete row[key]
    }
  })
}
function pause() {
  const item = task.value, before = item.paused
  return mutate(() => { item.paused = !before }, () => { item.paused = before })
}
function openCheck(row) {
  activeResult.value = row
  checkResult.value = '待核对'
  checkOpen.value = true
}
async function runCheck() {
  const row = activeResult.value
  if (row?.state === '待核对' && await result(row, checkResult.value, '重新检查')) checkOpen.value = false
}
function openHistory(row) {
  activeResult.value = row
  historyOpen.value = true
}
const events = computed(() => {
  const row = activeResult.value
  return row?.history || (row?.updatedAt ? [{ at: row.updatedAt, state: row.state, source: '原演示记录', attempt: 1 }] : [])
})
</script>

<template>
  <div class="breadcrumbs">互动管理 / 互动任务<span v-if="detail"> / 详情</span></div>
  <template v-if="!detail">
    <ResourcePageHeader title="互动任务"><template #actions><t-button v-if="actor.role !== '管理员'" @click="composer = true">发起互动</t-button></template></ResourcePageHeader>
    <ResourceCard class="resource-list-panel"><OperationsFilters @apply="list.apply" @reset="list.reset">
      <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">综合搜索</span><t-input v-model="filters.search" aria-label="综合搜索" placeholder="作品标题 / 互动任务 ID" clearable /></label>
      <label class="wt-filter-field"><span class="wt-filter-field__label">任务状态</span><t-select v-model="filters.status" aria-label="任务状态" :options="statuses.map(value => ({ label: value, value }))" placeholder="全部" clearable /></label>
    </OperationsFilters>
    <OperationsTable v-model:page="page" v-model:page-size="pageSize" :rows="visible" :columns="columns" :total="filtered.length" empty-title="没有符合条件的互动任务" empty-description="调整筛选条件，或发起互动。">
      <template #id="{ row }"><ResourceId :value="row.id" label="任务 ID" /></template>
      <template #accounts="{ row }">{{ count(row) }}</template>
      <template #result="{ row }">{{ success(row) }} / {{ row.results.length }} 成功</template>
      <template #stage="{ row }"><ResourceStatusBadge :label="interactionState(row)" :tone="statusTone(interactionState(row))" /></template>
      <template #created="{ row }">{{ dateText(row.createdAt) }}</template>
      <template #actions="{ row }"><ResourceRowActions><t-button variant="text" @click="go('interaction-tasks', { interactionTaskId: row.id })">详情</t-button></ResourceRowActions></template>
    </OperationsTable>
  </ResourceCard>
  </template>
  <ResourceDetailPage v-else title="互动任务详情" back-label="返回互动任务列表" :busy="busy" @back="back">
    <template v-if="task">
      <ResourceCard class="detail-card"><ResourceSection title="任务信息">
        <ResourceDescriptions><t-descriptions-item label="目标作品"><ResourceNameLink v-if="target" @click="go('works', { workId: target.recordId })">{{ task.title }}</ResourceNameLink><span v-else>{{ task.title }}</span></t-descriptions-item><t-descriptions-item label="任务ID"><ResourceId :value="task.id" label="任务 ID" /></t-descriptions-item><t-descriptions-item label="任务状态"><ResourceStatusBadge :label="interactionState(task)" :tone="statusTone(interactionState(task))" /></t-descriptions-item><t-descriptions-item label="创建时间">{{ dateText(task.createdAt) }}</t-descriptions-item><t-descriptions-item label="平台">{{ task.platform }}</t-descriptions-item><t-descriptions-item label="来源">{{ task.source }}</t-descriptions-item></ResourceDescriptions>
        <t-button v-if="task.replicationId" variant="text" @click="go('replications', { replicationId: task.replicationId })">返回关联复刻任务</t-button>
      </ResourceSection></ResourceCard>
      <ResourceCard class="detail-card"><ResourceSection title="账号与动作结果">
        <div class="ops-summary"><span v-for="item in summary" :key="item.state">{{ item.state }} {{ item.count }}</span></div>
        <t-table class="resource-data-table" row-key="resultKey" :columns="resultColumns" :data="task.results.map(row => ({ resultKey: `${row.accountId}-${row.action}`, row }))" hover>
          <template #account="{ row: { row } }">{{ accountName(db, row.accountId) }}</template>
          <template #action="{ row: { row } }">{{ row.action }}</template>
          <template #message="{ row: { row } }">{{ row.message || '—' }}</template>
          <template #state="{ row: { row } }">
            <ResourceStatusBadge :label="row.state" :tone="statusTone(row.state)" />
            <span v-if="row.reason" class="ops-row-sub">{{ row.reason }}</span>
          </template>
          <template #actions="{ row: { row } }">
            <ResourceRowActions>
              <template v-if="edit && !task.paused">
                <t-dropdown v-if="row.state === '待执行'" trigger="click" :options="demoResults" @click="({ value }) => result(row, value, '演示回执')">
                  <t-button size="small" variant="text" :disabled="busy">演示执行结果</t-button>
                </t-dropdown>
                <t-button v-if="row.state === '失败'" size="small" variant="text" :disabled="busy" @click="result(row, '待执行', '重试该动作')">重试该动作</t-button>
                <t-button v-if="row.state === '待核对'" size="small" variant="text" :disabled="busy" @click="openCheck(row)">重新检查</t-button>
              </template>
              <t-button v-if="row.updatedAt" size="small" variant="text" @click="openHistory(row)">执行记录</t-button>
            </ResourceRowActions>
          </template>
        </t-table>
      </ResourceSection></ResourceCard>
    </template>
    <ResourceCard v-else class="detail-card"><ResourceEmptyState title="互动任务不可查看" description="记录不存在或当前身份暂无权限。" /></ResourceCard>
    <template v-if="edit && interactionState(task) !== '已完成'" #footer><t-button :loading="busy" @click="pause">{{ task.paused ? '继续互动' : '暂停互动' }}</t-button></template>
  </ResourceDetailPage>
  <ResourceOverlay v-model:visible="historyOpen" title="动作执行记录" :width="560" :footer="false">
    <div v-if="activeResult" class="ops-stack">
      <strong>{{ accountName(db, activeResult.accountId) }} · {{ activeResult.action }}</strong>
      <ol class="ops-event-list">
        <li v-for="(event, index) in events" :key="index">
          <div class="ops-section-heading"><span>第 {{ event.attempt }} 次 · {{ event.source }}</span><ResourceStatusBadge :label="event.state" :tone="statusTone(event.state)" /></div>
          <span class="ops-row-sub">{{ dateText(event.at) }}</span>
          <p v-if="event.reason">{{ event.reason }}</p>
        </li>
      </ol>
    </div>
  </ResourceOverlay>
  <ResourceOverlay v-model:visible="checkOpen" title="重新检查动作结果" :width="560" :busy="busy" form-actions>
    <div v-if="activeResult" class="ops-stack">
      <strong>{{ accountName(db, activeResult.accountId) }} · {{ activeResult.action }}</strong>
      <p class="ops-note">检查先前提交的结果。请选择本次检查的演示回执。</p>
      <t-radio-group v-model="checkResult">
        <t-radio value="待核对">仍待核对</t-radio>
        <t-radio value="成功">查到已完成</t-radio>
        <t-radio value="失败">查到未完成</t-radio>
      </t-radio-group>
    </div>
    <template #footer><t-button variant="outline" :disabled="busy" @click="checkOpen = false">取消</t-button><t-button :loading="busy" @click="runCheck">运行演示检查</t-button></template>
  </ResourceOverlay>
  <InteractionComposer v-model:visible="composer" :works="works" :db="db" :actor="actor" :persist="persist" @created="list.reset(); page = 1" />
</template>
