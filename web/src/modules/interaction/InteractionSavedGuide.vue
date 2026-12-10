<script setup>
import { computed, ref } from 'vue'
import { createSessionClient } from '../../shared/api/session.js'
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue'
import { feedback } from '../../shared/ui/feedback/index.js'
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue'
import { createInteractionTaskClient, interactionTaskActions } from './InteractionTask.js'

const props = defineProps({ task: { type: Object, required: true }, actor: { type: Object, required: true } })
const emit = defineEmits(['close'])
const client = createInteractionTaskClient(), session = createSessionClient()
const busy = ref(false), failed = ref(false), error = ref('')
const mayStart = (task, actor) => interactionTaskActions(task, actor).some(action => action.key === 'start' && !action.disabled)
const ready = computed(() => !failed.value && mayStart(props.task, props.actor))

async function wakeAgent() {
  if (typeof window === 'undefined' || window.__WT_MEDIA_APP__ !== 'desktop') return
  try {
    const { startDesktopLocalAgent } = await import('../../apps/desktop/features/local-agent/init.js')
    await startDesktopLocalAgent()
  } catch {
    feedback.toast.error('本机执行服务启动失败，任务仍在队列中')
  }
}

async function start() {
  if (busy.value || !ready.value) return
  busy.value = true
  let sent = false
  try {
    const [actor, task] = await Promise.all([session.me(), client.get(props.task.id)])
    if (String(task.id) !== String(props.task.id) || String(actor.id) !== String(props.actor.id) ||
        String(task.revision) !== String(props.task.revision) || !mayStart(task, actor)) {
      throw new Error('任务已变化，请返回列表查看')
    }
    sent = true
    await client.control(task.id, 'start', task.revision)
    feedback.toast.info('任务已提交')
    void wakeAgent()
    emit('close')
  } catch (cause) {
    failed.value = true
    error.value = sent ? '执行状态待核对，请返回列表查看' : cause.message || '暂时无法执行，请返回列表查看'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <ResourceOverlay visible title="互动任务已保存" :width="440" :busy="busy" @close="emit('close')">
    <template #alert><FeedbackAlert v-if="error" theme="error" :message="error" /></template>
    <p v-if="!error" class="interaction-saved-message">{{ ready ? '现在执行这条任务？' : '可在互动任务中查看。' }}</p>
    <template #footer>
      <t-button theme="default" :disabled="busy" @click="emit('close')">返回列表</t-button>
      <t-button v-if="ready" theme="primary" :loading="busy" @click="start">立即执行</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.interaction-saved-message { margin: 0; }
</style>
