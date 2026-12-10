<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createDiscoveryClient } from '../../shared/api/discovery.js'
import { createWorkClient } from '../../shared/api/work.js'
import { ACCOUNT_PLATFORM_OPTIONS, platformLabel } from '../../shared/utils/platforms.js'
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue'
import { feedback } from '../../shared/ui/feedback/index.js'
import ResourceCard from '../../shared/ui/resource/ResourceCard.vue'
import ResourceEditorPage from '../../shared/ui/resource/ResourceEditorPage.vue'
import ResourceEmptyState from '../../shared/ui/resource/ResourceEmptyState.vue'
import ResourceFilterBar from '../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceForm from '../../shared/ui/resource/ResourceForm.vue'
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue'
import ResourceRowActions from '../../shared/ui/resource/ResourceRowActions.vue'
import ResourceSection from '../../shared/ui/resource/ResourceSection.vue'
import ResourceSelectionToolbar from '../../shared/ui/resource/ResourceSelectionToolbar.vue'
import ResourceStatusBadge from '../../shared/ui/resource/ResourceStatusBadge.vue'
import { opColumnWidth } from '../../shared/ui/resource/opColumnWidth.js'
import { vField } from './CommentsField.js'
import InteractionFlowDrawer from './InteractionFlowDrawer.vue'
import { createTemplateClient } from './TemplateApi.js'
import {
  buildInteractionInput, createInteractionTaskClient, interactionLimits, interactionPlatforms,
} from './InteractionTask.js'

const props = defineProps({
  actor: { type: Object, default: null },
  task: { type: Object, default: null },
})
const emit = defineEmits(['cancel', 'saved'])

const taskClient = createInteractionTaskClient()
const workClient = createWorkClient()
const catalog = createDiscoveryClient()
const templateClient = createTemplateClient()

const platforms = ACCOUNT_PLATFORM_OPTIONS.filter((opt) => interactionPlatforms.includes(opt.value))
const scopeOptions = [
  { value: 'personal', label: '我的' },
  { value: 'team', label: '团队' },
]

let nextRowUid = 1
const makeRow = (stepInterval, steps = [{ kind: 'comment', content: '' }]) => ({
  uid: `row-${nextRowUid++}`,
  step_interval_seconds: stepInterval,
  steps: steps.map((step) => ({ ...step })),
})

const name = ref('')
const platform = ref('bilibili')
const categoryId = ref('')
const intervalSeconds = ref(10)
const stepIntervalSeconds = ref(3)
const selectedWorks = ref([])
const workRows = ref({})
const activeWorkId = ref('')
const selectedRowIds = ref([])
const batchAddCount = ref(1)
const categories = ref([])
const busy = ref(false)
const error = ref('')
let requestKey = ''
let disposed = false

// Work picker modal
const workPickerVisible = ref(false)
const workPickerLoading = ref(false)
const workPickerError = ref('')
const workPickerKeyword = ref('')
const workPickerRows = ref([])
const workPickerChecked = ref([])

// Drawer editing state
const drawerRowUid = ref('')

// Batch action modal
const batchActionVisible = ref(false)
const batchActionTypes = ref(['comment'])
const batchActionInterval = ref(3)

// Batch template distribution modal
const templateDistVisible = ref(false)
const templateDistLoading = ref(false)
const templateDistError = ref('')
const templateDistRows = ref([])
const templateDistChecked = ref([])
const templateDistFilters = ref({ keyword: '', platform: '', category_id: '', scope: '' })
const templateDistMode = ref('random')
const templateDistOverwrite = ref('empty')

// Copy to other works modal
const copyModalVisible = ref(false)
const copyTargets = ref([])
const copyMode = ref('append')

const categoryOptions = computed(() => categories.value.map((row) => ({ value: String(row.id), label: row.name })))
const templateCategoryOptions = computed(() => [{ value: '0', label: '通用类目' }, ...categoryOptions.value])
const categoryNameMap = computed(() => new Map(templateCategoryOptions.value.map((opt) => [opt.value, opt.label])))

const activeWork = computed(() => selectedWorks.value.find((w) => String(w.id) === activeWorkId.value) || null)
const activeRows = computed(() => (activeWorkId.value ? (workRows.value[activeWorkId.value] || []) : []))
const drawerRowIndex = computed(() => activeRows.value.findIndex((row) => row.uid === drawerRowUid.value))
const drawerRow = computed(() => (drawerRowIndex.value >= 0 ? activeRows.value[drawerRowIndex.value] : null))

const actionOptions = computed(() => {
  const list = [{ value: 'comment', label: '发评论' }]
  if (platform.value === 'bilibili') list.push({ value: 'like', label: '点赞' })
  return list
})

const rowColumns = computed(() => [
  { colKey: 'row-select', type: 'multiple', width: 44 },
  { colKey: 'index', title: '序号', width: 64 },
  { colKey: 'account', title: '执行账号', width: 156 },
  { colKey: 'flow', title: '互动流', minWidth: 280 },
  { colKey: 'op', title: '操作', fixed: 'right', width: opColumnWidth(['编辑', '删除'], { variant: 'text' }) + 16 },
])

const workPickerColumns = [
  { colKey: 'row-select', type: 'multiple', width: 44 },
  { colKey: 'title', title: '作品标题', minWidth: 240 },
  { colKey: 'account', title: '发布账号', width: 160 },
  { colKey: 'platform', title: '平台', width: 96 },
]

const filteredDistTemplates = computed(() => {
  const kw = templateDistFilters.value.keyword.trim().toLowerCase()
  const plat = templateDistFilters.value.platform
  const cat = templateDistFilters.value.category_id
  const scope = templateDistFilters.value.scope
  return templateDistRows.value.filter((row) => {
    if (row.enabled === false) return false
    if (plat && row.platform && row.platform !== plat) return false
    if (cat && String(row.category_id || '0') !== '0' && String(row.category_id) !== cat) return false
    if (scope && row.scope !== scope) return false
    if (kw && !`${row.title || ''} ${row.content || ''}`.toLowerCase().includes(kw)) return false
    return true
  })
})

const otherWorks = computed(() => selectedWorks.value.filter((w) => String(w.id) !== activeWorkId.value))

function workAccountName(work) {
  return work?.account_name || (work?.media_account_id ? `账号 ${work.media_account_id}` : '默认账号')
}

function hydrateFromTask(task) {
  requestKey = crypto.randomUUID()
  error.value = ''
  selectedRowIds.value = []
  drawerRowUid.value = ''
  if (!task) {
    name.value = ''
    platform.value = 'bilibili'
    categoryId.value = ''
    intervalSeconds.value = 10
    stepIntervalSeconds.value = 3
    selectedWorks.value = []
    workRows.value = {}
    activeWorkId.value = ''
    return
  }
  name.value = task.name || ''
  platform.value = task.platform || 'bilibili'
  intervalSeconds.value = task.interval_seconds ?? 10
  stepIntervalSeconds.value = task.step_interval_seconds ?? 3
  const seen = new Map()
  const map = {}
  for (const item of task.items || []) {
    const wid = String(item.work_id)
    if (!seen.has(wid)) {
      seen.set(wid, {
        id: wid,
        title: item.work_title || `作品 ${wid}`,
        platform: task.platform,
        media_account_id: String(item.media_account_id || ''),
        account_name: item.account_name || (item.media_account_id ? `账号 ${item.media_account_id}` : ''),
      })
      map[wid] = []
    }
    const steps = (item.actions || []).map((s) => {
      if (s.action === 'first_comment' || s.action === 'supplement_comment') {
        return { kind: 'comment', content: s.params?.content || '' }
      }
      if (s.action === 'like') return { kind: 'like' }
      return { kind: 'preserved', action: s.action, ...(s.params ? { params: { ...s.params } } : {}) }
    })
    map[wid].push(makeRow(item.step_interval_seconds ?? stepIntervalSeconds.value, steps.length ? steps : [{ kind: 'comment', content: '' }]))
  }
  selectedWorks.value = [...seen.values()]
  workRows.value = map
  activeWorkId.value = selectedWorks.value[0]?.id || ''
  void enrichTaskWorks(selectedWorks.value.map((w) => w.id))
}

async function enrichTaskWorks(ids) {
  await Promise.allSettled(ids.map(async (id) => {
    const work = await workClient.get(id)
    if (disposed || !work) return
    selectedWorks.value = selectedWorks.value.map((w) => (String(w.id) === String(id) ? { ...w, ...work, id: String(work.id) } : w))
    if (!categoryId.value && work.category_id) categoryId.value = String(work.category_id)
  }))
}

watch(() => props.task, (task) => hydrateFromTask(task), { immediate: true })

async function loadCategories() {
  try {
    const data = await catalog.listCategories({ scope: 'all', type: 'game' })
    if (!disposed) categories.value = data || []
  } catch {
    // Non-blocking: category filter remains optional.
  }
}

async function onPlatformChange(nextPlatform) {
  const prev = platform.value
  if (nextPlatform === prev) return
  if (selectedWorks.value.length) {
    const ok = await feedback.confirmWarning({
      title: '切换平台',
      message: '切换平台将清空已选互动作品及动作配置，是否继续？',
      confirmText: '切换',
      cancelText: '取消',
      danger: true,
    })
    if (!ok) return
    selectedWorks.value = []
    workRows.value = {}
    activeWorkId.value = ''
    selectedRowIds.value = []
  }
  platform.value = nextPlatform
}

async function openWorkPicker() {
  workPickerVisible.value = true
  workPickerChecked.value = selectedWorks.value.map((w) => String(w.id))
  await loadWorkPicker()
}

async function loadWorkPicker() {
  workPickerLoading.value = true
  workPickerError.value = ''
  try {
    const params = {
      platform: platform.value,
      page: 1,
      page_size: 50,
    }
    if (categoryId.value) params.category_id = categoryId.value
    if (workPickerKeyword.value.trim()) params.search = workPickerKeyword.value.trim()
    const data = await workClient.list(params)
    if (disposed) return
    const actorId = props.actor?.id != null ? String(props.actor.id) : ''
    workPickerRows.value = (data?.items || []).filter((row) =>
      row.work_status !== 'unavailable' && (!actorId || String(row.operator_id) === actorId),
    )
  } catch (cause) {
    if (!disposed) workPickerError.value = cause.message || '作品列表加载失败'
  } finally {
    if (!disposed) workPickerLoading.value = false
  }
}

function confirmWorkPicker() {
  const byId = new Map()
  for (const w of selectedWorks.value) byId.set(String(w.id), w)
  for (const w of workPickerRows.value) byId.set(String(w.id), { ...w, id: String(w.id) })
  const nextWorks = workPickerChecked.value.map((id) => byId.get(String(id))).filter(Boolean)
  const nextRows = {}
  for (const w of nextWorks) {
    const wid = String(w.id)
    nextRows[wid] = workRows.value[wid] || [makeRow(stepIntervalSeconds.value)]
  }
  selectedWorks.value = nextWorks
  workRows.value = nextRows
  if (!nextWorks.some((w) => String(w.id) === activeWorkId.value)) {
    activeWorkId.value = nextWorks[0]?.id || ''
    selectedRowIds.value = []
  }
  workPickerVisible.value = false
}

function removeWork(workId) {
  const wid = String(workId)
  selectedWorks.value = selectedWorks.value.filter((w) => String(w.id) !== wid)
  const next = { ...workRows.value }
  delete next[wid]
  workRows.value = next
  if (activeWorkId.value === wid) {
    activeWorkId.value = selectedWorks.value[0]?.id || ''
    selectedRowIds.value = []
  }
}

function selectWork(workId) {
  activeWorkId.value = String(workId)
  selectedRowIds.value = []
  drawerRowUid.value = ''
}

function addSingleRow() {
  if (!activeWorkId.value) return
  const list = workRows.value[activeWorkId.value] || []
  const row = makeRow(stepIntervalSeconds.value)
  workRows.value = { ...workRows.value, [activeWorkId.value]: [...list, row] }
}

function batchAddRows() {
  if (!activeWorkId.value) return
  const count = Math.max(1, Math.min(20, Number(batchAddCount.value) || 1))
  const created = Array.from({ length: count }, () => makeRow(stepIntervalSeconds.value))
  const list = workRows.value[activeWorkId.value] || []
  workRows.value = { ...workRows.value, [activeWorkId.value]: [...list, ...created] }
  selectedRowIds.value = created.map((r) => r.uid)
}

function removeRow(uid) {
  if (!activeWorkId.value) return
  const next = (workRows.value[activeWorkId.value] || []).filter((r) => r.uid !== uid)
  workRows.value = { ...workRows.value, [activeWorkId.value]: next }
  selectedRowIds.value = selectedRowIds.value.filter((id) => id !== uid)
  if (drawerRowUid.value === uid) drawerRowUid.value = ''
}

function removeSelectedRows() {
  if (!activeWorkId.value || !selectedRowIds.value.length) return
  const drop = new Set(selectedRowIds.value)
  const next = (workRows.value[activeWorkId.value] || []).filter((r) => !drop.has(r.uid))
  workRows.value = { ...workRows.value, [activeWorkId.value]: next }
  selectedRowIds.value = []
  if (drop.has(drawerRowUid.value)) drawerRowUid.value = ''
}

function applyDrawerSave(payload, advance = false) {
  if (!activeWorkId.value || drawerRowIndex.value < 0) return
  const list = [...(workRows.value[activeWorkId.value] || [])]
  list[drawerRowIndex.value] = { ...list[drawerRowIndex.value], ...payload }
  workRows.value = { ...workRows.value, [activeWorkId.value]: list }
  if (advance && drawerRowIndex.value + 1 < list.length) {
    drawerRowUid.value = list[drawerRowIndex.value + 1].uid
  } else {
    drawerRowUid.value = ''
  }
}

function openBatchActionModal() {
  batchActionTypes.value = ['comment']
  batchActionInterval.value = stepIntervalSeconds.value
  batchActionVisible.value = true
}

function confirmBatchAction() {
  if (!batchActionTypes.value.length || !activeWorkId.value) return
  const targets = new Set(selectedRowIds.value)
  const next = (workRows.value[activeWorkId.value] || []).map((row) => {
    if (!targets.has(row.uid)) return row
    const existingComment = row.steps.find((s) => s.kind === 'comment')?.content || ''
    const preserved = row.steps.filter((s) => s.kind === 'preserved')
    const steps = [
      ...batchActionTypes.value.map((kind) => (kind === 'comment'
        ? { kind: 'comment', content: existingComment }
        : { kind })),
      ...preserved,
    ]
    return { ...row, step_interval_seconds: Number(batchActionInterval.value) || 0, steps }
  })
  workRows.value = { ...workRows.value, [activeWorkId.value]: next }
  batchActionVisible.value = false
}

async function loadDistTemplates() {
  templateDistLoading.value = true
  templateDistError.value = ''
  try {
    const data = await templateClient.list({ template_type: 'first_comment', enabled: true })
    if (!disposed) templateDistRows.value = data?.items || []
  } catch (cause) {
    if (!disposed) {
      templateDistRows.value = []
      templateDistError.value = cause.message || '评论模板加载失败'
    }
  } finally {
    if (!disposed) templateDistLoading.value = false
  }
}

async function openTemplateDistModal() {
  templateDistVisible.value = true
  templateDistChecked.value = []
  templateDistFilters.value = {
    keyword: '',
    platform: platform.value,
    category_id: categoryId.value,
    scope: '',
  }
  templateDistMode.value = 'random'
  templateDistOverwrite.value = 'empty'
  await loadDistTemplates()
}

function confirmTemplateDist() {
  if (!templateDistChecked.value.length || !activeWorkId.value) return
  const pool = templateDistRows.value.filter((t) => templateDistChecked.value.includes(String(t.id)))
  if (!pool.length) return
  const targets = new Set(selectedRowIds.value)
  let bag = [...pool]
  let seqIndex = 0
  const pickNext = () => {
    if (templateDistMode.value === 'sequential') {
      const picked = pool[seqIndex % pool.length]
      seqIndex++
      return picked.content
    }
    if (!bag.length) bag = [...pool]
    const idx = Math.floor(Math.random() * bag.length)
    return bag.splice(idx, 1)[0].content
  }
  const next = (workRows.value[activeWorkId.value] || []).map((row) => {
    if (!targets.has(row.uid)) return row
    const commentStep = row.steps.find((s) => s.kind === 'comment')
    if (!commentStep) return row
    if (templateDistOverwrite.value === 'empty' && commentStep.content?.trim()) return row
    return {
      ...row,
      steps: row.steps.map((s) => (s.kind === 'comment' ? { ...s, content: pickNext() } : s)),
    }
  })
  workRows.value = { ...workRows.value, [activeWorkId.value]: next }
  templateDistVisible.value = false
  feedback.toast.success('已分配评论模板')
}

function openCopyModal() {
  copyTargets.value = otherWorks.value
    .filter((w) => !(workRows.value[String(w.id)] || []).some((r) => r.steps.some((s) => s.kind !== 'comment' || s.content?.trim())))
    .map((w) => String(w.id))
  copyMode.value = 'append'
  copyModalVisible.value = true
}

function confirmCopyToWorks() {
  if (!copyTargets.value.length || !activeRows.value.length) return
  const next = { ...workRows.value }
  for (const wid of copyTargets.value) {
    const cloned = activeRows.value.map((r) => makeRow(r.step_interval_seconds, r.steps))
    next[wid] = copyMode.value === 'replace' ? cloned : [...(next[wid] || []), ...cloned]
  }
  workRows.value = next
  copyModalVisible.value = false
  feedback.toast.success(`已复用到 ${copyTargets.value.length} 个作品`)
}

function rowCommentExcerpt(row) {
  const commentStep = row.steps.find((s) => s.kind === 'comment')
  if (!commentStep) return ''
  return commentStep.content?.trim() || ''
}

function rowMissingComment(row) {
  return row.steps.some((s) => s.kind === 'comment' && !s.content?.trim())
}

function workConfiguredCount(wid) {
  return (workRows.value[String(wid)] || []).length
}

const preservedActionLabels = {
  pin: '置顶',
  unpin: '取消置顶',
  reply: '回复',
  delete: '删除',
  favorite: '收藏',
}

function flowStepLabel(step) {
  if (step.kind === 'comment') return '发评论'
  if (step.kind === 'like') return '点赞'
  return preservedActionLabels[step.action] || step.action || '动作'
}

function buildPayload() {
  if (!selectedWorks.value.length) throw new Error('请至少选择一个互动作品')
  const flatItems = []
  for (const w of selectedWorks.value) {
    const wid = String(w.id)
    const rows = workRows.value[wid] || []
    let usedFirstComment = false
    for (const row of rows) {
      if (!row.steps.length) continue
      const actions = row.steps.map((step) => {
        if (step.kind === 'comment') {
          const action = usedFirstComment ? 'supplement_comment' : 'first_comment'
          usedFirstComment = true
          return { action, params: { content: step.content || '' } }
        }
        if (step.kind === 'preserved') {
          return { action: step.action, ...(step.params ? { params: { ...step.params } } : {}) }
        }
        return { action: step.kind }
      })
      flatItems.push({
        work_id: wid,
        step_interval_seconds: row.step_interval_seconds,
        actions,
      })
    }
  }
  if (!flatItems.length) throw new Error('请为已选作品配置至少一条互动动作')
  return buildInteractionInput(
    {
      name: name.value,
      interval_seconds: Number(intervalSeconds.value),
      step_interval_seconds: Number(stepIntervalSeconds.value),
      items: flatItems,
    },
    requestKey,
    props.task ? props.task.revision : undefined,
  )
}

async function save() {
  if (busy.value) return
  error.value = ''
  let payload
  try {
    payload = buildPayload()
  } catch (cause) {
    error.value = cause.message || '请检查表单填写'
    return
  }
  busy.value = true
  try {
    const saved = props.task
      ? await taskClient.update(props.task.id, payload)
      : await taskClient.create(payload)
    if (disposed) return
    emit('saved', saved)
  } catch (cause) {
    if (!disposed) error.value = cause.message || '保存失败，请重试'
  } finally {
    if (!disposed) busy.value = false
  }
}

onMounted(() => { void loadCategories() })
onBeforeUnmount(() => { disposed = true })
</script>

<template>
  <ResourceEditorPage
    :title="task ? '编辑互动任务' : '新增互动任务'"
    back-label="返回互动任务列表"
    :busy="busy"
    @back="emit('cancel')"
  >
    <template #alert>
      <FeedbackAlert v-if="error" theme="error" :message="error" />
    </template>

    <ResourceCard class="editor-card">
      <ResourceSection title="基础信息">
        <ResourceForm @submit="save">
          <div class="interaction-base-grid">
            <t-form-item label="任务名称" required-mark class="interaction-base-full">
              <t-input v-model="name" :maxlength="interactionLimits.name" placeholder="请输入任务名称" :disabled="busy"
                v-field="{ label: '任务名称' }" />
            </t-form-item>
            <t-form-item label="平台" required-mark>
              <t-select :value="platform" :options="platforms" :disabled="busy || Boolean(task)"
                v-field="{ label: '平台' }" @change="onPlatformChange" />
            </t-form-item>
            <t-form-item label="内容类目">
              <t-select v-model="categoryId" :options="categoryOptions" clearable filterable placeholder="全部" :disabled="busy"
                v-field="{ label: '内容类目' }" />
            </t-form-item>
            <t-form-item label="作品间默认间隔（秒）" required-mark>
              <t-input-number v-model="intervalSeconds" theme="normal" :min="0" :max="interactionLimits.interval"
                :decimal-places="0" :disabled="busy" v-field="{ label: '作品间默认间隔（秒）' }" />
            </t-form-item>
            <t-form-item label="动作步默认间隔（秒）" required-mark>
              <t-input-number v-model="stepIntervalSeconds" theme="normal" :min="0" :max="interactionLimits.interval"
                :decimal-places="0" :disabled="busy" v-field="{ label: '动作步默认间隔（秒）' }" />
            </t-form-item>
            <t-form-item :label="`互动作品（已选 ${selectedWorks.length} 个）`" required-mark class="interaction-base-full">
              <div class="interaction-works-box">
                <div class="interaction-works-chips">
                  <t-tag v-for="w in selectedWorks" :key="w.id" theme="default" variant="light" closable
                    @close="removeWork(w.id)">
                    {{ w.title || `作品 ${w.id}` }}
                  </t-tag>
                  <t-button theme="primary" variant="text" size="small" :disabled="busy" @click="openWorkPicker">+ 选择作品</t-button>
                </div>
              </div>
            </t-form-item>
          </div>
        </ResourceForm>
      </ResourceSection>
    </ResourceCard>

    <ResourceCard class="editor-card">
      <ResourceSection title="作品互动动作区">
        <template v-if="otherWorks.length" #actions>
          <t-button theme="default" variant="base" size="small" :disabled="!activeRows.length" @click="openCopyModal">
            复用配置到其他作品
          </t-button>
        </template>

        <ResourceEmptyState v-if="!selectedWorks.length" variant="empty" title="请先选择互动作品" />
        <div v-else class="composer-split">
          <aside class="composer-sidebar" aria-label="已选作品">
            <button
              v-for="w in selectedWorks"
              :key="w.id"
              type="button"
              class="composer-work-item"
              :class="{ 'is-active': String(w.id) === activeWorkId }"
              @click="selectWork(w.id)"
            >
              <span class="composer-work-title">{{ w.title || `作品 ${w.id}` }}</span>
              <span class="composer-work-meta">
                <span>{{ workAccountName(w) }}</span>
                <span :class="workConfiguredCount(w.id) ? 'composer-work-count' : 'composer-work-pending'">
                  {{ workConfiguredCount(w.id) ? `${workConfiguredCount(w.id)} 项` : '待配置' }}
                </span>
              </span>
            </button>
          </aside>

          <div v-if="activeWork" class="composer-panel">
            <div class="composer-panel-head">
              <span class="composer-panel-title">{{ activeWork.title || `作品 ${activeWork.id}` }}</span>
              <div class="composer-batch-add">
                <span>批量新增</span>
                <t-input-number v-model="batchAddCount" theme="normal" :min="1" :max="20" :decimal-places="0" class="composer-batch-num" />
                <span>行</span>
                <t-button theme="primary" size="small" @click="batchAddRows">生成</t-button>
              </div>
            </div>

            <ResourceSelectionToolbar :count="selectedRowIds.length" unit="项" @clear="selectedRowIds = []">
              <t-button theme="default" variant="base" size="small" @click="openBatchActionModal">批量设置动作</t-button>
              <t-button theme="default" variant="base" size="small" @click="openTemplateDistModal">分配评论模板</t-button>
              <t-button class="wt-danger-button" theme="danger" variant="base" size="small" @click="removeSelectedRows">删除</t-button>
            </ResourceSelectionToolbar>

            <t-table
              v-model:selected-row-keys="selectedRowIds"
              class="resource-data-table resource-embedded-table"
              row-key="uid"
              table-layout="fixed"
              :columns="rowColumns"
              :data="activeRows"
            >
              <template #index="{ rowIndex }">{{ rowIndex + 1 }}</template>
              <template #account>
                <span class="composer-account-pill">{{ workAccountName(activeWork) }}</span>
              </template>
              <template #flow="{ row }">
                <div class="composer-flow-cell">
                  <span v-for="(step, idx) in row.steps" :key="idx" class="composer-action-chip">
                    {{ flowStepLabel(step) }}
                  </span>
                  <span v-if="row.steps.length > 1" class="composer-interval-chip">{{ row.step_interval_seconds ?? stepIntervalSeconds }}s</span>
                  <ResourceStatusBadge v-if="rowMissingComment(row)" tone="warning" label="待填评论" />
                  <span v-else-if="rowCommentExcerpt(row)" class="composer-comment-excerpt" :title="rowCommentExcerpt(row)">
                    {{ rowCommentExcerpt(row) }}
                  </span>
                </div>
              </template>
              <template #op="{ row }">
                <ResourceRowActions>
                  <t-button variant="text" size="small" @click="drawerRowUid = row.uid">编辑</t-button>
                  <t-button theme="danger" variant="text" size="small" @click="removeRow(row.uid)">删除</t-button>
                </ResourceRowActions>
              </template>
              <template #empty>
                <ResourceEmptyState variant="empty" title="暂无互动动作" />
              </template>
            </t-table>

            <button type="button" class="composer-add-row-btn" @click="addSingleRow">+ 新增一行互动动作</button>
          </div>
        </div>
      </ResourceSection>
    </ResourceCard>

    <template #footer>
      <t-button theme="primary" :loading="busy" :disabled="busy" @click="save">保存</t-button>
    </template>

    <InteractionFlowDrawer
      :visible="Boolean(drawerRow)"
      :row="drawerRow"
      :row-index="drawerRowIndex"
      :total-rows="activeRows.length"
      :work="activeWork"
      :platform="platform"
      :category-id="categoryId"
      :default-step-interval="stepIntervalSeconds"
      :has-next="drawerRowIndex >= 0 && drawerRowIndex + 1 < activeRows.length"
      @close="drawerRowUid = ''"
      @save="applyDrawerSave($event, false)"
      @save-next="applyDrawerSave($event, true)"
    />

    <ResourceOverlay :visible="workPickerVisible" title="选择互动作品" :width="960" form-actions @close="workPickerVisible = false">
      <template #alert>
        <FeedbackAlert v-if="workPickerError" theme="error" :message="workPickerError" />
      </template>
      <ResourceFilterBar>
        <label class="wt-filter-field wt-filter-field--wide">
          <span class="wt-filter-field__label">作品</span>
          <t-input v-model="workPickerKeyword" clearable placeholder="搜索标题或作品 ID" @enter="loadWorkPicker" />
        </label>
        <div class="wt-filter-actions">
          <t-button theme="primary" @click="loadWorkPicker">查询</t-button>
          <t-button theme="default" variant="base" @click="workPickerKeyword = ''; loadWorkPicker()">重置</t-button>
        </div>
      </ResourceFilterBar>
      <t-table
        v-model:selected-row-keys="workPickerChecked"
        class="resource-data-table resource-embedded-table"
        row-key="id"
        table-layout="fixed"
        :columns="workPickerColumns"
        :data="workPickerRows"
        :loading="workPickerLoading"
      >
        <template #account="{ row }">{{ workAccountName(row) }}</template>
        <template #platform="{ row }">{{ platformLabel(row.platform) }}</template>
        <template #empty>
          <ResourceEmptyState v-if="!workPickerLoading" variant="empty" title="暂无可选公开作品" />
        </template>
      </t-table>
      <template #footer>
        <t-button theme="default" variant="base" @click="workPickerVisible = false">取消</t-button>
        <t-button theme="primary" @click="confirmWorkPicker">应用</t-button>
      </template>
    </ResourceOverlay>

    <ResourceOverlay :visible="batchActionVisible" title="批量设置动作" :width="560" form-actions @close="batchActionVisible = false">
      <ResourceForm>
        <t-form-item label="互动动作" required-mark>
          <t-checkbox-group v-model="batchActionTypes" :options="actionOptions" />
        </t-form-item>
        <t-form-item label="动作间隔（秒）">
          <t-input-number v-model="batchActionInterval" theme="normal" :min="0" :max="600" :decimal-places="0" />
        </t-form-item>
      </ResourceForm>
      <template #footer>
        <t-button theme="default" variant="base" @click="batchActionVisible = false">取消</t-button>
        <t-button theme="primary" :disabled="!batchActionTypes.length" @click="confirmBatchAction">应用</t-button>
      </template>
    </ResourceOverlay>

    <ResourceOverlay :visible="templateDistVisible" title="分配评论模板" :width="960" form-actions @close="templateDistVisible = false">
      <template #alert>
        <FeedbackAlert v-if="templateDistError" theme="error" :message="templateDistError">
          <template #operation>
            <t-button size="small" variant="text" @click="loadDistTemplates">重试</t-button>
          </template>
        </FeedbackAlert>
      </template>
      <ResourceFilterBar class="dist-template-filters">
        <label class="wt-filter-field wt-filter-field--wide">
          <span class="wt-filter-field__label">关键词</span>
          <t-input v-model="templateDistFilters.keyword" clearable placeholder="模板名称或正文" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">平台</span>
          <t-select v-model="templateDistFilters.platform" :options="platforms" clearable placeholder="全部" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">类目</span>
          <t-select v-model="templateDistFilters.category_id" :options="templateCategoryOptions" clearable filterable placeholder="全部" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">归属</span>
          <t-select v-model="templateDistFilters.scope" :options="scopeOptions" clearable placeholder="全部" />
        </label>
      </ResourceFilterBar>
      <div v-if="templateDistLoading" class="dist-loading">正在加载模板</div>
      <ResourceEmptyState v-else-if="templateDistError" variant="error" title="评论模板加载失败" :description="templateDistError"
        @action="loadDistTemplates" />
      <ResourceEmptyState v-else-if="!filteredDistTemplates.length" variant="filtered-empty" title="没有符合条件的模板"
        @action="templateDistFilters = { keyword: '', platform: '', category_id: '', scope: '' }" />
      <t-checkbox-group v-else v-model="templateDistChecked" class="dist-template-list">
        <label v-for="tpl in filteredDistTemplates" :key="tpl.id" class="dist-template-card"
          :class="{ 'is-selected': templateDistChecked.includes(String(tpl.id)) }">
          <t-checkbox :value="String(tpl.id)" />
          <div class="dist-template-info">
            <div class="dist-template-head">
              <span class="dist-template-title">{{ tpl.title }}</span>
              <span class="dist-template-meta">
                {{ [tpl.platform ? platformLabel(tpl.platform) : '通用平台', categoryNameMap.get(String(tpl.category_id || '0'))].filter(Boolean).join(' · ') }}
              </span>
            </div>
            <div class="dist-template-content">{{ tpl.content }}</div>
          </div>
        </label>
      </t-checkbox-group>
      <div class="dist-options-bar">
        <div class="dist-option-group">
          <span class="dist-option-label">分配方式</span>
          <t-radio-group v-model="templateDistMode" :options="[
            { value: 'random', label: '随机分配' },
            { value: 'sequential', label: '按顺序循环' },
          ]" />
        </div>
        <div class="dist-option-group">
          <span class="dist-option-label">写入策略</span>
          <t-radio-group v-model="templateDistOverwrite" :options="[
            { value: 'empty', label: '仅补空白' },
            { value: 'overwrite', label: '覆盖已有' },
          ]" />
        </div>
      </div>
      <template #footer>
        <t-button theme="default" variant="base" @click="templateDistVisible = false">取消</t-button>
        <t-button theme="primary" :disabled="!templateDistChecked.length" @click="confirmTemplateDist">分配</t-button>
      </template>
    </ResourceOverlay>

    <ResourceOverlay :visible="copyModalVisible" title="复用配置到其他作品" :width="560" form-actions @close="copyModalVisible = false">
      <ResourceForm>
        <t-form-item label="目标作品" required-mark>
          <t-checkbox-group v-model="copyTargets" class="copy-work-list">
            <t-checkbox v-for="w in otherWorks" :key="w.id" :value="String(w.id)">
              {{ w.title || `作品 ${w.id}` }}（{{ workAccountName(w) }}）
            </t-checkbox>
          </t-checkbox-group>
        </t-form-item>
        <t-form-item label="复用方式">
          <t-radio-group v-model="copyMode" :options="[
            { value: 'append', label: '追加到末尾' },
            { value: 'replace', label: '覆盖原配置' },
          ]" />
        </t-form-item>
      </ResourceForm>
      <template #footer>
        <t-button theme="default" variant="base" @click="copyModalVisible = false">取消</t-button>
        <t-button theme="primary" :disabled="!copyTargets.length" @click="confirmCopyToWorks">复用</t-button>
      </template>
    </ResourceOverlay>
  </ResourceEditorPage>
</template>

<style scoped>
.interaction-base-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 24px;
}
.interaction-base-full {
  grid-column: 1 / -1;
}
.interaction-works-box {
  width: 100%;
  min-height: 40px;
  padding: 6px 10px;
  border: 1px solid var(--wt-border);
  border-radius: 6px;
  background: var(--wt-bg-card);
}
.interaction-works-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.composer-split {
  display: grid;
  grid-template-columns: 240px minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}
.composer-sidebar {
  display: grid;
  gap: 8px;
}
.composer-work-item {
  display: grid;
  gap: 4px;
  width: 100%;
  padding: 10px 12px;
  border: 1px solid var(--wt-border);
  border-radius: 8px;
  background: var(--wt-bg-card);
  text-align: left;
  cursor: pointer;
}
.composer-work-item.is-active {
  border-color: var(--wt-primary);
  background: var(--wt-info-bg);
}
.composer-work-title {
  color: var(--wt-text-primary);
  font-size: 14px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.composer-work-item.is-active .composer-work-title {
  color: var(--wt-primary);
}
.composer-work-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--wt-text-tertiary);
  font-size: 12px;
}
.composer-work-pending {
  color: var(--wt-warning);
}
.composer-panel {
  display: grid;
  gap: 12px;
  min-width: 0;
}
.composer-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.composer-panel-title {
  color: var(--wt-text-primary);
  font-size: 14px;
}
.composer-batch-add {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--wt-text-secondary);
  font-size: 13px;
}
.composer-batch-num {
  width: 72px;
}
.composer-account-pill {
  display: inline-flex;
  padding: 2px 8px;
  border-radius: 4px;
  background: var(--wt-color-bg-secondary-action, #f2f4f7);
  color: var(--wt-text-secondary);
  font-size: 12px;
}
.composer-flow-cell {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}
.composer-action-chip {
  display: inline-flex;
  padding: 1px 8px;
  border-radius: 4px;
  background: var(--wt-info-bg);
  color: var(--wt-primary);
  font-size: 12px;
}
.composer-interval-chip {
  color: var(--wt-text-tertiary);
  font-size: 12px;
}
.composer-comment-excerpt {
  color: var(--wt-text-secondary);
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 260px;
}
.composer-add-row-btn {
  width: 100%;
  height: 40px;
  border: 1px dashed var(--wt-border);
  border-radius: 8px;
  background: transparent;
  color: var(--wt-text-secondary);
  font-size: 13px;
  cursor: pointer;
}
.composer-add-row-btn:hover {
  border-color: var(--wt-primary);
  color: var(--wt-primary);
  background: var(--wt-info-bg);
}
.dist-template-filters :deep(.wt-filter-field) { flex-basis: 128px; }
.dist-template-filters :deep(.wt-filter-field--wide) { flex-basis: 200px; }
.dist-loading { padding: 24px 0; text-align: center; color: var(--wt-text-tertiary); }
.dist-template-list {
  display: grid;
  gap: 8px;
  max-height: 300px;
  overflow-y: auto;
  margin-bottom: 16px;
}
.dist-template-card {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--wt-border);
  border-radius: 8px;
  cursor: pointer;
}
.dist-template-card.is-selected {
  border-color: var(--wt-primary);
  background: var(--wt-info-bg);
}
.dist-template-info {
  display: grid;
  gap: 4px;
  min-width: 0;
  flex: 1;
}
.dist-template-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.dist-template-title { color: var(--wt-text-primary); font-size: 14px; }
.dist-template-meta { color: var(--wt-text-tertiary); font-size: 12px; }
.dist-template-content { color: var(--wt-text-secondary); font-size: 13px; white-space: pre-wrap; }
.dist-options-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 16px 32px;
  padding-top: 12px;
  border-top: 1px solid var(--wt-border);
}
.dist-option-group {
  display: inline-flex;
  align-items: center;
  gap: 12px;
}
.dist-option-label { color: var(--wt-text-secondary); font-size: 13px; }
.copy-work-list { display: grid; gap: 8px; }
@media (max-width: 820px) {
  .interaction-base-grid, .composer-split { grid-template-columns: minmax(0, 1fr); }
}
</style>
