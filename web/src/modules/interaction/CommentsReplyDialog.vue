<script setup>
import { computed, ref, watch } from 'vue'
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue'
import FormError from '../../shared/ui/feedback/FormError.vue'
import ResourceForm from '../../shared/ui/resource/ResourceForm.vue'
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue'
import { vField } from './CommentsField.js'
import { createCommentsClient } from './CommentsApi.js'
import InteractionTemplatePicker from './InteractionTemplatePicker.vue'

const maxReplyLength = 1000
const props = defineProps({
  targets: { type: Array, required: true },
  actor: { type: Object, default: null },
  busy: Boolean,
  pending: { type: Object, default: null },
  error: { type: String, default: '' },
})
const emit = defineEmits(['close', 'save'])
const client = createCommentsClient()
const content = ref('')
const pinReply = ref(false)
const fieldError = ref('')
const draft = ref('')
const draftError = ref('')
const drafting = ref(false)
const pickingTemplate = ref(false)
const uncertain = computed(() => Boolean(props.pending))
const locked = computed(() => props.busy || uncertain.value || drafting.value || pickingTemplate.value)
const first = computed(() => props.targets[0])

watch(() => props.pending, (pending) => {
  if (!pending) return
  content.value = pending.content
  pinReply.value = pending.pin_reply === true
}, { immediate: true })

async function generateDraft() {
  if (locked.value) return
  drafting.value = true
  draftError.value = ''
  try {
    const data = await client.aiDraft(first.value.id)
    if (!data.content?.trim()) throw new Error('未生成可用的回复草稿，请重试')
    draft.value = data.content
  } catch (error) {
    draftError.value = error.message
  } finally {
    drafting.value = false
  }
}

function adoptDraft() {
  content.value = draft.value
  draft.value = ''
  fieldError.value = ''
}

function insertTemplate(template) {
  content.value = [content.value, template.content].filter(Boolean).join('\n')
  fieldError.value = ''
  pickingTemplate.value = false
}

function save() {
  if (props.pending && !props.busy) {
    emit('save')
    return
  }
  if (locked.value) return
  const text = content.value.trim()
  fieldError.value = text ? '' : '请输入回复内容'
  if ([...text].length > maxReplyLength) fieldError.value = `回复内容不能超过 ${maxReplyLength} 个字符`
  if (!fieldError.value) emit('save', { content: text, pin_reply: pinReply.value })
}
</script>

<template>
  <ResourceOverlay :visible="true" :title="targets.length === 1 ? '回复评论' : '批量回复'" :busy="locked" form-actions @close="emit('close')">
    <template #alert>
      <FeedbackAlert v-if="error || draftError" theme="error" :message="[error, draftError].filter(Boolean).join('；')" />
    </template>
    <p v-if="targets.length === 1" class="comment-reply-context">{{ first.content ? `${first.author_name}：${first.content}` : `评论 ${first.id}` }}</p>
    <p v-else class="comment-reply-context">已选 {{ targets.length }} 条评论，将发送相同回复</p>
    <ResourceForm>
      <t-form-item required-mark>
        <template #label>
          <span class="comment-reply-label">回复内容
            <span class="comment-reply-label-actions">
              <t-button theme="primary" variant="text" size="small" aria-label="选用评论模板" :disabled="locked" @click="pickingTemplate = true">选用评论模板</t-button>
              <t-button theme="primary" variant="text" size="small" aria-label="生成 AI 草稿" :disabled="busy || uncertain || pickingTemplate" :loading="drafting" @click="generateDraft">生成 AI 草稿</t-button>
            </span>
          </span>
        </template>
        <t-textarea
          v-model="content" :autosize="{ minRows: 4, maxRows: 8 }" :disabled="locked" v-field="{ label: '回复内容', errorId: fieldError ? 'comment-reply-error' : '' }" @change="fieldError = ''"
        />
        <FormError id="comment-reply-error" :message="fieldError" />
      </t-form-item>
      <t-form-item v-if="draft" label="AI 草稿">
        <div class="comment-reply-context">{{ draft }}</div>
        <t-button variant="outline" size="small" :disabled="locked" @click="adoptDraft">采用草稿</t-button>
      </t-form-item>
      <t-form-item :label-width="0">
        <t-checkbox v-model="pinReply" :disabled="locked">同时置顶</t-checkbox>
      </t-form-item>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" variant="base" :disabled="locked" @click="emit('close')">取消</t-button>
      <t-button theme="primary" :disabled="drafting || pickingTemplate" :loading="busy" @click="save">{{ pending ? '重试' : '保存' }}</t-button>
    </template>
  </ResourceOverlay>
  <InteractionTemplatePicker v-if="pickingTemplate" v-model:visible="pickingTemplate" template-type="reply"
    :platform="first?.platform || ''" :category-id="String(first?.category_id || '')" @select="insertTemplate" />
</template>

<style scoped>
.comment-reply-label { display: inline-flex; align-items: center; justify-content: space-between; gap: 4px; width: calc(100% - 12px); white-space: nowrap; }
.comment-reply-label-actions { display: inline-flex; align-items: center; gap: 4px; }
.comment-reply-context { margin: 0 0 16px; overflow-wrap: anywhere; white-space: pre-wrap; }
</style>
