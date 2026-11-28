<script setup>
import { nextTick, onMounted, onUnmounted, ref, shallowRef } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { Button, Switch } from 'tdesign-vue-next';

const content = ref(null);
const rows = shallowRef([]);
const follow = ref(true);
const error = ref('');
const name = ref('');
const loaded = ref(false);
let offset = 0;
let fileKey = '';
let timer;
let closed = false;

function bottom() {
  follow.value = true;
  if (content.value) content.value.scrollTop = content.value.scrollHeight;
}

function scrolled() {
  const pane = content.value;
  if (pane && pane.scrollHeight - pane.clientHeight - pane.scrollTop > 10) follow.value = false;
}

function severity(line) {
  return /^\S+ \[(ERROR|WARN)\]/.exec(line)?.[1].toLowerCase();
}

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
      await nextTick();
      if (follow.value) bottom();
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

onMounted(refresh);
onUnmounted(() => { closed = true; clearTimeout(timer); });
</script>

<template>
  <main class="task-log-viewer">
    <header>
      <strong>{{ name || '发布日志' }}</strong>
      <label><Switch :value="follow" @change="value => value ? bottom() : follow = false" /> 自动滚动</label>
      <Button size="small" variant="outline" @click="bottom">回到底部</Button>
    </header>
    <div ref="content" class="log-content" tabindex="0" aria-label="日志内容" @scroll.passive="scrolled">
      <p v-if="error" class="error" role="status">{{ error }}</p>
      <p v-else-if="!rows.length">{{ loaded ? '本机暂无该任务的发布日志' : '正在读取日志…' }}</p>
      <div v-for="(line, index) in rows" :key="index" :class="severity(line)">{{ line }}</div>
    </div>
  </main>
</template>

<style scoped>
.task-log-viewer { height: 100vh; display: flex; flex-direction: column; background: var(--wt-bg-page, #f5f7fa); color: var(--wt-text-primary, #1c2430); }
header { display: flex; align-items: center; gap: 16px; padding: 12px 16px; border-bottom: 1px solid var(--wt-border, #dce1ea); }
header strong { margin-right: auto; }
header label { display: flex; align-items: center; gap: 8px; }
.log-content { flex: 1; overflow: auto; overflow-anchor: none; padding: 12px 16px; font: 13px/1.7 ui-monospace, SFMono-Regular, Consolas, monospace; white-space: pre-wrap; overflow-wrap: anywhere; }
.error { color: #b42318; }
.warn { color: #9c4a07; }
</style>
