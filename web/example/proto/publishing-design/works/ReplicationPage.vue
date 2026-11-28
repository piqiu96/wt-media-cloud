<script setup>
import { computed, ref, watch } from 'vue'
import ResourceDescriptions from '../../../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceSection from '../../../../src/shared/ui/resource/ResourceSection.vue'
import ResourceDetailPage from '../../../../src/shared/ui/resource/ResourceDetailPage.vue'
import ResourceStatusBadge from '../../../../src/shared/ui/resource/ResourceStatusBadge.vue'
import ResourceEmptyState from '../../../../src/shared/ui/resource/ResourceEmptyState.vue'
import ResourceCard from '../../../../src/shared/ui/resource/ResourceCard.vue'
import OperationsFilters from './OperationsFilters.vue'
import OperationsTable from './OperationsTable.vue'
import ResourceRowActions from '../../../../src/shared/ui/resource/ResourceRowActions.vue'
import ResourceId from '../../../../src/shared/ui/resource/ResourceId.vue'
import ResourceNameLink from '../../../../src/shared/ui/resource/ResourceNameLink.vue'
import ResourceOverlay from '../../../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourcePageHeader from '../../../../src/shared/ui/resource/ResourcePageHeader.vue'
import MediaPreview from '../../../../src/shared/ui/media/MediaPreview.vue'
import { feedback } from '../../../../src/shared/ui/feedback/index.js'
import { operationURL } from '../routes.js'
import { executionPreview, rowsFor, trustedPublicTask } from '../batchLifecycle.js'
import { approvalIssue } from '../batchContentActions.js'
import { uidOf } from '../batchExecutionSettings.js'
import { taskTitle } from '../taskExperience.js'
import { accountName, approveReduced, canEditTask, canSeeTask, captureMaterial, dateText, interactionState, isOwnWork, releaseReplication, replicationState, setReplicationAccounts, simulatePublicResult, statusTone, synthesize, worksList } from './operationsModel.js'
import { replicationAccounts } from './replicationAccounts.js'
import { useOperationsList } from './useOperationsList.js'

const props = defineProps({ db: Object, actor: Object, route: Object, persist: Function, production: Object })
const emit = defineEmits(['navigate'])
const detail = computed(() => Boolean(props.route.replicationId || props.route.invalidDetail))
const task = computed(() => props.db.operations.replications.find(item => item.id === props.route.replicationId && canSeeTask(item, props.actor)))
const state = computed(() => task.value && replicationState(props.db, task.value))
const editable = computed(() => canEditTask(task.value, props.actor))
const batch = computed(() => props.db.batches.find(row => row.id === task.value?.batchId))
const publications = computed(() => batch.value ? rowsFor(props.db, batch.value) : [])
const publicCount = computed(() => publications.value.filter(row => trustedPublicTask(props.db, row)).length)
const interactions = computed(() => task.value ? props.db.operations.interactions.filter(item => item.replicationId === task.value.id) : [])
const assets = computed(() => (task.value?.outputIds || []).map(id => props.db.assets.find(asset => asset.id === id)).filter(Boolean))
const reference = computed(() => task.value && worksList(props.db, props.actor).find(work => work.id === task.value.workId))
const allocations = computed(() => batch.value?.candidates?.map(row => row.accountId) ||
  task.value?.publishAccountIds?.slice(0, task.value.approvedQuantity || task.value.quantity) ||
  [task.value?.accountId].filter(Boolean))
const canAdjustAccounts = computed(() => editable.value && !batch.value?.firstStartedAt && batch.value?.control !== '已取消')
const review = computed(() => batch.value && !batch.value.firstStartedAt ? executionPreview(props.db, batch.value) : [])
const readyCount = computed(() => review.value.filter(item => !item.errors.length).length)
const accountOpen = ref(false), accountIds = ref([])
const accountQuantity = computed(() => batch.value?.candidates?.length || task.value?.approvedQuantity || task.value?.quantity)
const accountOptions = computed(() => {
  if (!task.value) return []
  const work = reference.value
  const referenceAccountId = work && isOwnWork(work) && work.platform === task.value.platform ? work.accountId : task.value.referenceAccountId
  const accounts = replicationAccounts(props.db, { ...task.value, referenceAccountId })
    .filter(account => !task.value.after?.accountIds.includes(account.id))
  return [...new Map(accounts.map(account => [uidOf(account), { label: account.name, value: account.id }])).values()]
})
const preview = ref(null), previewOpen = ref(false)
function previewAsset(asset) { preview.value = asset; previewOpen.value = true }
const filtered = computed(() => props.db.operations.replications.filter(item => canSeeTask(item, props.actor) &&
  (!list.applied.search || `${item.id} ${item.name} ${item.workTitle}`.includes(list.applied.search.trim())) &&
  (!list.applied.status || replicationState(props.db, item) === list.applied.status)).sort((a, b) => b.id - a.id))
const statuses = ['待抓取', '素材待处理', '待合成', '合成待处理', '待预览', '待发布配置', '发布中', '互动中', '互动待处理', '已完成', '部分完成']
const list = useOperationsList('replications', { search: '', status: '' }, () => filtered.value, () => !detail.value)
const { filters, page, pageSize, visible } = list
const columns = [
  { colKey: 'id', title: '任务 ID', width: 128 },
  { colKey: 'name', title: '任务名称', width: 220 },
  { colKey: 'platform', title: '发布平台', width: 105 },
  { colKey: 'workTitle', title: '参考作品', width: 220 },
  { colKey: 'outputs', title: '成片数', width: 105 },
  { colKey: 'stage', title: '任务状态', width: 125 },
  { colKey: 'created', title: '创建时间', width: 155 },
  { colKey: 'actions', title: '操作', width: 82, fixed: 'right' },
]
const materialOpen = ref(false), fileInput = ref(null), localFile = ref(null), assetId = ref(null), error = ref(''), busy = ref(false)
const needsSave = ref(false)
watch(() => task.value?.id, () => {
  error.value = ''
  needsSave.value = false
  materialOpen.value = false
  previewOpen.value = false
  accountOpen.value = false
})
const library = computed(() => (props.production?.replicationMaterials() || []).map(material => ({ label: material.title, value: material.id })))
function go(name, options, action) { if (!detail.value) list.remember(); emit('navigate', operationURL(name, options), action) }
function openAccounts() {
  const eligible = new Set(accountOptions.value.map(account => account.value))
  accountIds.value = [...new Set(allocations.value.filter(id => eligible.has(id)))].slice(0, accountQuantity.value)
  error.value = ''
  accountOpen.value = true
}
async function saveAccounts() {
  if (await apply(() => setReplicationAccounts(props.db, task.value, accountIds.value, props.actor, reference.value))) accountOpen.value = false
}
const openBatch = action => go('batches', { batchId: batch.value.id, fromReplicationId: task.value.id }, action)
const back = () => { go('replications'); list.restore() }
async function apply(change) {
  if (busy.value || !editable.value || (needsSave.value && change)) return false
  error.value = ''; busy.value = true
  try {
    change?.()
    needsSave.value = !await props.persist()
    if (!needsSave.value) return true
    error.value = '当前进度尚未保存。请重试保存。'
    return false
  }
  catch (reason) { error.value = reason.message; return false }
  finally { busy.value = false }
}
async function retrySave() {
  if (await apply()) {
    materialOpen.value = false
    accountOpen.value = false
  }
}
const grab = (result) => apply(() => captureMaterial(task.value, result ? { type: '链接抓取（演示）', name: task.value.workTitle } : null))
function openMaterial() { assetId.value = null; localFile.value = null; error.value = ''; materialOpen.value = true }
function chooseLibrary(id) {
  assetId.value = id
  if (!id) return
  localFile.value = null
  if (fileInput.value) fileInput.value.value = ''
}
function chooseFile(event) {
  localFile.value = event.target.files[0] || null
  if (localFile.value) assetId.value = null
}
async function replaceMaterial() {
  const asset = library.value.find(item => item.value === assetId.value)
  if (!asset && !localFile.value) { error.value = '请选择素材或本地视频。'; return }
  if (await apply(() => captureMaterial(task.value, asset ? { type: '素材库', name: asset.label, materialId: asset.value } : { type: '本地视频（演示）', name: localFile.value.name }))) materialOpen.value = false
}
const remaining = computed(() => task.value ? task.value.quantity - task.value.outputIds.length : 0)
const nextStep = computed(() => ({
  待抓取: '先取得参考作品的源素材，再开始合成。',
  素材待处理: '可以重试抓取，或选择素材库、本地视频继续。',
  待合成: '素材已就绪，可以按合成策略生成成片。',
  合成待处理: `还缺 ${remaining.value} 条成片。已完成的成片会保留。`,
  待预览: '逐条核对成片后，再交给发布批次。',
  成片就绪: '确认发布账号后，可以保存复刻发布候选。',
  待发布配置: '逐条核对发布内容，全部确认后可以启动批次。',
  发布中: '在关联批次核对审核、失败及待确认的发布结果。',
  互动待处理: '部分作品的互动任务待生成，请核对预设账号。',
  互动中: '前往关联互动任务查看或恢复未完成的动作。',
})[state.value])
const compose = count => apply(() => {
  synthesize(props.db, task.value, count)
  if (task.value.status === '成片就绪') releaseReplication(props.db, task.value, props.actor)
})
async function reduce() {
  if (!await feedback.confirmWarning({ title: '确认降量发布', message: `原定 ${task.value.quantity} 条，使用已完成的 ${assets.value.length} 条进入发布。`, confirmText: `确认使用 ${assets.value.length} 条` })) return
  await apply(() => approveReduced(props.db, task.value, props.actor))
}
</script>

<template>
  <div class="breadcrumbs">作品管理 / 复刻任务<span v-if="detail"> / 详情</span></div>
  <template v-if="!detail">
    <ResourcePageHeader title="复刻任务" />
    <ResourceCard class="resource-list-panel">
      <OperationsFilters @apply="list.apply" @reset="list.reset">
      <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">综合搜索</span><t-input v-model="filters.search" aria-label="综合搜索" placeholder="任务名称 / 参考作品 / ID" clearable /></label>
      <label class="wt-filter-field"><span class="wt-filter-field__label">任务状态</span><t-select v-model="filters.status" aria-label="任务状态" :options="statuses.map(value => ({ label: value, value }))" placeholder="全部" clearable /></label>
    </OperationsFilters>
    <OperationsTable v-model:page="page" v-model:page-size="pageSize" :rows="visible" :columns="columns" :total="filtered.length" empty-title="没有符合条件的复刻任务" empty-description="从作品列表选择作品，发起爆款复刻。">
      <template #id="{ row }"><ResourceId :value="row.id" label="任务 ID" /></template>
      <template #outputs="{ row }">{{ row.outputIds.length }} / {{ row.quantity }}</template>
      <template #stage="{ row }"><ResourceStatusBadge :label="replicationState(db, row)" :tone="statusTone(replicationState(db, row))" /></template>
      <template #created="{ row }">{{ dateText(row.createdAt) }}</template>
      <template #actions="{ row }"><ResourceRowActions><t-button variant="text" @click="go('replications', { replicationId: row.id })">详情</t-button></ResourceRowActions></template>
    </OperationsTable>
  </ResourceCard>
  </template>
  <ResourceDetailPage v-else title="复刻任务详情" back-label="返回复刻任务列表" :busy="busy" @back="back">
    <template v-if="task">
      <t-alert v-if="error && !materialOpen && !accountOpen" theme="error" :message="error" />
      <ResourceCard class="detail-card"><ResourceSection title="任务信息">
        <ResourceDescriptions><t-descriptions-item label="任务名称">{{ task.name }}</t-descriptions-item><t-descriptions-item label="任务ID"><ResourceId :value="task.id" label="任务 ID" /></t-descriptions-item><t-descriptions-item label="任务状态"><ResourceStatusBadge :label="state" :tone="statusTone(state)" /></t-descriptions-item><t-descriptions-item label="创建时间">{{ dateText(task.createdAt) }}</t-descriptions-item><t-descriptions-item label="合成策略">{{ task.strategy }}</t-descriptions-item><t-descriptions-item label="发布范围">{{ task.platform }} · {{ task.category }}</t-descriptions-item><t-descriptions-item label="参考作品"><ResourceNameLink v-if="reference" @click="go('works', { workId: reference.recordId })">{{ task.workTitle }}</ResourceNameLink><span v-else>{{ task.workTitle }}</span></t-descriptions-item></ResourceDescriptions>
        <div class="ops-summary"><span>原定 {{ task.quantity }} 条</span><span>已合成 {{ assets.length }} 条</span><span>确认发布 {{ task.approvedQuantity ?? '—' }} 条</span><span>已核实公开 {{ publicCount }} 条</span></div>
        <p v-if="nextStep" class="ops-note">{{ nextStep }}</p>
      </ResourceSection></ResourceCard>
      <ResourceCard class="detail-card"><ResourceSection title="抓取与合成">
        <p>实际使用素材 · {{ task.material ? `${task.material.name}（${task.material.type}）` : '待取得' }}</p>
        <div v-if="assets.length" class="ops-asset-grid">
          <button v-for="asset in assets" :key="asset.id" type="button" class="ops-asset" :aria-label="`预览成片：${asset.title}`" @click="previewAsset(asset)">
            <img :src="asset.cover" alt="" />
            <strong>{{ asset.title }}</strong><span>{{ asset.duration }}</span>
          </button>
        </div>
      </ResourceSection></ResourceCard>
      <ResourceCard class="detail-card"><ResourceSection title="发布批次">
        <p v-if="!batch" class="ops-note">成片齐备或人工确认降量后，交给同一个 {{ task.platform }} 批次。</p>
        <div class="ops-section-heading">
          <span>发布账号 {{ new Set(allocations).size }} 个</span>
          <t-button v-if="canAdjustAccounts" variant="text" :disabled="busy || needsSave" @click="openAccounts">调整发布账号</t-button>
        </div>
        <t-alert v-if="canAdjustAccounts && !task.publishAccountIds" theme="warning" message="旧任务需要重新确认每条成片的独立发布账号。" />
        <ul v-if="!review.length && !publications.length" class="ops-account-list">
          <li v-for="(id, index) in allocations" :key="index">第 {{ index + 1 }} 条 · {{ accountName(db, id) }}</li>
        </ul>
        <div v-if="batch" class="ops-actions">
          <ResourceNameLink @click="openBatch()">查看发布批次 {{ batch.id }}</ResourceNameLink>
        </div>
        <template v-if="review.length">
          <p class="ops-note">已就绪 {{ readyCount }} / {{ review.length }} 条</p>
          <div v-for="{ task: row, errors } in review" :key="row.key" class="ops-section-heading ops-comment">
            <div class="ops-work-title">
              <img v-if="row.cover" :src="row.cover" alt="" class="ops-cover" />
              <div>
                <strong>{{ (row.platform === '百家号' ? row.description : row.title) || '发布标题待填写' }}</strong>
                <span class="ops-row-sub">{{ accountName(db, row.accountId) }} · V-{{ row.assetId }}</span>
                <span v-if="errors.length" class="ops-row-sub">{{ errors[0] }}</span>
              </div>
            </div>
            <ResourceStatusBadge :label="errors.length ? errors.every(error => error === approvalIssue) ? '待确认' : '待完善' : '已就绪'" :tone="errors.length ? 'warning' : 'success'" />
          </div>
        </template>
        <div v-for="row in publications" :key="row.id" class="ops-section-heading ops-comment">
          <div class="ops-actions"><span>{{ taskTitle(row) }}</span><span class="ops-row-sub">{{ accountName(db, row.accountId) }}</span><ResourceStatusBadge :label="row.status" :tone="statusTone(row.status)" /></div>
          <ResourceRowActions>
            <t-button v-if="trustedPublicTask(db, row)" variant="text" @click="go('works', { workId: row.workId })">查看公开作品</t-button>
            <t-button v-else-if="editable && (['执行中', '平台审核中'].includes(row.status) || (row.status === '排队中' && batch.executionGroup?.taskIds.includes(row.id)))" variant="text" :disabled="busy" @click="apply(() => simulatePublicResult(db, batch, row, actor))">演示核实公开</t-button>
          </ResourceRowActions>
        </div>
      </ResourceSection></ResourceCard>
      <ResourceCard v-if="task.after" class="detail-card"><ResourceSection title="发布后互动">
        <p v-if="!interactions.length" class="ops-note">每条作品核实公开后，按配置分别生成互动任务。</p>
        <t-alert v-if="publicCount > interactions.length" theme="warning" message="部分公开作品的互动账号当前不可用，恢复账号后再处理。" />
        <div v-for="item in interactions" :key="item.id" class="ops-section-heading ops-comment"><ResourceNameLink @click="go('interaction-tasks', { interactionTaskId: item.id, fromReplicationId: task.id })">{{ item.title }}</ResourceNameLink><ResourceStatusBadge :label="interactionState(item)" :tone="statusTone(interactionState(item))" /></div>
      </ResourceSection></ResourceCard>
      <ResourceCard v-if="task.history.length" class="detail-card"><ResourceSection title="流程记录"><ul><li v-for="(event, index) in task.history" :key="index">{{ dateText(event.time) }} · {{ event.text }}</li></ul></ResourceSection></ResourceCard>
    </template>
    <ResourceCard v-else class="detail-card"><ResourceEmptyState title="复刻任务不可查看" description="记录不存在或当前身份暂无权限。" /></ResourceCard>
    <template v-if="task && editable" #footer>
      <t-button v-if="needsSave" :loading="busy" @click="retrySave">重试保存</t-button>
      <template v-else>
      <template v-if="['待抓取', '素材待处理'].includes(task.status)">
        <t-button v-if="task.status === '待抓取'" variant="outline" theme="default" :disabled="busy" @click="grab(false)">演示抓取失败</t-button>
        <t-button v-else variant="outline" theme="default" :disabled="busy" @click="openMaterial">人工补素材</t-button>
        <t-button :loading="busy" @click="grab(true)">{{ task.status === '待抓取' ? '演示抓取成功' : '重试抓取（演示）' }}</t-button>
      </template>
      <template v-if="['待合成', '合成待处理'].includes(task.status)">
        <t-button v-if="task.status === '待合成' && remaining > 1" variant="outline" theme="default" :disabled="busy" @click="compose(remaining - 1)">演示一条合成失败</t-button>
        <t-button v-if="task.status === '待合成' && remaining === 1" variant="outline" theme="default" :disabled="busy" @click="compose(0)">演示合成失败</t-button>
        <t-button v-if="task.status === '合成待处理' && assets.length" variant="outline" theme="default" :disabled="busy" @click="reduce">确认降量发布</t-button>
        <t-button :loading="busy" @click="compose(remaining)">{{ task.status === '待合成' ? '演示全部合成' : '重试失败项（演示）' }}</t-button>
      </template>
      <t-button v-if="['待预览', '成片就绪'].includes(task.status)" :loading="busy" :disabled="!task.publishAccountIds" @click="apply(() => releaseReplication(db, task, actor))">{{ task.status === '待预览' ? '确认成片并交给发布批次' : '保存发布候选' }}</t-button>
      <t-button v-if="review.length && canAdjustAccounts && task.publishAccountIds" :disabled="busy" @click="openBatch('configure')">核对发布内容</t-button>
      </template>
    </template>
  </ResourceDetailPage>
  <ResourceOverlay v-model:visible="accountOpen" title="调整复刻发布账号" :width="640" :busy="busy" form-actions>
    <div class="ops-stack">
      <p class="ops-note">按成片顺序选择 {{ accountQuantity }} 个不同账号。调整已有候选的账号后，对应内容需要重新确认。</p>
      <label class="ops-field">发布账号<t-select v-model="accountIds" multiple filterable :max="accountQuantity" :options="accountOptions" :popup-props="{ attach: 'body', zIndex: 5500 }" /></label>
      <t-alert v-if="error" theme="error" :message="error" />
    </div>
    <template #footer><t-button variant="outline" :disabled="busy" @click="accountOpen = false">关闭</t-button><t-button v-if="needsSave" :loading="busy" @click="retrySave">重试保存</t-button><t-button v-else :loading="busy" @click="saveAccounts">保存账号</t-button></template>
  </ResourceOverlay>
  <ResourceOverlay v-model:visible="materialOpen" title="人工补素材" :width="640" :busy="busy" form-actions>
    <div class="ops-fields"><label class="ops-wide">素材库<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" :value="assetId" :options="library" filterable clearable @change="chooseLibrary" /></label><label class="ops-wide">或选本地视频<input ref="fileInput" type="file" accept="video/*" @change="chooseFile" /></label><t-alert v-if="error" class="ops-wide" theme="error" :message="error" /></div>
    <template #footer><t-button variant="outline" :disabled="busy" @click="materialOpen = false">关闭</t-button><t-button v-if="needsSave" :loading="busy" @click="retrySave">重试保存</t-button><t-button v-else :loading="busy" @click="replaceMaterial">确认素材并继续</t-button></template>
  </ResourceOverlay>
  <MediaPreview v-model:visible="previewOpen" title="复刻成片预览" :images="preview?.cover ? [{ src: preview.cover, label: '成片封面' }] : []">
    <template v-if="preview" #details>
      <div class="ops-stack">
        <strong>{{ preview.title }}</strong>
        <ResourceDescriptions><t-descriptions-item label="成片 ID">{{ preview.id }}</t-descriptions-item><t-descriptions-item label="时长">{{ preview.duration }}</t-descriptions-item><t-descriptions-item label="类目">{{ preview.category }}</t-descriptions-item></ResourceDescriptions>
        <video v-if="preview.videoUrl" :src="preview.videoUrl" controls preload="metadata" />
        <p v-else class="ops-note">此演示成片可核对封面和成片信息，暂无可播放的视频。</p>
      </div>
    </template>
  </MediaPreview>
</template>
