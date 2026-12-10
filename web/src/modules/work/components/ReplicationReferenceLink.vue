<script setup>
import { computed, ref, watch } from 'vue';
import { createMaterialsClient } from '../../../shared/api/materials.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import { replicationHttpURL, replicationLinks } from '../replication.js';

const props = defineProps({ task: { type: Object, required: true }, material: Boolean });
const emit = defineEmits(['overlay', 'navigate']);
const open = ref(false), materialTitle = ref(''), loading = ref(false), error = ref(''), retry = ref(0);
const links = computed(() => replicationLinks(props.task));
const destination = computed(() => props.material ? links.value.material : links.value.source);
const sourceURL = computed(() => props.material || destination.value ? '' : replicationHttpURL(props.task.source_url));
const title = computed(() => props.material ? '关联素材' : '来源视频');
const label = computed(() => {
  if (props.material) return materialTitle.value || `素材 ${props.task.material_id}`;
  return props.task.reference_title || (destination.value ? `作品 ${props.task.source_work_id}` : '外部视频');
});

watch([open, retry, () => props.task.material_id], async ([visible, _, id], __, onCleanup) => {
  if (!visible || !props.material || !id) return;
  let active = true;
  onCleanup(() => { active = false; });
  materialTitle.value = '';
  error.value = '';
  loading.value = true;
  try {
    const material = await createMaterialsClient().get(id);
    if (active) materialTitle.value = material.title || '';
  } catch (cause) {
    if (active) error.value = cause.message || '素材加载失败';
  } finally {
    if (active) loading.value = false;
  }
});

function show(visible) {
  open.value = visible;
  emit('overlay', visible);
}
function navigate() {
  emit('navigate');
  show(false);
}
</script>

<template>
  <ResourceNameLink v-if="destination || sourceURL" behavior="preview" class="replication-reference-link" :title="label"
    @click="show(true)">{{ label }}</ResourceNameLink>
  <span v-else>—</span>
  <ResourceOverlay v-if="open" visible :title="title" :footer="false" @close="show(false)">
    <template #alert>
      <FeedbackAlert v-if="error" theme="error" :message="error">
        <template #operation><t-button variant="text" size="small" @click="retry++">重试</t-button></template>
      </FeedbackAlert>
    </template>
    <t-loading :loading="loading" size="small">
      <p class="replication-reference-title">{{ label }}</p>
      <ResourceNameLink v-if="destination" as="router-link" :to="destination" @click="navigate">
        {{ material ? '查看素材' : '查看来源作品' }}
      </ResourceNameLink>
      <ResourceNameLink v-else :href="sourceURL" target="_blank" rel="noopener noreferrer">打开来源视频</ResourceNameLink>
    </t-loading>
  </ResourceOverlay>
</template>

<style scoped>
.replication-reference-link { max-width: 100%; }
.replication-reference-link :deep(.resource-name-link__label) { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.replication-reference-title { margin: 0 0 8px; overflow-wrap: anywhere; }
</style>
