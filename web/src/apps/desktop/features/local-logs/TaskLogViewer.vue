<script setup>
import { computed, onUnmounted, ref, shallowRef } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import ResourceLogViewer from '../../../../shared/ui/resource/ResourceLogViewer.vue';
import { parsePlainLogLine } from '../../../../shared/ui/resource/logEntries.js';

const rows = shallowRef([]);
const error = ref('');
const name = ref('');
const loaded = ref(false);
let offset = 0;
let fileKey = '';
let timer;
let closed = false;

const entries = computed(() => rows.value.map(parsePlainLogLine));

async function refresh() {
  let delay = 2000;
  try {
    const data = await invoke('local_task_log_read', { offset, fileKey });
    if (closed) return;
    error.value = '';
    loaded.value = true;
    name.value = data.name;
    offset = data.offset;
    fileKey = data.file_key;
    if (data.reset || data.lines.length) {
      rows.value = data.reset ? data.lines : rows.value.concat(data.lines);
    }
    if (data.has_more && data.lines.length) delay = 0;
  } catch (cause) {
    if (closed) return;
    rows.value = [];
    offset = 0;
    fileKey = '';
    error.value = cause?.message || String(cause);
  } finally {
    if (!closed) timer = setTimeout(refresh, delay);
  }
}

void refresh();
onUnmounted(() => { closed = true; clearTimeout(timer); });
</script>

<template>
  <main class="task-log-viewer">
    <header class="task-log-viewer__header">
      <strong class="task-log-viewer__title">{{ name || '发布日志' }}</strong>
    </header>
    <section class="task-log-viewer__body">
      <ResourceLogViewer
        :entries="entries"
        :loading="!loaded"
        :error="error"
        empty-text="本机暂无该任务的发布日志"
        streaming
        copy-label="复制日志"
        copy-success-message="日志已复制"
      />
    </section>
  </main>
</template>

<style scoped>
.task-log-viewer {
  height: 100vh;
  height: 100dvh;
  display: flex;
  flex-direction: column;
  background: var(--wt-bg-page);
  color: var(--wt-text-primary);
  min-width: 0;
}

.task-log-viewer__header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 20px;
  border-bottom: 1px solid var(--wt-border);
  background: var(--wt-bg-card);
  flex: none;
}

.task-log-viewer__title {
  font-size: 15px;
  font-weight: 600;
  color: var(--wt-text-primary);
}

.task-log-viewer__body {
  flex: 1 1 auto;
  min-height: 0;
  padding: 16px 20px;
  display: flex;
  flex-direction: column;
}
</style>
