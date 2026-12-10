<script setup>
import { computed, ref } from 'vue'
import FormError from '../../src/shared/ui/feedback/FormError.vue'
import { feedback } from '../../src/shared/ui/feedback/index.js'
import ResourceCard from '../../src/shared/ui/resource/ResourceCard.vue'
import ResourceDateTime from '../../src/shared/ui/resource/ResourceDateTime.vue'
import ResourceDescriptions from '../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceDetailPage from '../../src/shared/ui/resource/ResourceDetailPage.vue'
import ResourceEmptyState from '../../src/shared/ui/resource/ResourceEmptyState.vue'
import ResourceFilterBar from '../../src/shared/ui/resource/ResourceFilterBar.vue'
import ResourceForm from '../../src/shared/ui/resource/ResourceForm.vue'
import ResourceOverlay from '../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourcePageLayout from '../../src/shared/ui/resource/ResourcePageLayout.vue'
import ResourceRepeaterCard from '../../src/shared/ui/resource/ResourceRepeaterCard.vue'
import ResourceSection from '../../src/shared/ui/resource/ResourceSection.vue'
import ResourceWizardSteps from '../../src/shared/ui/resource/ResourceWizardSteps.vue'

// TDesign forwards attributes to the wrapper. Associate the error with the input itself.
function describeInput(wrapper, { value: { label, error } }) {
  const input = wrapper.querySelector('input:not([type="hidden"])')
  if (!input) return
  input.setAttribute('aria-label', label)
  if (error) {
    input.setAttribute('aria-describedby', error)
    input.setAttribute('aria-invalid', 'true')
  } else {
    input.removeAttribute('aria-describedby')
    input.removeAttribute('aria-invalid')
  }
}
const vDescribeInput = { mounted: describeInput, updated: describeInput }

const planVisible = ref(false)
const planName = ref('')
const publishAt = ref('')
const planSubmitted = ref(false)
const savedPlan = ref(null)
const planError = computed(() => planSubmitted.value && !planName.value.trim() ? '请输入计划名称' : '')

function openPlan() {
  planName.value = ''
  publishAt.value = ''
  planSubmitted.value = false
  planVisible.value = true
}

function savePlan() {
  planSubmitted.value = true
  if (planError.value) return
  savedPlan.value = { name: planName.value.trim(), publishAt: publishAt.value }
  planVisible.value = false
  feedback.toast.success('发布计划已保存')
}

const rulesVisible = ref(false)
let nextRule = 0
let nextWindow = 0
const newWindow = () => ({ id: ++nextWindow, startsAt: '' })
const newRule = () => ({ id: ++nextRule, interval: 30, windows: [newWindow()] })
const rules = ref([newRule(), newRule()])
const draftRules = ref([])

function copyRules(items) {
  return items.map(rule => ({ ...rule, windows: rule.windows.map(window => ({ ...window })) }))
}

function openRules() {
  draftRules.value = copyRules(rules.value)
  rulesVisible.value = true
}

function saveRules() {
  rules.value = copyRules(draftRules.value)
  rulesVisible.value = false
  feedback.toast.success('发布规则已保存')
}

const assets = [
  { id: '101', name: '活动封面', type: '图片' },
  { id: '102', name: '活动预告', type: '视频' },
  { id: '103', name: '片尾画面', type: '图片' },
]
const columns = [
  { colKey: 'selection', type: 'multiple', width: 56 },
  { colKey: 'id', title: '素材 ID', width: 100 },
  { colKey: 'name', title: '素材名称' },
  { colKey: 'type', title: '类型', width: 100 },
]
const pickerVisible = ref(false)
const queryText = ref('')
const appliedQuery = ref('')
const pickedIds = ref([])
const confirmedIds = ref([])
const candidates = computed(() => assets.filter(asset => asset.name.includes(appliedQuery.value)))
const hiddenPickedNames = computed(() => {
  const visibleIds = new Set(candidates.value.map(asset => asset.id))
  return assets.filter(asset => pickedIds.value.includes(asset.id) && !visibleIds.has(asset.id))
    .map(asset => asset.name).join('、')
})
const confirmedNames = computed(() => assets.filter(asset => confirmedIds.value.includes(asset.id)).map(asset => asset.name).join('、'))

function resetPickerFilter() {
  queryText.value = ''
  appliedQuery.value = ''
}

function openPicker() {
  resetPickerFilter()
  pickedIds.value = [...confirmedIds.value]
  pickerVisible.value = true
}

function confirmPicker() {
  confirmedIds.value = [...pickedIds.value]
  pickerVisible.value = false
}

const wizardVisible = ref(false)
const wizardStep = ref(0)
const wizardSubmitted = ref(false)
const wizardName = ref('')
const wizardTime = ref('')
const wizardError = computed(() => wizardSubmitted.value && !wizardName.value.trim() ? '请输入配置名称' : '')
const wizardSteps = [{ title: '基础信息' }, { title: '发布时间' }, { title: '确认配置' }]
const wizardStorageKey = 'wt-media.example.publish-wizard'
const wizardStorage = ref(readWizardStorage())
const publishPrompt = ref(false)

function readWizardStorage() {
  try {
    const stored = JSON.parse(sessionStorage.getItem(wizardStorageKey))
    if (typeof stored?.name === 'string') return { draft: stored, saved: null }
    return { draft: stored?.draft ?? null, saved: stored?.saved ?? null }
  } catch {
    return { draft: null, saved: null }
  }
}

function persistWizard(next, errorMessage) {
  try {
    sessionStorage.setItem(wizardStorageKey, JSON.stringify(next))
  } catch {
    feedback.toast.error(errorMessage)
    return false
  }
  wizardStorage.value = next
  return true
}

function openWizard() {
  const draft = wizardStorage.value.draft
  wizardSubmitted.value = false
  wizardStep.value = 0
  wizardName.value = typeof draft?.name === 'string' ? draft.name : ''
  wizardTime.value = typeof draft?.time === 'string' ? draft.time : ''
  wizardVisible.value = true
}

function saveDraft() {
  const draft = { name: wizardName.value, time: wizardTime.value }
  if (persistWizard({ ...wizardStorage.value, draft }, '草稿保存失败')) feedback.toast.success('草稿已保存')
}

function nextStep() {
  if (wizardStep.value === wizardSteps.length - 1) return
  if (wizardStep.value === 0) {
    wizardSubmitted.value = true
    if (wizardError.value) return
  }
  wizardStep.value++
}

function saveWizard() {
  wizardSubmitted.value = true
  if (wizardError.value) {
    wizardStep.value = 0
    return
  }
  const saved = { name: wizardName.value.trim(), time: wizardTime.value, submitted: false }
  if (!persistWizard({ draft: null, saved }, '配置保存失败')) return
  wizardVisible.value = false
  publishPrompt.value = true
}

function submitPublication() {
  const saved = { ...wizardStorage.value.saved, submitted: true }
  if (!persistWizard({ ...wizardStorage.value, saved }, '发布提交失败')) return
  publishPrompt.value = false
  feedback.toast.info('发布任务已提交')
}
</script>

<template>
  <ResourceDetailPage v-if="wizardVisible" title="配置发布向导" back-label="返回表单与选择器" @back="wizardVisible = false">
    <ResourceWizardSteps :steps="wizardSteps" :current="wizardStep" @step-change="wizardStep = $event" />
    <ResourceCard>
      <ResourceSection :title="wizardSteps[wizardStep].title" variant="form">
        <ResourceForm v-if="wizardStep < 2" @submit="nextStep">
          <t-form-item v-if="wizardStep === 0" label="配置名称" required-mark>
            <t-input v-model="wizardName" :maxlength="60" v-describe-input="{ label: '配置名称', error: wizardError && 'gallery-wizard-name-error' }" :status="wizardError ? 'error' : 'default'" />
            <FormError id="gallery-wizard-name-error" :message="wizardError" />
          </t-form-item>
          <t-form-item v-else label="计划发布时间">
            <ResourceDateTime v-model:value="wizardTime" aria-label="计划发布时间" />
          </t-form-item>
        </ResourceForm>
        <ResourceDescriptions v-else size="small">
          <t-descriptions-item label="配置名称">{{ wizardName.trim() }}</t-descriptions-item>
          <t-descriptions-item label="计划发布时间">{{ wizardTime ? wizardTime.replace('T', ' ') : '未指定' }}</t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection>
    </ResourceCard>
    <template #footer>
      <t-button v-if="wizardStep > 0" theme="default" @click="wizardStep--">上一步</t-button>
      <t-button v-if="wizardStep < 2" theme="primary" @click="nextStep">下一步</t-button>
      <template v-else>
        <t-button theme="default" @click="saveDraft">保存草稿</t-button>
        <t-button theme="primary" @click="saveWizard">保存</t-button>
      </template>
    </template>
  </ResourceDetailPage>

  <ResourcePageLayout v-else title="表单与选择器">
    <template #actions>
      <t-button theme="primary" @click="openPlan">新增发布计划</t-button>
    </template>
    <ResourceCard>
      <ResourceSection title="发布配置">
        <div class="forms-scene-actions">
          <t-button theme="default" @click="openRules">配置发布规则</t-button>
          <t-button theme="default" @click="openPicker">选择素材</t-button>
          <t-button theme="default" @click="openWizard">配置发布向导</t-button>
        </div>
        <p v-if="savedPlan">最近保存的计划：{{ savedPlan.name }}<template v-if="savedPlan.publishAt"> · {{ savedPlan.publishAt.replace('T', ' ') }}</template></p>
        <p v-if="wizardStorage.saved" data-testid="forms-saved-wizard">
          最近保存的配置：{{ wizardStorage.saved.name }} · {{ wizardStorage.saved.submitted ? '已提交发布' : '待发布' }}
        </p>
        <p v-if="confirmedNames">已选素材：{{ confirmedNames }}</p>
      </ResourceSection>
    </ResourceCard>
  </ResourcePageLayout>

  <ResourceOverlay v-model:visible="publishPrompt" title="保存成功">
    <p class="forms-publish-prompt">是否立即提交发布任务？</p>
    <template #footer>
      <t-button theme="default" @click="publishPrompt = false">暂不</t-button>
      <t-button theme="primary" @click="submitPublication">立即发布</t-button>
    </template>
  </ResourceOverlay>

  <ResourceOverlay v-model:visible="planVisible" title="新增发布计划" :width="560">
    <ResourceForm @submit="savePlan">
      <t-form-item label="计划名称" required-mark>
        <t-input v-model="planName" v-describe-input="{ label: '计划名称', error: planError && 'gallery-plan-name-error' }" :status="planError ? 'error' : 'default'" />
        <FormError id="gallery-plan-name-error" :message="planError" class="forms-scene-error" />
      </t-form-item>
      <t-form-item label="计划发布时间">
        <ResourceDateTime v-model:value="publishAt" aria-label="计划发布时间" />
      </t-form-item>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" @click="planVisible = false">取消</t-button>
      <t-button theme="primary" @click="savePlan">保存</t-button>
    </template>
  </ResourceOverlay>

  <ResourceOverlay v-model:visible="rulesVisible" title="配置发布规则" kind="drawer" :width="800">
    <ResourceForm class="forms-scene-rules">
      <ResourceRepeaterCard v-for="(rule, index) in draftRules" :key="rule.id"
        :title="`规则 ${index + 1}`" :summary="`${rule.windows.length} 个时段 · 间隔 ${rule.interval ?? '未设置'} 秒`"
        :collapsible="draftRules.length > 1" @remove="draftRules = draftRules.filter(item => item.id !== rule.id)">
        <t-form-item>
          <template #label>
            <span class="forms-scene-label">
              <span>间隔（秒）</span>
              <t-button theme="primary" variant="text" size="small" aria-label="使用默认间隔" @click="rule.interval = 30">使用默认间隔</t-button>
            </span>
          </template>
          <t-input-number v-model="rule.interval" theme="normal" :min="0" :step="1" v-describe-input="{ label: '间隔（秒）' }" />
        </t-form-item>
        <div v-for="(window, windowIndex) in rule.windows" :key="window.id" class="forms-scene-window">
          <t-form-item>
            <template #label>
              <span class="forms-scene-label">
                <span>时段 {{ windowIndex + 1 }} 开始时间</span>
                <t-button theme="danger" variant="text" size="small" aria-label="移除时段" @click="rule.windows.splice(windowIndex, 1)">移除时段</t-button>
              </span>
            </template>
            <ResourceDateTime v-model:value="window.startsAt" :aria-label="`时段 ${windowIndex + 1} 开始时间`" />
          </t-form-item>
        </div>
        <template #actions>
          <t-button theme="primary" variant="text" @click="rule.windows.push(newWindow())">添加时段</t-button>
        </template>
      </ResourceRepeaterCard>
      <t-button theme="default" variant="dashed" block @click="draftRules.push(newRule())">新增规则</t-button>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" @click="rulesVisible = false">取消</t-button>
      <t-button theme="primary" @click="saveRules">保存</t-button>
    </template>
  </ResourceOverlay>

  <ResourceOverlay v-model:visible="pickerVisible" title="选择素材" :width="candidates.length ? 960 : 560">
    <ResourceFilterBar>
      <div class="wt-filter-field wt-filter-field--wide">
        <span class="wt-filter-field__label">素材名称</span>
        <t-input v-model="queryText" clearable v-describe-input="{ label: '素材名称' }" @enter="appliedQuery = queryText.trim()" />
      </div>
      <div class="wt-filter-actions">
        <t-button theme="primary" @click="appliedQuery = queryText.trim()">查询</t-button>
        <t-button v-if="candidates.length" theme="default" @click="resetPickerFilter">重置</t-button>
      </div>
    </ResourceFilterBar>
    <t-table v-if="candidates.length" v-model:selected-row-keys="pickedIds" class="resource-data-table"
      :data="candidates" :columns="columns" row-key="id" :max-height="360" />
    <ResourceEmptyState v-else variant="filtered-empty" @action="resetPickerFilter" />
    <template #footer>
      <div class="forms-scene-selection">
        <span class="forms-scene-selection-summary" aria-live="polite" aria-atomic="true">
          <span class="forms-scene-selection-count">已选 {{ pickedIds.length }} 项</span>
          <span v-if="hiddenPickedNames" class="forms-scene-selection-hidden">筛选外：<span data-testid="forms-picker-hidden-selection">{{ hiddenPickedNames }}</span></span>
        </span>
        <t-button theme="primary" variant="text" :disabled="!pickedIds.length" @click="pickedIds = []">清空</t-button>
      </div>
      <t-button theme="default" @click="pickerVisible = false">取消</t-button>
      <t-button theme="primary" @click="confirmPicker">确定</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.forms-scene-actions,
.forms-scene-selection,
.forms-scene-label { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.forms-scene-selection { flex: 1 1 0; flex-wrap: nowrap; min-width: 0; }
.forms-scene-selection-summary { min-width: 0; overflow-wrap: anywhere; }
.forms-scene-selection-count { white-space: nowrap; }
.forms-scene-selection-hidden { margin-inline-start: 8px; color: var(--wt-text-secondary); }
.forms-scene-label { justify-content: space-between; }
.forms-scene-error { margin-top: 0; }
.forms-publish-prompt { margin: 0; }
.forms-scene-rules { display: grid; gap: 16px; }
.forms-scene-window { min-width: 0; }
</style>
