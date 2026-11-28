<script setup>
import { computed, reactive, ref, watch } from 'vue'
import ResourceDescriptions from '../../../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceSection from '../../../../src/shared/ui/resource/ResourceSection.vue'
import ResourceDateTime from '../../../../src/shared/ui/resource/ResourceDateTime.vue'
import ResourceCard from '../../../../src/shared/ui/resource/ResourceCard.vue'
import OperationsFilters from './OperationsFilters.vue'
import OperationsTable from './OperationsTable.vue'
import ResourceRowActions from '../../../../src/shared/ui/resource/ResourceRowActions.vue'
import ResourceId from '../../../../src/shared/ui/resource/ResourceId.vue'
import ResourceAdvancedToggle from '../../../../src/shared/ui/resource/ResourceAdvancedToggle.vue'
import ResourceStatusBadge from '../../../../src/shared/ui/resource/ResourceStatusBadge.vue'
import ResourceOverlay from '../../../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourcePageHeader from '../../../../src/shared/ui/resource/ResourcePageHeader.vue'
import ResourceStatGrid from '../../../../src/shared/ui/resource/ResourceStatGrid.vue'
import { feedback } from '../../../../src/shared/ui/feedback/index.js'
import { operationURL } from '../routes.js'
import { platforms } from '../model.js'
import InteractionComposer from '../interaction/InteractionComposer.vue'
import ReplicationComposer from './ReplicationComposer.vue'
import { addExternalWork, dateText, interactionPlatforms, isOwnWork, matchesWorkRoute, observeWork, worksList } from './operationsModel.js'
import { metricValue, metricsForWork, workFormats } from './workMetrics.js'
import { useOperationsList } from './useOperationsList.js'
import './operations-ui.css'

const props = defineProps({ db: Object, actor: Object, route: Object, persist: Function, production: Object })
const emit = defineEmits(['navigate'])
const works = computed(() => worksList(props.db, props.actor))
const focus = ref(null), detailOpen = ref(false), addOpen = ref(false), interact = ref(false), replication = ref(false)
const focused = computed(() => works.value.find(work => work.id === focus.value))
const defaults = { search: '', platform: '', source: '', active: '', sort: 'id' }
const filtered = computed(() => works.value.filter(work => (!list.applied.search || `${work.title} ${work.author} ${work.platformId} ${work.recordId}`.toLowerCase().includes(list.applied.search.trim().toLowerCase())) &&
  (!list.applied.platform || work.platform === list.applied.platform) && (!list.applied.source || work.source === list.applied.source) && (!['active', 'inactive'].includes(list.applied.active) || work.active === (list.applied.active === 'active')))
  .sort((left, right) => list.applied.sort === 'growth' ? (right.growth ?? -Infinity) - (left.growth ?? -Infinity) || right.recordId - left.recordId : right.recordId - left.recordId))
const list = useOperationsList('works', defaults, () => filtered.value)
const { filters, page, pageSize, visible } = list
const advanced = ref(false)
const columns = [
  { colKey: 'id', title: '作品 ID', width: 110 },
  { colKey: 'title', title: '作品', width: 185 },
  { colKey: 'platform', title: '平台 / 来源', width: 108 },
  { colKey: 'metrics', title: '核心指标', width: 150 },
  { colKey: 'growth', title: '近 24 小时新增', width: 109 },
  { colKey: 'observation', title: '观察状态', width: 86 },
  { colKey: 'published', title: '实际发布时间', width: 135 },
  { colKey: 'actions', title: '操作', width: 190, fixed: 'right' },
]
const form = reactive({ url: '', title: '', author: '', publishedAt: '', format: 'video' })
const error = ref(''), busy = ref(false)
const observing = ref(false)
const options = values => values.map(value => ({ label: value, value }))
const growthText = value => value == null ? '—' : new Intl.NumberFormat('zh-CN', { signDisplay: 'exceptZero' }).format(value)
const metricFields = computed(() => metricsForWork(focused.value))
const performance = computed(() => metricFields.value.map(field => ({
  key: field.key, label: field.label, value: metricValue(focused.value?.latest?.[field.key]),
})))
function featuredMetrics(work) {
  const fields = metricsForWork(work)
  const primary = fields.find(field => ['views', 'reads', 'likes'].includes(field.key))
  return [primary, ...fields.filter(field => ['favorites', 'coins'].includes(field.key))].filter(Boolean)
}
function show(work, action) {
  focus.value = work.id
  if (action !== 'detail') detailOpen.value = false
  const overlay = { detail: detailOpen, interact, replication }[action]
  overlay.value = true
}
const linkedWork = computed(() => works.value.find(work => matchesWorkRoute(work, props.route.workId)))
watch([() => props.route.workId, () => linkedWork.value?.id], ([id], [previous] = []) => {
  if (linkedWork.value) show(linkedWork.value, 'detail')
  else if (id || previous) detailOpen.value = false
}, { immediate: true })
function openAdd() { Object.assign(form, { url: '', title: '', author: '', publishedAt: '', format: 'video' }); error.value = ''; addOpen.value = true }
function navigate(name, params) { list.remember(); emit('navigate', operationURL(name, params)) }
async function saveExternal() {
  if (busy.value) return
  error.value = ''; busy.value = true
  try {
    const { work, existing } = addExternalWork(props.db, form, props.actor)
    if (!existing && !await props.persist()) {
      props.db.operations.external = props.db.operations.external.filter(row => row.id !== work.id)
      throw Error('保存失败，当前输入已保留。')
    }
    addOpen.value = false
    if (existing) { feedback.toast.info('该作品已在列表中'); show(work, 'detail') }
    else { list.reset(); page.value = 1; feedback.toast.success('已添加外部作品'); show(work, 'detail') }
  } catch (reason) { error.value = reason.message } finally { busy.value = false }
}
async function observe(days) {
  if (observing.value) return
  const work = focused.value, observation = props.db.operations.observation
  const previous = observation[work.id] && { ...observation[work.id] }
  observing.value = true
  try {
    observeWork(props.db, work, days)
    if (await props.persist()) feedback.toast.success(days ? `已设置未来 ${days} 天观察` : '已停止观察')
    else if (previous) observation[work.id] = previous
    else delete observation[work.id]
  } finally { observing.value = false }
}
</script>

<template>
  <div class="breadcrumbs">作品管理 / 作品列表</div>
  <ResourcePageHeader title="作品列表"><template #actions><t-button v-if="actor.role !== '管理员'" @click="openAdd">添加外部作品</t-button></template></ResourcePageHeader>
  <t-alert v-if="route.workId && !linkedWork" theme="warning" message="关联作品不存在或当前身份暂无查看权限。" />
  <ResourceCard class="resource-list-panel ops-works-list">
    <OperationsFilters @apply="list.apply" @reset="list.reset">
      <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">综合搜索</span><t-input v-model="filters.search" aria-label="综合搜索" placeholder="标题 / 作者 / 作品 ID" clearable /></label>
      <label class="wt-filter-field"><span class="wt-filter-field__label">平台</span><t-select v-model="filters.platform" aria-label="平台" :options="options(platforms)" placeholder="全部" clearable /></label>
      <label class="wt-filter-field"><span class="wt-filter-field__label">来源</span><t-select v-model="filters.source" aria-label="来源" :options="[{ label: '本系统发布', value: 'internal' }, { label: '外部新增', value: 'external' }]" placeholder="全部" clearable /></label>
      <label class="wt-filter-field"><span class="wt-filter-field__label">观察状态</span><t-select v-model="filters.active" aria-label="观察状态" :options="[{ label: '观察中', value: 'active' }, { label: '未观察', value: 'inactive' }]" placeholder="全部" clearable /></label>
      <template #advanced>
        <ResourceAdvancedToggle v-model="advanced" controls="works-advanced-filters" :count="list.applied.sort === 'growth' ? 1 : 0" />
        <div v-show="advanced" id="works-advanced-filters" class="wt-advanced-filters">
          <label class="wt-filter-field"><span class="wt-filter-field__label">排序</span><t-select v-model="filters.sort" aria-label="排序" :options="[{ label: '作品 ID 倒序', value: 'id' }, { label: '近 24 小时新增播放', value: 'growth' }]" /></label>
        </div>
      </template>
    </OperationsFilters>
    <OperationsTable v-model:page="page" v-model:page-size="pageSize" :rows="visible" :columns="columns" :total="filtered.length" empty-title="没有符合条件的作品" empty-description="调整筛选条件后重新查询。">
      <template #id="{ row }"><ResourceId :value="row.recordId" label="作品 ID" /></template>
      <template #title="{ row }"><div class="ops-work-title"><img v-if="row.cover" :src="row.cover" alt="" class="ops-cover"/><div><span :title="row.title">{{ row.title }}</span><span class="ops-row-sub">{{ row.author || '作者待补充' }}</span></div></div></template>
      <template #platform="{ row }">{{ row.platform }}<span class="ops-row-sub">{{ isOwnWork(row) ? '本系统发布' : '外部新增' }}</span></template>
      <template #metrics="{ row }"><div class="ops-metric-summary"><span v-for="field in featuredMetrics(row)" :key="field.key">{{ field.short }} {{ metricValue(row.latest?.[field.key]) }}</span></div></template>
      <template #growth="{ row }">{{ growthText(row.growth) }}</template>
      <template #observation="{ row }"><ResourceStatusBadge :tone="row.active ? 'info' : 'neutral'" :label="row.observationState === '待确认发布时间' ? '待观察' : row.observationState" /></template>
      <template #published="{ row }">{{ dateText(row.publishedAt) }}</template>
      <template #actions="{ row }"><ResourceRowActions class="ops-work-actions">
        <t-button variant="text" :aria-label="`详情：${row.title}`" @click="show(row, 'detail')">详情</t-button>
        <t-button v-if="actor.role !== '管理员' && interactionPlatforms.includes(row.platform)" variant="text" @click="show(row, 'interact')">发起互动</t-button>
        <t-button v-if="actor.role !== '管理员'" class="is-primary" variant="text" @click="show(row, 'replication')">爆款复刻</t-button>
      </ResourceRowActions></template>
    </OperationsTable>
  </ResourceCard>
  <ResourceOverlay v-model:visible="addOpen" title="添加外部作品" :width="560" :busy="busy" form-actions>
    <form class="ops-fields" @submit.prevent="saveExternal">
      <label class="ops-wide">作品链接<t-input v-model="form.url" placeholder="粘贴 B站、百家号或小红书公开作品链接" /></label>
      <label class="ops-wide">作品标题<t-input v-model="form.title" /></label>
      <label>作者<t-input v-model="form.author" /></label><label>作品类型<t-select v-model="form.format" :options="workFormats" :popup-props="{ attach: 'body', zIndex: 5500 }" /></label>
      <label>实际发布时间（北京时间）<ResourceDateTime v-model:value="form.publishedAt" /><small class="ops-note">未知可留空，录入后可手动开始观察。</small></label>
      <t-alert v-if="error" class="ops-wide" theme="error" :message="error" />
    </form>
    <template #footer><t-button variant="outline" :disabled="busy" @click="addOpen = false">取消</t-button><t-button :loading="busy" @click="saveExternal">添加作品</t-button></template>
  </ResourceOverlay>
  <ResourceOverlay v-model:visible="detailOpen" title="作品详情" kind="drawer" :width="800" :footer="Boolean(focused && actor.role !== '管理员')">
    <div v-if="focused" class="ops-stack">
      <ResourceSection title="作品信息">
        <ResourceDescriptions><t-descriptions-item label="作品"><span>{{ focused.title }}</span></t-descriptions-item><t-descriptions-item label="作品 ID"><ResourceId :value="focused.recordId" label="作品 ID" /></t-descriptions-item><t-descriptions-item label="平台">{{ focused.platform }}</t-descriptions-item><t-descriptions-item label="平台作品编号">{{ focused.platformId }}</t-descriptions-item><t-descriptions-item label="作品类型">{{ workFormats.find(item => item.value === focused.format)?.label }}</t-descriptions-item><t-descriptions-item label="作者">{{ focused.author || '—' }}</t-descriptions-item><t-descriptions-item label="来源">{{ isOwnWork(focused) ? '本系统发布' : '外部新增' }}</t-descriptions-item><t-descriptions-item label="实际发布时间">{{ dateText(focused.publishedAt) }}</t-descriptions-item></ResourceDescriptions>
      </ResourceSection>
      <div class="ops-actions"><a v-if="!focused.demoLink" :href="focused.url" target="_blank" rel="noopener noreferrer">打开公开作品</a><span v-else class="ops-note">演示作品</span><t-button v-if="focused.taskId" variant="text" @click="navigate('tasks', { taskId: focused.taskId })">查看来源发布任务</t-button></div>
      <ResourceSection title="表现观察">
        <div class="ops-section-heading ops-observation-heading">
          <span>{{ focused.observationState }}<template v-if="focused.active || focused.observationState === '已到期'"> · 截至 {{ dateText(focused.observationUntil) }}</template></span>
          <div v-if="actor.role !== '管理员'" class="ops-actions">
            <t-button v-if="focused.active" variant="text" :disabled="observing" @click="observe(0)">停止观察</t-button>
            <t-button variant="outline" :disabled="observing" @click="observe(14)">观察 14 天</t-button>
            <t-button variant="outline" :disabled="observing" @click="observe(30)">观察 30 天</t-button>
          </div>
        </div>
        <ResourceStatGrid :items="performance" />
        <p v-if="metricFields.some(field => field.key === 'views')" class="ops-note">近 24 小时新增播放 {{ growthText(focused.growth) }}</p><p v-if="!focused.latest" class="ops-note">尚无采集记录。</p>
        <details v-else class="ops-history">
          <summary>采集记录（{{ focused.records.length }}） · 最近 {{ dateText(focused.latest.at) }}</summary>
          <ul><li v-for="snapshot in [...focused.records].reverse()" :key="snapshot.at">{{ dateText(snapshot.at) }}<template v-for="field in metricFields" :key="field.key"> · {{ field.short }} {{ metricValue(snapshot[field.key]) }}</template></li></ul>
        </details>
      </ResourceSection>
      <ResourceSection v-if="isOwnWork(focused)" title="评论">
        <div class="ops-section-heading">
          <span>评论总数 {{ focused.total }} · 未回复 {{ focused.unreplied }}</span>
          <t-button variant="text" @click="navigate('comments', { workId: focused.recordId, accountId: focused.accountId, replyStatus: focused.unreplied ? 'unreplied' : 'all' })">{{ focused.unreplied ? `查看 ${focused.unreplied} 条未回复` : '查看评论' }}</t-button>
        </div>
      </ResourceSection>
    </div>
    <template v-if="focused && actor.role !== '管理员'" #footer>
      <t-button v-if="interactionPlatforms.includes(focused.platform)" variant="outline" :disabled="observing" @click="show(focused, 'interact')">发起互动</t-button>
      <t-button :disabled="observing" @click="show(focused, 'replication')">爆款复刻</t-button>
    </template>
  </ResourceOverlay>
  <ReplicationComposer v-model:visible="replication" :work="focused" :db="db" :actor="actor" :production="production" :persist="persist" @created="navigate('replications', { replicationId: $event.id })" />
  <InteractionComposer v-model:visible="interact" :work-ids="[focus]" :works="works" :db="db" :actor="actor" :persist="persist" @created="navigate('interaction-tasks', $event.length === 1 ? { interactionTaskId: $event[0].id } : {})" />
</template>
