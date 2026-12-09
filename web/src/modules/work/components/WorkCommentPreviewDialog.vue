<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { createApiClient } from '../../../shared/api/http.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import ResourceEmptyState from '../../../shared/ui/resource/ResourceEmptyState.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourceStatusBadge from '../../../shared/ui/resource/ResourceStatusBadge.vue';
import { formatPublicationTime as formatTime } from '../../publication/dateTime.js';

const props = defineProps({ work: Object });
const emit = defineEmits(['close', 'manage']);
const api = createApiClient();
const preview = ref(null), loading = ref(false), error = ref('');
let sequence = 0;
const comments = computed(() => {
  if (!preview.value) return [];
  const { pinned, items } = preview.value;
  return pinned ? [pinned, ...items.filter(comment => comment.id !== pinned.id)] : items;
});
async function load(id) {
  const request = ++sequence;
  preview.value = null;
  error.value = '';
  loading.value = Boolean(id);
  if (!id) return;
  try {
    const data = await api.get(`/work/${id}/comment-preview`);
    if (request === sequence) preview.value = data;
  } catch (e) {
    if (request === sequence) error.value = e.message;
  } finally {
    if (request === sequence) loading.value = false;
  }
}
watch(() => props.work?.id, load, { immediate: true });
onBeforeUnmount(() => { sequence++; });
</script>

<template>
  <ResourceOverlay :visible="Boolean(work)" title="评论速览" @update:visible="emit('close')">
    <p v-if="work" class="work-comment-preview-title">{{ work.title }}</p>
    <template #alert>
      <FeedbackAlert v-if="error" theme="error" :message="error">
        <t-button variant="text" @click="load(work.id)">重试</t-button>
      </FeedbackAlert>
    </template>
    <t-loading v-if="!error && loading" text="正在加载评论" />
    <ul v-else-if="!error && comments.length" class="work-comment-preview-list">
      <li v-for="comment in comments" :key="comment.id">
        <div class="work-comment-preview-meta">
          <strong>{{ comment.author_name }}</strong>
          <ResourceStatusBadge v-if="comment.is_pinned || comment.id === preview.pinned?.id" label="已置顶" tone="info" />
          <time v-if="comment.commented_at" :datetime="comment.commented_at">{{ formatTime(comment.commented_at) }}</time>
        </div>
        <div class="work-comment-preview-content">{{ comment.content }}</div>
      </li>
    </ul>
    <ResourceEmptyState v-else-if="!error" title="暂无已同步的评论" />
    <template #footer>
      <t-button theme="default" variant="outline" @click="emit('close')">关闭</t-button>
      <t-button @click="emit('manage')">去评论管理</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.work-comment-preview-title { margin: 0 0 12px; color: var(--wt-text-primary); overflow-wrap: anywhere; }
.work-comment-preview-list { list-style: none; margin: 0; padding: 0; }
.work-comment-preview-list > li { padding: 12px 0; border-top: 1px solid var(--wt-border); }
.work-comment-preview-meta { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.work-comment-preview-meta strong { color: var(--wt-text-primary); font-weight: 400; overflow-wrap: anywhere; }
.work-comment-preview-meta time { color: var(--wt-text-tertiary); font-size: var(--wt-font-size-table); }
.work-comment-preview-content { margin-top: 4px; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
