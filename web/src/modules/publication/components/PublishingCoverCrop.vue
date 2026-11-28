<script setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import { createFilesClient } from '../../../shared/api/files.js';
import { createImageClient } from '../../../shared/api/image.js';
import { createImageUpload } from '../../image/uploadImage.js';
import { coverCropRect, encodeCoverCrop } from '../coverCrop.js';

const props = defineProps({ source: { type: Object, required: true }, aspect: { type: Array, required: true }, category: String });
const emit = defineEmits(['close', 'saved']);
const files = createFilesClient();
const upload = createImageUpload(files, createImageClient());
const image = shallowRef(null);
const canvas = ref(null);
const position = ref({ x: 0.5, y: 0.5 });
const loading = ref(false);
const saving = ref(false);
const error = ref('');
const crop = computed(() => image.value && coverCropRect(image.value.width, image.value.height, props.aspect, position.value));
const controller = new AbortController();
let drag;
let encodedCrop = '';

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const data = await files.readImage(props.source, { signal: controller.signal });
    if (controller.signal.aborted) return;
    const bitmap = await createImageBitmap(new Blob([data]));
    if (controller.signal.aborted) {
      bitmap.close();
      return;
    }
    try {
      coverCropRect(bitmap.width, bitmap.height, props.aspect);
      image.value = bitmap;
    } catch (cause) {
      bitmap.close();
      throw cause;
    }
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message || '读取封面失败，请重试';
  } finally {
    loading.value = false;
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
  saving.value = true;
  error.value = '';
  const rect = crop.value;
  const cropKey = `${rect.x}:${rect.y}`;
  try {
    const name = `${Array.from(props.source.name || '发布封面').slice(0, 60).join('')} · ${props.aspect.join('比')}裁剪`;
    if (encodedCrop !== cropKey) {
      const blob = await encodeCoverCrop(image.value, rect, props.aspect);
      if (controller.signal.aborted) return;
      const filename = `发布封面 · ${props.aspect.join('比')}裁剪.jpeg`;
      upload.reset(new File([blob], filename, { type: 'image/jpeg' }));
      encodedCrop = cropKey;
    }
    const asset = await upload.save({ name, allow_as_cover: true, allow_as_background: false, category_ids: [props.category] });
    if (!controller.signal.aborted) emit('saved', asset);
  } catch (cause) {
    if (!controller.signal.aborted) error.value = cause.message || '保存裁剪封面失败，请重试';
  } finally {
    saving.value = false;
  }
}

onMounted(load);
onBeforeUnmount(() => {
  controller.abort();
  image.value?.close();
});
</script>

<template>
  <ResourceOverlay
    :visible="true" form-actions :title="`裁剪封面 · ${aspect.join(':')}`" :width="640" :busy="saving"
    @update:visible="!$event && emit('close')"
  >
    <FeedbackAlert v-if="error" theme="error" :message="error" />
    <p v-if="loading" role="status">正在读取原图…</p>
    <t-button v-else-if="!image" variant="outline" @click="load">重新读取原图</t-button>
    <template v-else>
      <p class="crop-hint">拖动图片调整取景</p>
      <canvas
        ref="canvas" class="crop-preview" role="img" aria-label="封面裁剪预览"
        @pointerdown="startDrag" @pointermove="moveDrag" @lostpointercapture="endDrag"
      />
      <label v-if="crop.width < image.width" class="crop-position">
        水平位置 <input v-model.number="position.x" type="range" min="0" max="1" step="0.01" :disabled="saving" />
      </label>
      <label v-if="crop.height < image.height" class="crop-position">
        垂直位置 <input v-model.number="position.y" type="range" min="0" max="1" step="0.01" :disabled="saving" />
      </label>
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
.crop-position input { flex: 1; }
</style>
