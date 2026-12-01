<script setup>
import { computed, ref, watch } from 'vue';
import Overlay from './PrototypeOverlay.vue';
import CopyPromptEditor from './CopyPromptEditor.vue';
import { copyDraft, copyFieldLabel } from './copyPrompt.js';
import { suggestionFields } from './batchContentActions.js';
import { demoValues, fingerprint } from './content.js';

const props = defineProps({ visible: Boolean, row: Object, asset: Object });
const emit = defineEmits(['update:visible', 'adopt']);
const available = computed(() => props.row ? suggestionFields(props.row) : []);
const fields = ref([]);
const prompt = ref(copyDraft());
const results = ref([]);
const error = ref('');
const generation = ref(0);
const sourceKey = computed(() => props.row && JSON.stringify([props.row.candidateId, fingerprint(props.row), props.asset?.title, available.value]));
watch([() => props.visible, sourceKey], () => {
  if (!props.visible || !props.row) return;
  fields.value = available.value.filter(field => ['title', 'description'].includes(field));
  prompt.value = copyDraft(props.row.platform);
}, { immediate: true });
watch([fields, prompt], () => {
  results.value = [];
  generation.value = 0;
  error.value = '';
}, { deep: true, flush: 'sync' });

function generate() {
  if (!props.asset) { error.value = '所选成片已不可用，请关闭并重新选择成片。'; return; }
  const { style, instruction } = prompt.value;
  const values = demoValues(props.row, style, instruction, props.asset.title, generation.value);
  results.value = available.value.filter(field => fields.value.includes(field)).map(field => ({
    field, value: values[field], original: props.row[field], version: props.row.fieldVersions?.[field] || 0, adopted: false,
  }));
  generation.value++;
  error.value = '';
}
function adopt(result) {
  if (props.row[result.field] !== result.original || (props.row.fieldVersions?.[result.field] || 0) !== result.version) {
    error.value = '当前字段已被修改，请重新生成后采用。';
    return;
  }
  emit('adopt', result.field, result.value);
  result.adopted = true;
}
</script>
<template>
  <Overlay :visible="visible" title="AI 填写发布文案" :width="680" @update:visible="emit('update:visible', $event)">
    <div v-if="visible && row" class="copy-dialog">
      <CopyPromptEditor v-model="prompt" :platform="row.platform" :category="row.category" :source-name="asset?.title || '成片不可用'">
        <template #fields>
          <div class="copy-fields" role="group" aria-label="生成字段"><strong>生成字段</strong>
            <t-checkbox-group v-model="fields"><t-checkbox v-for="field in available" :key="field" :value="field">{{ copyFieldLabel(row.platform, field) }}</t-checkbox></t-checkbox-group>
          </div>
        </template>
      </CopyPromptEditor>
      <t-alert v-if="error" theme="warning" :message="error" role="alert" />
      <section v-if="results.length" class="copy-results" aria-label="生成结果">
        <header><strong>生成结果</strong><small>{{ results.length }} 个字段</small></header>
        <div class="copy-result-list">
          <div v-for="result in results" :key="result.field" class="copy-result">
            <span>{{ copyFieldLabel(row.platform, result.field) }}</span><p>{{ result.value }}</p>
            <button type="button" class="copy-adopt" :disabled="result.adopted" @click="adopt(result)">{{ result.adopted ? '已采用' : '采用' }}</button>
          </div>
        </div>
      </section>
    </div>
    <template #footer>
      <t-button class="copy-close" theme="default" variant="outline" @click="emit('update:visible', false)">关闭</t-button>
      <t-button class="copy-generate" :disabled="!fields.length || !prompt.instruction.trim()" @click="generate">{{ generation ? '重新生成' : '生成文案' }}</t-button>
    </template>
  </Overlay>
</template>
<style scoped>
.copy-dialog { display:grid; gap:16px; color:var(--wt-color-text-primary); font-size:14px; }
.copy-fields { display:grid; gap:9px; }
.copy-fields strong,.copy-results strong { font-size:13px; font-weight:600; }
.copy-fields :deep(.t-checkbox-group) { display:flex; flex-wrap:wrap; gap:8px 20px; }
.copy-fields :deep(.t-checkbox) { margin:0; }
.copy-results { border-top:1px solid var(--wt-color-border); padding-top:14px; }
.copy-results header { display:flex; justify-content:space-between; align-items:center; gap:8px; margin-bottom:8px; }
.copy-results small,.copy-result > span { color:var(--wt-color-text-secondary); font-size:13px; }
.copy-result-list { border:1px solid var(--wt-color-border); border-radius:5px; }
.copy-result { display:grid; grid-template-columns:76px minmax(0,1fr) auto; align-items:center; gap:12px; padding:12px; min-height:52px; box-sizing:border-box; }
.copy-result + .copy-result { border-top:1px solid var(--wt-color-border); }
.copy-result p { margin:0; line-height:22px; white-space:pre-wrap; overflow-wrap:anywhere; }
.copy-adopt { min-width:34px; padding:3px; border:0; background:transparent; color:var(--wt-color-primary); font:inherit; cursor:pointer; }
.copy-adopt:hover:not(:disabled) { text-decoration:underline; }
.copy-adopt:disabled { color:var(--wt-color-text-secondary); cursor:default; }
.copy-close.t-button,.copy-generate.t-button { height:32px; min-height:32px; padding-inline:14px; }
.copy-close.t-button { background:var(--wt-color-bg-container); border-color:var(--wt-color-border-control); }
@media(max-width:500px){ .copy-result { grid-template-columns:minmax(0,1fr) auto; gap:4px 10px; } .copy-result > span { grid-column:1 / -1; } }
</style>
