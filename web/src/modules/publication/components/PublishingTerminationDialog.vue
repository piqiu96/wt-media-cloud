<script setup>
import { computed, ref, watch } from 'vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourceForm from '../../../shared/ui/resource/ResourceForm.vue';
import { platformLabel } from '../../../shared/utils/platforms.js';
import { publicationTitle } from '../platformContent.js';

const props = defineProps({
  visible: Boolean,
  task: Object,
  busy: Boolean,
});
const emit = defineEmits(['update:visible', 'submit']);
const reason = ref('');
const taskTitle = computed(() => publicationTitle(props.task?.platform, props.task?.content) || '未命名发布任务');
const taskPlatform = computed(() => (props.task?.platform ? platformLabel(props.task.platform) : ''));
const taskAccount = computed(() => props.task?.resources?.account_name || '原发布账号');

watch(() => props.visible, visible => {
  if (visible) reason.value = '';
});
function submit() {
  if (props.busy || !props.task) return;
  const trimmed = reason.value.trim();
  const input = { expected_revision: props.task.revision };
  if (trimmed) input.reason = trimmed;
  emit('submit', input);
}
</script>
<template>
  <ResourceOverlay form-actions :visible="visible" title="终止发布任务" :width="480" :busy="busy" @update:visible="emit('update:visible', $event)">
    <div class="publication-termination">
      <div class="termination-target">
        <strong class="termination-target__title" :title="taskTitle">{{ taskTitle }}</strong>
        <div class="termination-target__meta">
          <t-tag v-if="taskPlatform" size="small" variant="light">{{ taskPlatform }}</t-tag>
          <span class="termination-target__account">{{ taskAccount }}</span>
        </div>
      </div>
      <p class="termination-hint">
        {{ task?.status === 'running' ? '将请求安全停止并关闭窗口，确认未提交后终止任务并释放成片占用。' : '终止后任务不可恢复，成片占用将自动释放。' }}
      </p>
      <ResourceForm @submit="submit">
        <t-form-item label="终止原因">
          <t-input v-model="reason" aria-label="终止原因" placeholder="可补充终止原因" :maxlength="200" :disabled="busy" />
        </t-form-item>
      </ResourceForm>
    </div>
    <template #footer>
      <t-button theme="danger" :loading="busy" @click="submit">确认终止</t-button>
    </template>
  </ResourceOverlay>
</template>
<style scoped>
.publication-termination {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.termination-target {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 14px;
  border: 1px solid var(--wt-border);
  border-radius: 6px;
  background: var(--wt-color-bg-subtle);
}
.termination-target__title {
  font-size: 14px;
  font-weight: 500;
  line-height: 1.45;
  color: var(--wt-text-primary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.termination-target__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.termination-target__account {
  font-size: 12px;
  line-height: 1.4;
  color: var(--wt-text-secondary);
}
.termination-hint {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--wt-text-secondary);
}
</style>
