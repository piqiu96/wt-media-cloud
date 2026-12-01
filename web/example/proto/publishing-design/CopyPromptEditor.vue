<script setup>
import { computed } from 'vue';
import { copyStyles } from './copyPrompt.js';

const props = defineProps({
  platform: String,
  category: String,
  sourceName: String,
  modelValue: { type: Object, required: true },
});
const emit = defineEmits(['update:modelValue']);
const styles = computed(() => copyStyles(props.platform));
const guide = computed(() => styles.value.find(item => item.label === props.modelValue.style)?.guide || '');
const edited = computed(() => guide.value !== props.modelValue.instruction);

function changeStyle(style) {
  const instruction = edited.value ? props.modelValue.instruction : styles.value.find(item => item.label === style).guide;
  emit('update:modelValue', { style, instruction });
}
function write(instruction) {
  emit('update:modelValue', { ...props.modelValue, instruction });
}
</script>
<template>
  <div class="copy-prompt-editor">
    <div class="copy-source">
      <slot name="source"><strong>{{ sourceName }}</strong></slot>
      <div>发布平台 <b>{{ platform }}</b><span aria-hidden="true">·</span>类目 <b>{{ category }}</b></div>
    </div>
    <slot name="fields" />
    <label class="copy-style">文案风格
      <t-select :value="modelValue.style" :options="styles.map(item => ({ label: item.label, value: item.label }))" :popup-props="{ attach: 'body', zIndex: 5500 }" @change="changeStyle" />
    </label>
    <div class="copy-guide">
      <div class="copy-guide-heading"><span>文案要求</span>
        <button v-if="edited" type="button" class="copy-guide-reset" @click="write(guide)">重置</button>
      </div>
      <textarea aria-label="文案要求" :value="modelValue.instruction" maxlength="500" rows="2" @input="write($event.target.value)" />
      <small>{{ modelValue.instruction.length }}/500</small>
    </div>
  </div>
</template>
<style scoped>
.copy-prompt-editor { display:grid; gap:18px; min-width:0; color:var(--wt-color-text-primary); font-size:13px; }
.copy-source { padding:10px 13px; background:var(--wt-color-bg-subtle); border:1px solid var(--wt-color-border); border-radius:4px; line-height:22px; overflow-wrap:anywhere; }
.copy-source strong,.copy-source b { color:var(--wt-color-text-primary); font-weight:600; }
.copy-source div { color:var(--wt-color-text-secondary); }
.copy-source b { margin-left:5px; }
.copy-source span { margin:0 9px; }
.copy-prompt-editor .copy-style,.copy-guide { display:grid; gap:7px; min-width:0; font-weight:500; }
.copy-guide-heading { display:flex; align-items:center; justify-content:space-between; gap:8px; min-height:24px; }
.copy-guide-reset { background:transparent; color:var(--wt-color-primary); border:0; padding:0 4px; font:inherit; cursor:pointer; }
.copy-guide-reset:hover { text-decoration:underline; }
.copy-guide textarea { width:100%; min-height:67px; padding:10px 12px; box-sizing:border-box; border:1px solid var(--wt-color-border-control); border-radius:4px; background:var(--wt-color-bg-container); color:var(--wt-color-text-primary); font:400 14px/22px var(--wt-font-family); resize:vertical; }
.copy-guide textarea:focus { outline:2px solid var(--wt-color-primary); outline-offset:-1px; }
.copy-guide small { text-align:right; margin-top:-5px; color:var(--wt-color-text-secondary); font-size:12px; line-height:16px; font-weight:400; }
</style>
