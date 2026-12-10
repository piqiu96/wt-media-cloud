<script setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import { createFilesClient } from '../../../shared/api/files.js';
import { coverCropRect, encodeCoverCrop } from '../coverCrop.js';
import { coverProfileProblem } from '../coverPreparation.js';
import { publicationCropRect, readCoverBitmap, writePublicationCover } from '../publicationCoverEdits.js';

const props = defineProps({
  source: { type: Object, required: true },
  aspect: { type: Array, required: true },
  draftKey: { type: String, required: true },
  slot: { type: String, required: true },
  initialPosition: Object,
  positionOnly: Boolean,
});
const emit = defineEmits(['close', 'saved', 'adjusted', 'busy-change']);
const files = createFilesClient();
const image = shallowRef(null);
const canvas = ref(null);
const position = ref({ ...props.initialPosition || { x: 0.5, y: 0.5 } });
const loading = ref(false);
const saving = ref(false);
const error = ref('');
const crop = computed(() => image.value && coverCropRect(image.value.width, image.value.height, props.aspect, position.value));
let controller;
let drag;
let encodedCrop;

async function load() {
  controller?.abort();
  const request = new AbortController();
  controller = request;
  image.value?.close();
  image.value = null;
  encodedCrop = null;
  loading.value = true;
  error.value = '';
  try {
    const bitmap = await readCoverBitmap(files, props.source, request.signal);
    try {
      if (props.positionOnly) coverCropRect(bitmap.width, bitmap.height, props.aspect);
      else publicationCropRect(bitmap, { aspect: props.aspect }, props.slot.startsWith('baidu-') ? 'baidu' : 'bilibili');
      image.value = bitmap;
    } catch (cause) {
      bitmap.close();
      throw cause;
    }
  } catch (cause) {
    if (!request.signal.aborted) error.value = cause.message || '读取封面失败，请重试';
  } finally {
    if (controller === request) loading.value = false;
  }
}

watch([canvas, crop], () => {
  if (!canvas.value || !crop.value) return;
  const preview = canvas.value;
  const source = image.value;
  const scale = Math.min(1, 960 / Math.max(source.width, source.height));
  preview.width = Math.max(1, Math.round(source.width * scale));
  preview.height = Math.max(1, Math.round(source.height * scale));
  const context = preview.getContext('2d');
  context.drawImage(source, 0, 0, preview.width, preview.height);
  const horizontal = preview.width / source.width;
  const vertical = preview.height / source.height;
  const { x, y, width, height } = crop.value;
  const left = x * horizontal, top = y * vertical;
  const right = (x + width) * horizontal, bottom = (y + height) * vertical;
  context.fillStyle = 'rgba(0, 0, 0, 0.58)';
  context.fillRect(0, 0, preview.width, top);
  context.fillRect(0, bottom, preview.width, preview.height - bottom);
  context.fillRect(0, top, left, bottom - top);
  context.fillRect(right, top, preview.width - right, bottom - top);
  context.strokeStyle = '#fff';
  context.lineWidth = 2;
  context.strokeRect(left, top, right - left, bottom - top);
}, { flush: 'post' });

function startDrag(event) {
  if (saving.value || drag || event.button !== 0) return;
  const { width, height } = canvas.value.getBoundingClientRect();
  drag = {
    id: event.pointerId,
    clientX: event.clientX,
    clientY: event.clientY,
    x: position.value.x,
    y: position.value.y,
    availableX: width * (1 - crop.value.width / image.value.width),
    availableY: height * (1 - crop.value.height / image.value.height),
  };
  canvas.value.setPointerCapture(drag.id);
}
function moveDrag(event) {
  if (saving.value || drag?.id !== event.pointerId) return;
  const clamp = value => Math.max(0, Math.min(1, value));
  position.value = {
    x: drag.availableX ? clamp(drag.x + (event.clientX - drag.clientX) / drag.availableX) : drag.x,
    y: drag.availableY ? clamp(drag.y + (event.clientY - drag.clientY) / drag.availableY) : drag.y,
  };
}
function endDrag(event) {
  if (drag?.id === event.pointerId) drag = null;
}

async function save() {
  if (!crop.value || saving.value) return;
  if (props.positionOnly) {
    emit('adjusted', { ...position.value });
    return;
  }
  const request = controller;
  const { draftKey, slot, aspect } = props;
  const current = () => !request.signal.aborted && draftKey === props.draftKey && slot === props.slot;
  saving.value = true;
  error.value = '';
  const rect = crop.value;
  const cropKey = `${rect.x}:${rect.y}`;
  try {
    if (encodedCrop?.key !== cropKey) {
      const blob = await encodeCoverCrop(image.value, rect, aspect);
      if (!current()) return;
      encodedCrop = { key: cropKey, blob };
    }
    const file = await writePublicationCover(draftKey, slot, current, () => files.savePublicationCrop(draftKey, slot, encodedCrop.blob));
    if (!current()) return;
    if (!file?.id || !file.resource_path) throw new Error('裁切封面未保存，请重试');
    const problem = coverProfileProblem(file, { aspect }, slot.startsWith('baidu-') ? 'baidu' : 'bilibili');
    if (problem) throw new Error(problem);
    emit('saved', file);
  } catch (cause) {
    if (current()) error.value = cause.message || '保存裁切封面失败，请重试';
  } finally {
    saving.value = false;
  }
}

onMounted(load);
watch(() => [props.source, props.aspect.join(':'), props.draftKey, props.slot], () => {
  position.value = { ...props.initialPosition || { x: 0.5, y: 0.5 } };
  load();
}, { flush: 'sync' });
watch(saving, value => emit('busy-change', value), { flush: 'sync' });
onBeforeUnmount(() => {
  controller?.abort();
  image.value?.close();
  if (saving.value) emit('busy-change', false);
});
</script>

<template>
  <ResourceOverlay
    :visible="true" form-actions :title="`${positionOnly ? '调整裁切' : '裁剪封面'} · ${aspect.join(':')}`" :width="640" :busy="saving"
    @update:visible="!$event && emit('close')"
  >
    <template #alert><FeedbackAlert v-if="error" theme="error" :message="error" /></template>
    <p v-if="loading" role="status">正在读取原图…</p>
    <t-button v-else-if="!image" variant="outline" @click="load">重新读取原图</t-button>
    <template v-else>
      <p class="crop-hint">拖动图片调整取景</p>
      <canvas
        ref="canvas" class="crop-preview" role="img" aria-label="封面裁剪预览"
        @pointerdown="startDrag" @pointermove="moveDrag" @lostpointercapture="endDrag"
      />
      <div v-if="crop.width < image.width" class="crop-position">
        <span>水平位置</span><t-slider v-model="position.x" :min="0" :max="1" :step="0.01" :disabled="saving" aria-label="水平位置" />
      </div>
      <div v-if="crop.height < image.height" class="crop-position">
        <span>垂直位置</span><t-slider v-model="position.y" :min="0" :max="1" :step="0.01" :disabled="saving" aria-label="垂直位置" />
      </div>
    </template>
    <template #footer>
      <t-button variant="outline" :disabled="saving" @click="emit('close')">取消</t-button>
      <t-button theme="primary" :loading="saving" :disabled="!image" @click="save">确认裁剪</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.crop-hint { margin: 0 0 8px; color: var(--wt-text-secondary); }
.crop-preview { display: block; width: auto; height: auto; max-width: 100%; max-height: 48vh; margin: 0 auto; cursor: move; touch-action: none; }
.crop-position { display: flex; align-items: center; gap: 12px; margin-top: 8px; }
.crop-position .t-slider { flex: 1; }
</style>
