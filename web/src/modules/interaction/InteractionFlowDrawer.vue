<script setup>
import { computed, ref, watch } from 'vue'
import FormError from '../../shared/ui/feedback/FormError.vue'
import ResourceForm from '../../shared/ui/resource/ResourceForm.vue'
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue'
import { vField } from './CommentsField.js'
import InteractionTemplatePicker from './InteractionTemplatePicker.vue'
import { interactionLimits } from './InteractionTask.js'

const props = defineProps({
  visible: Boolean,
  row: { type: Object, default: null },
  rowIndex: { type: Number, default: 0 },
  totalRows: { type: Number, default: 0 },
  work: { type: Object, default: null },
  platform: { type: String, default: '' },
  categoryId: { type: String, default: '' },
  defaultStepInterval: { type: Number, default: 3 },
  hasNext: Boolean,
})
const emit = defineEmits(['close', 'save', 'save-next'])

const local = ref({ step_interval_seconds: 3, steps: [] })
const error = ref('')
const pickingStepIndex = ref(-1)

const accountLabel = computed(() => props.work?.account_name || (props.work?.media_account_id ? `账号 ${props.work.media_account_id}` : '默认账号'))
const accountValue = computed(() => String(props.work?.media_account_id || 'default'))
const accountOptions = computed(() => [{ value: accountValue.value, label: accountLabel.value }])
const drawerTitle = computed(() => `编辑互动流（第 ${props.rowIndex + 1} / ${Math.max(1, props.totalRows)} 项）`)

const preservedActionLabels = {
  pin: '置顶评论',
  unpin: '取消置顶',
  reply: '回复评论',
  delete: '删除评论',
  favorite: '收藏',
}

function stepLabel(step) {
  if (step.kind === 'comment') return '发评论'
  if (step.kind === 'like') return '点赞'
  return preservedActionLabels[step.action] || step.action || '保留动作'
}

const availableActions = computed(() => {
  const list = [{ value: 'comment', label: '发评论' }]
  if (props.platform === 'bilibili') list.push({ value: 'like', label: '点赞' })
  return list
})

const selectedActionTypes = computed({
  get: () => local.value.steps.filter((step) => step.kind !== 'preserved').map((step) => step.kind),
  set: (nextTypes) => {
    const kept = local.value.steps.filter((step) => step.kind === 'preserved' || nextTypes.includes(step.kind))
    for (const kind of nextTypes) {
      if (!kept.some((step) => step.kind === kind)) {
        kept.push(kind === 'comment' ? { kind: 'comment', content: '' } : { kind: 'like' })
      }
    }
    local.value.steps = kept
    error.value = ''
  },
})

watch(() => [props.visible, props.row], ([open, row]) => {
  if (!open || !row) return
  local.value = {
    step_interval_seconds: row.step_interval_seconds ?? props.defaultStepInterval ?? 3,
    steps: (row.steps || []).map((step) => ({ ...step })),
  }
  error.value = ''
  pickingStepIndex.value = -1
}, { immediate: true })

function moveStep(index, delta) {
  const target = index + delta
  if (target < 0 || target >= local.value.steps.length) return
  const next = [...local.value.steps]
  const [moved] = next.splice(index, 1)
  next.splice(target, 0, moved)
  local.value.steps = next
}

function removeStep(index) {
  local.value.steps = local.value.steps.filter((_, i) => i !== index)
}

function chooseTemplate(template) {
  const idx = pickingStepIndex.value
  if (idx >= 0 && local.value.steps[idx]) {
    local.value.steps[idx].content = template.content
    error.value = ''
  }
  pickingStepIndex.value = -1
}

function validateAndPayload() {
  if (!local.value.steps.length) {
    error.value = '请至少选择一个互动动作'
    return null
  }
  const interval = Number(local.value.step_interval_seconds)
  if (!Number.isInteger(interval) || interval < 0 || interval > interactionLimits.interval) {
    error.value = '请输入 0 至 600 的整数间隔'
    return null
  }
  for (const step of local.value.steps) {
    if (step.kind === 'comment') {
      const text = (step.content || '').trim()
      if (!text) {
        error.value = '请输入评论正文'
        return null
      }
      if ([...text].length > interactionLimits.content) {
        error.value = `评论正文不能超过 ${interactionLimits.content} 个字符`
        return null
      }
    }
  }
  error.value = ''
  return {
    step_interval_seconds: interval,
    steps: local.value.steps.map((step) => {
      if (step.kind === 'comment') return { kind: 'comment', content: step.content.trim() }
      if (step.kind === 'preserved') return { kind: 'preserved', action: step.action, ...(step.params ? { params: { ...step.params } } : {}) }
      return { kind: step.kind }
    }),
  }
}

function submit(next = false) {
  const payload = validateAndPayload()
  if (!payload) return
  emit(next ? 'save-next' : 'save', payload)
}
</script>

<template>
  <ResourceOverlay kind="drawer" :visible="visible" :title="drawerTitle" :width="560" form-actions @close="emit('close')">
    <ResourceForm @submit="submit(false)">
      <t-form-item label="执行账号">
        <t-select :value="accountValue" :options="accountOptions" filterable disabled v-field="{ label: '执行账号' }" />
      </t-form-item>
      <div class="flow-action-bar">
        <t-form-item label="互动动作" required-mark class="flow-action-checks">
          <t-checkbox-group v-model="selectedActionTypes" :options="availableActions" aria-label="互动动作" />
        </t-form-item>
        <t-form-item label="动作间隔（秒）" class="flow-action-interval">
          <t-input-number v-model="local.step_interval_seconds" theme="normal" :min="0" :max="600" :decimal-places="0"
            v-field="{ label: '动作间隔（秒）' }" />
        </t-form-item>
      </div>
      <FormError :message="error" />
      <div v-if="local.steps.length" class="flow-steps-section">
        <div class="flow-steps-header">执行顺序</div>
        <div class="flow-step-list">
          <div v-for="(step, index) in local.steps" :key="`${step.kind}-${index}`" class="flow-step-card">
            <div class="flow-step-head">
              <span class="flow-step-title">
                <span class="flow-step-index">{{ index + 1 }}</span>
                <span>{{ stepLabel(step) }}</span>
              </span>
              <span class="flow-step-ops">
                <t-button v-if="index > 0 && step.kind !== 'preserved'" variant="text" size="small" @click="moveStep(index, -1)">上移</t-button>
                <t-button v-if="index < local.steps.length - 1 && step.kind !== 'preserved'" variant="text" size="small" @click="moveStep(index, 1)">下移</t-button>
                <t-button v-if="step.kind !== 'preserved'" theme="danger" variant="text" size="small" @click="removeStep(index)">移除</t-button>
              </span>
            </div>
            <div v-if="step.kind === 'comment'" class="flow-step-body">
              <div class="flow-comment-label-row">
                <span class="flow-comment-label">评论正文</span>
                <t-button theme="primary" variant="text" size="small" @click="pickingStepIndex = index">选用评论模板</t-button>
              </div>
              <t-textarea v-model="step.content" :maxlength="interactionLimits.content" :autosize="{ minRows: 3, maxRows: 6 }"
                placeholder="请输入评论正文" />
            </div>
          </div>
        </div>
      </div>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" variant="base" @click="emit('close')">取消</t-button>
      <t-button :theme="hasNext ? 'default' : 'primary'" variant="base" @click="submit(false)">保存</t-button>
      <t-button v-if="hasNext" theme="primary" @click="submit(true)">保存并下一条</t-button>
    </template>
  </ResourceOverlay>
  <InteractionTemplatePicker
    v-if="visible && pickingStepIndex >= 0"
    :visible="true"
    template-type="first_comment"
    :platform="platform"
    :category-id="categoryId"
    @update:visible="!$event && (pickingStepIndex = -1)"
    @select="chooseTemplate"
  />
</template>

<style scoped>
.flow-action-bar {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 156px;
  gap: 16px;
  align-items: start;
}
.flow-steps-section {
  display: grid;
  gap: 10px;
  margin-top: 8px;
}
.flow-steps-header {
  color: var(--wt-text-secondary);
  font-size: 13px;
}
.flow-step-list {
  display: grid;
  gap: 10px;
}
.flow-step-card {
  border: 1px solid var(--wt-border);
  border-radius: 8px;
  padding: 12px 14px;
  background: var(--wt-bg-card);
  display: grid;
  gap: 10px;
}
.flow-step-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.flow-step-title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--wt-text-primary);
  font-size: 14px;
}
.flow-step-index {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--wt-info-bg);
  color: var(--wt-primary);
  font-size: 12px;
}
.flow-step-ops {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.flow-step-body {
  display: grid;
  gap: 6px;
}
.flow-comment-label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.flow-comment-label {
  color: var(--wt-text-secondary);
  font-size: 13px;
}
</style>
