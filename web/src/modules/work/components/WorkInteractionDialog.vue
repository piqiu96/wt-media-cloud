<script setup>
import { computed, ref, useId, watch } from 'vue'
import { createSessionClient } from '../../../shared/api/session.js'
import { createWorkClient } from '../../../shared/api/work.js'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import FormError from '../../../shared/ui/feedback/FormError.vue'
import ResourceForm from '../../../shared/ui/resource/ResourceForm.vue'
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue'
import { canRunLocalAgent } from '../../../utils.js'
import { vField } from '../../interaction/CommentsField.js'
import InteractionSavedGuide from '../../interaction/InteractionSavedGuide.vue'
import InteractionTemplatePicker from '../../interaction/InteractionTemplatePicker.vue'
import { createInteractionTaskClient, interactionActionLabels, interactionLimits, isInteractionID, workInteractionReason } from '../../interaction/InteractionTask.js'
import { buildWorkInteractionInput, quickInteractionActions } from '../workInteraction.js'

const props = defineProps({ work: Object, visible: Boolean, actor: Object })
const emit = defineEmits(['update:visible', 'saved'])
const session = createSessionClient(), works = createWorkClient(), client = createInteractionTaskClient()
const draft = ref({ actions: ['first_comment'], content: '', pin: false })
const busy = ref(false), error = ref(''), submitted = ref(false), pickingTemplate = ref(false)
const saved = ref(null), savedActor = ref(null), pending = ref(null), pendingSaves = new Map()
const actionsErrorId = `${useId()}-actions`, commentErrorId = `${useId()}-comment`
const canSave = computed(() => canRunLocalAgent(props.actor) && !workInteractionReason(props.work, props.actor))
const options = computed(() => quickInteractionActions(props.work).map(value => ({ value, label: interactionActionLabels[value] })))
const accountOptions = computed(() => [{ label: props.work?.account_name || '原发布账号', value: String(props.work?.media_account_id || '') }])
const wantsComment = computed(() => draft.value.actions.includes('first_comment'))
const actionsError = computed(() => submitted.value && !draft.value.actions.length ? '请选择互动动作' : '')
const commentError = computed(() => submitted.value && wantsComment.value && !draft.value.content.trim() ? '请输入评论正文' : '')
const locked = computed(() => busy.value || !!pending.value)
const target = computed(() => `${props.actor?.id}/${props.work?.id}`)

watch([() => props.visible, target], ([visible, key]) => {
  if (!visible) return
  pending.value = pendingSaves.get(key) || null
  draft.value = pending.value?.draft || { actions: ['first_comment'], content: '', pin: false }
  submitted.value = false
  pickingTemplate.value = false
  error.value = pending.value ? '保存结果待确认，请重试原请求' : ''
}, { immediate: true })

function chooseTemplate(template) {
  if (locked.value) return
  draft.value.content = template.content
  pickingTemplate.value = false
}
function finish() {
  const task = saved.value
  saved.value = null
  emit('update:visible', false)
  emit('saved', task)
}
async function save() {
  if (busy.value || pickingTemplate.value || !canSave.value) return
  submitted.value = true
  error.value = ''
  if (actionsError.value || commentError.value) return
  const original = { id: props.work.id, media_account_id: props.work.media_account_id, platform: props.work.platform }
  const key = target.value
  busy.value = true
  try {
    const [actor, work] = await Promise.all([session.me(), works.get(original.id)])
    if (!props.visible || key !== target.value || String(actor.id) !== String(props.actor?.id) || String(work.id) !== String(original.id)) {
      throw new Error('账号或作品已变化，请重新打开')
    }
    const previous = pending.value
    const requestKey = previous?.payload.request_key || crypto.randomUUID()
    const payload = buildWorkInteractionInput(work, actor, draft.value, requestKey, previous?.original || original)
    // 同一次保存结果不明时复用原请求和内容，避免生成重复互动任务。
    pending.value = previous || { payload, original, draft: { ...draft.value, actions: [...draft.value.actions] } }
    pendingSaves.set(key, pending.value)
    const task = await client.create(pending.value.payload)
    if (!isInteractionID(String(task?.id))) throw new Error('未收到有效任务记录')
    pendingSaves.delete(key)
    if (!props.visible || key !== target.value) return
    pending.value = null
    savedActor.value = actor
    saved.value = task
  } catch (cause) {
    if ([400, 401, 403, 404, 422].includes(cause.status)) pendingSaves.delete(key)
    if (!props.visible || key !== target.value) return
    pending.value = pendingSaves.get(key) || null
    error.value = pending.value ? '保存结果待确认，重试可核对原任务' : cause.message || '保存失败，请重试'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <ResourceOverlay :visible="visible && !saved" title="发起互动" :width="560" :busy="busy"
    @update:visible="emit('update:visible', $event)">
    <template #alert><FeedbackAlert v-if="error" theme="error" :message="error" /></template>
    <ResourceForm v-if="work" @submit="save">
      <t-form-item label="执行账号">
        <t-select :value="String(work.media_account_id || '')" :options="accountOptions" filterable disabled v-field="{ label: '执行账号' }" />
      </t-form-item>
      <t-form-item label="互动动作" required-mark>
        <t-checkbox-group v-model="draft.actions" :options="options" :disabled="locked" aria-label="互动动作"
          :aria-describedby="actionsError ? actionsErrorId : undefined" />
        <FormError :id="actionsErrorId" :message="actionsError" />
      </t-form-item>
      <template v-if="wantsComment">
        <t-form-item label="评论正文" required-mark>
          <t-textarea v-model="draft.content" :maxlength="interactionLimits.content" :disabled="locked"
            v-field="{ label: '评论正文', errorId: commentError ? commentErrorId : '' }" />
          <FormError :id="commentErrorId" :message="commentError" />
        </t-form-item>
        <div class="work-interaction-comment-actions">
          <t-checkbox v-model="draft.pin" :disabled="locked">发送后同时置顶首评</t-checkbox>
          <t-button theme="primary" variant="text" :disabled="locked" @click="pickingTemplate = true">选用评论模板</t-button>
        </div>
      </template>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" :disabled="busy" @click="emit('update:visible', false)">取消</t-button>
      <t-button theme="primary" :loading="busy" :disabled="!canSave" @click="save">{{ pending ? '重试' : '保存' }}</t-button>
    </template>
  </ResourceOverlay>
  <InteractionTemplatePicker v-if="visible && pickingTemplate && work" v-model:visible="pickingTemplate" template-type="first_comment"
    :platform="work.platform" :category-id="String(work.category_id || '')" @select="chooseTemplate" />
  <InteractionSavedGuide v-if="saved" :task="saved" :actor="savedActor" @close="finish" />
</template>

<style scoped>
.work-interaction-comment-actions { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
</style>
