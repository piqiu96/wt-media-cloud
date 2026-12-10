<script setup>
import { computed, ref, watch } from 'vue';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import { createPublicationClient } from '../../../shared/api/publication.js';
import { platformLabel } from '../../../shared/utils/platforms.js';

const props = defineProps({ platform: String, categoryName: String, outputName: String, modelValue: String, disabled: Boolean });
const emit = defineEmits(['update:modelValue', 'ready', 'style-change']);
const client = createPublicationClient();
const styles = ref([]), styleKey = ref(''), error = ref(''), loading = ref(false);
const guide = computed(() => styles.value.find(style => style.key === styleKey.value)?.guide || '');
const edited = computed(() => props.modelValue !== guide.value);

const reload = ref(0);
watch([() => props.platform, reload], async ([platform], previous, onCleanup) => {
  emit('ready', false);
  styles.value = [];
  styleKey.value = '';
  if (!platform) return;
  let active = true;
  onCleanup(() => { active = false; });
  loading.value = true;
  error.value = '';
  try {
    const result = await client.copyStyles(platform);
    if (!active) return;
    styles.value = Array.isArray(result?.styles) ? result.styles : [];
    styleKey.value = styles.value.find(style => style.key === result?.default_style)?.key || styles.value[0]?.key || '';
    if (!guide.value) throw new Error('没有可用的文案风格，请重试');
    if (!props.modelValue) emit('update:modelValue', guide.value);
    emit('ready', true);
  } catch (failure) {
    if (active) error.value = failure.message || '暂时无法读取文案风格';
  } finally {
    if (active) loading.value = false;
  }
}, { immediate: true });

function changeStyle(value) {
  const preserveDraft = edited.value;
  styleKey.value = value;
  emit('style-change');
  if (!preserveDraft) emit('update:modelValue', guide.value);
}
</script>

<template>
  <div class="publication-copy-prompt">
    <div class="copy-source"><slot name="source"><strong>{{outputName}}</strong></slot>
      <div>发布平台 <b>{{platformLabel(platform)}}</b><span aria-hidden="true">·</span>类目 <b>{{categoryName}}</b></div>
    </div>
    <slot name="fields"/>
    <div v-if="error" role="alert"><FeedbackAlert theme="error" :message="error" /><t-button size="small" theme="default" @click="reload++">重试加载风格</t-button></div>
    <label>文案风格<t-select :value="styleKey" :loading="loading" :disabled="disabled || !styles.length" :options="styles.map(style => ({ value: style.key, label: style.label }))" @change="changeStyle" /></label>
    <div class="copy-guide">
      <div><strong>文案要求</strong><button v-if="guide && edited" type="button" :disabled="disabled" @click="emit('update:modelValue', guide)">重置</button></div>
      <t-textarea aria-label="文案要求" :value="modelValue" :maxlength="500" indicator :autosize="{ minRows: 2, maxRows: 5 }" :disabled="disabled || loading" @change="emit('update:modelValue', $event)" />
    </div>
  </div>
</template>

<style scoped>
.publication-copy-prompt, .publication-copy-prompt label { display: grid; gap: 8px; }
.publication-copy-prompt { gap:18px; color:var(--wt-text-primary); font-size:13px; }
.copy-source { background:var(--wt-color-bg-subtle); border:1px solid var(--wt-border); border-radius:4px; padding:10px 13px; line-height:22px; overflow-wrap:anywhere; }
.copy-source div { color:var(--wt-text-secondary); }
.copy-source b,.copy-source strong { color:var(--wt-text-primary); font-weight:400; }
.copy-source b { margin-left:4px; }.copy-source span { margin:0 9px; }
.copy-guide { display:grid; gap:8px; }
.copy-guide > div:first-child { display:flex; align-items:center; justify-content:space-between; gap:8px; }
.copy-guide button { border:0; background:transparent; color:var(--wt-primary); cursor:pointer; font:inherit; }
</style>
