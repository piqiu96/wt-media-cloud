<script setup>
import { computed, ref, watch } from 'vue';
import { Button } from 'tdesign-vue-next';
import { createWorkClient } from '../../../shared/api/work.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import FileThumbnail from '../../../shared/ui/resource/FileThumbnail.vue';
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue';
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import { platformLabel } from '../../../shared/utils/platforms.js';
import { formatPublicationTime } from '../../publication/dateTime.js';
import { publicWorkURL } from '../publicWorkURL.js';

const props = defineProps({ workId: { type: String, required: true } });
const emit = defineEmits(['close', 'open-detail']);
const client = createWorkClient();
const work = ref(null), error = ref(''), reload = ref(0);
const url = computed(() => publicWorkURL(work.value?.work_url));

watch([() => props.workId, reload], async ([id], _, onCleanup) => {
  work.value = null;
  error.value = '';
  if (!id) return;
  let current = true;
  onCleanup(() => { current = false; });
  try {
    const item = await client.get(id);
    if (current) work.value = item;
  } catch (cause) {
    if (current) error.value = cause?.message || '暂时无法读取作品';
  }
}, { immediate: true });
</script>

<template>
  <ResourceOverlay :visible="!!workId" title="作品预览" :width="640" form-actions @update:visible="!$event && emit('close')">
    <template #alert>
      <FeedbackAlert v-if="error" theme="error" :message="error">
        <template #operation><Button variant="text" @click="reload++">重新读取</Button></template>
      </FeedbackAlert>
    </template>
    <p v-if="!error && !work" role="status">正在读取作品…</p>
    <ResourceDescriptions v-else-if="!error">
      <t-descriptions-item label="标题" full>{{ work.title || '—' }}</t-descriptions-item>
      <t-descriptions-item v-if="work.cover_resource_path || work.platform_cover_url" label="封面" full>
        <FileThumbnail class="work-preview-cover" :preferred-src="work.platform_cover_url" :thumbnail-url="work.cover_thumbnail_url" :src="work.cover_resource_path" />
      </t-descriptions-item>
      <t-descriptions-item label="平台">{{ platformLabel(work.platform) }}</t-descriptions-item>
      <t-descriptions-item label="平台作品 ID">{{ work.platform_work_id || '—' }}</t-descriptions-item>
      <t-descriptions-item label="发布时间">{{ formatPublicationTime(work.published_at) }}</t-descriptions-item>
      <t-descriptions-item v-if="url" label="公开链接" full>
        <ResourceNameLink as="a" :href="url" target="_blank" rel="noopener noreferrer">{{ url }}</ResourceNameLink>
      </t-descriptions-item>
    </ResourceDescriptions>
    <template #footer>
      <Button theme="default" variant="outline" @click="emit('close')">关闭</Button>
      <Button theme="primary" :disabled="!work" @click="emit('open-detail')">查看作品详情</Button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.work-preview-cover { width: 144px; max-width: 100%; height: 90px; }
</style>
