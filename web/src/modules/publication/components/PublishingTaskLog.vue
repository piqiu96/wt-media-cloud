<script setup>
import { onUnmounted, ref, watch } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { Button, Tooltip } from 'tdesign-vue-next';
import { feedback } from '../../../shared/ui/feedback/index.js';

const props = defineProps({ taskId: { type: String, required: true }, userId: { type: String, required: true } });
const metadata = ref(null);
const hint = ref('正在读取本机日志');
const opening = ref(false);
let generation = 0;
let timer;
const clock = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai', hourCycle: 'h23', hour: '2-digit', minute: '2-digit', second: '2-digit',
});
const args = () => ({ userId: props.userId, taskId: props.taskId });

async function poll(version) {
  try {
    const next = await invoke('local_task_log_metadata', args());
    if (version !== generation) return;
    metadata.value = next;
    hint.value = '本机暂无该任务的发布日志';
  } catch (cause) {
    if (version !== generation) return;
    metadata.value = null;
    hint.value = cause?.message || String(cause);
  } finally {
    if (version === generation) timer = setTimeout(() => poll(version), 2000);
  }
}

async function openLog() {
  if (opening.value || !metadata.value?.exists) return;
  opening.value = true;
  try { await invoke('local_task_log_open', args()); }
  catch (cause) { feedback.toast.error(cause?.message || String(cause)); }
  finally { opening.value = false; }
}

watch(() => [props.taskId, props.userId], () => {
  clearTimeout(timer);
  metadata.value = null;
  hint.value = '正在读取本机日志';
  void poll(++generation);
}, { immediate: true });
onUnmounted(() => { generation++; clearTimeout(timer); });
</script>

<template>
  <span class="task-log-trigger">
    <Tooltip v-if="metadata?.exists" :content="metadata.modified_at ? `最后写入 ${clock.format(new Date(metadata.modified_at))}` : metadata.name">
      <Button size="small" variant="text" :loading="opening" @click="openLog">查看发布日志</Button>
    </Tooltip>
    <Tooltip v-else :content="hint">
      <span tabindex="0" :aria-label="hint"><Button size="small" variant="text" disabled>查看发布日志</Button></span>
    </Tooltip>
  </span>
</template>

<style scoped>
.task-log-trigger { display: inline-flex; align-items: center; }
</style>
