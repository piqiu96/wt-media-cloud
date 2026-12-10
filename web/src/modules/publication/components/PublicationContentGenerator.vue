<script setup>
import { computed, ref, toRef } from 'vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import PublicationCopyPrompt from './PublicationCopyPrompt.vue';
import { createPublicationClient } from '../../../shared/api/publication.js';
import { createSessionClient } from '../../../shared/api/session.js';
import { usePublicationGeneration } from '../usePublicationGeneration.js';
import { platformGenerationFields } from '../platformContent.js';
const props = defineProps({ context: { type: Object, required: true }, values: { type: Object, required: true }, outputName: String, categoryName: String, template: Boolean, disabled: Boolean });
const emit = defineEmits(['adopt']);
const labels = computed(() => platformGenerationFields(props.context.platform));
const fields = computed(() => Object.keys(labels.value).filter(field => props.template || field !== 'cover_title'));
const client = createPublicationClient(), session = createSessionClient();
const styleReady = ref(false);
const { visible, selected, instruction, busy, error, suggestion, stage, start, cancel, invalidate, canAdopt, apply } = usePublicationGeneration({ context: toRef(props, 'context'), values: toRef(props, 'values'), fields, disabled: toRef(props, 'disabled'), generate: client.generate, getIdentity: async () => String((await session.me()).id), adopt: (field, value) => emit('adopt', field, value) });
function open() {
  if (props.disabled) return;
  selected.value = fields.value.filter(field => ['title', 'description'].includes(field));
  instruction.value = ''; styleReady.value = false; visible.value = true;
}
</script>
<template>
  <t-button class="publication-copy-trigger" theme="default" variant="outline" :disabled="disabled" @click="open">AI 填写</t-button>
  <ResourceOverlay :visible="visible" title="AI 填写发布文案" :width="680" @update:visible="visible = $event">
    <template #alert><FeedbackAlert v-if="error" theme="error" :message="error" /></template>
    <div class="publication-generation">
      <PublicationCopyPrompt v-if="visible" v-model="instruction" :platform="context.platform" :category-name="categoryName" :output-name="outputName" :disabled="busy" @ready="styleReady=$event" @style-change="invalidate">
        <template #fields><div class="copy-option-group"><strong>生成字段</strong><t-checkbox-group v-model="selected" :disabled="busy" :options="fields.map(value => ({ value, label: labels[value] }))" /></div></template>
      </PublicationCopyPrompt>
      <p v-if="busy" role="status">{{ stage }}</p>
      <section v-if="suggestion" class="publication-suggestion" aria-label="生成结果">
        <header><strong>生成结果</strong><small>{{Object.keys(suggestion).length}} 个字段</small></header>
        <div class="copy-result-list"><div v-for="(item,field) in suggestion" :key="field" class="copy-result">
          <span>{{ labels[field] }}</span><p>{{ item.value || (field === 'description' && context.platform === 'bilibili' ? '不填写简介' : '不添加话题') }}</p>
          <button type="button" :disabled="!canAdopt(field) || busy" @click="apply(field)">{{ item.adopted ? '已采用' : canAdopt(field) ? '采用' : '请重新生成' }}</button>
        </div></div>
      </section>
    </div>
    <template #footer>
      <t-button theme="default" variant="outline" @click="visible = false">关闭</t-button>
      <t-button v-if="busy" theme="default" variant="outline" @click="cancel">停止生成</t-button>
      <t-button :loading="busy" :disabled="disabled || !selected.length || !styleReady || !instruction.trim()" @click="start">{{ suggestion ? '重新生成' : '生成文案' }}</t-button>
    </template>
  </ResourceOverlay>
</template>
<style scoped>
.publication-generation { display: flex; flex-direction: column; gap: 16px; }
.publication-generation > p { margin: 0; color: var(--wt-text-secondary); line-height: 1.6; }
.publication-generation label { display: flex; flex-direction: column; gap: 8px; color: var(--wt-text-primary); font-size: var(--wt-font-size-body); font-weight: 400; line-height: var(--wt-line-height-table); }
.publication-copy-trigger.t-button { height:32px; min-height:32px; color:var(--wt-primary); background:var(--wt-color-bg-container); border-color:var(--wt-primary); }
.copy-option-group { display:grid; gap:9px; }.copy-option-group :deep(.t-checkbox-group) { display:flex; flex-wrap:wrap; gap:8px 18px; }
.copy-option-group :deep(.t-checkbox){margin:0; flex-direction:row; align-items:center;}
.publication-suggestion { border-top:1px solid var(--wt-border); padding-top:14px; color:var(--wt-text-primary); }
.publication-suggestion header { display:flex; align-items:center; justify-content:space-between; margin-bottom:8px; }
.publication-suggestion small,.copy-result > span { color:var(--wt-text-secondary); font-size:13px; }
.copy-result-list { border:1px solid var(--wt-border); border-radius:4px; }
.copy-result { display:grid; grid-template-columns:76px minmax(0,1fr) auto; align-items:center; gap:12px; min-height:52px; padding:12px; box-sizing:border-box; }
.copy-result + .copy-result {border-top:1px solid var(--wt-border);}
.copy-result p {margin:0; white-space:pre-wrap; overflow-wrap:anywhere;}
.copy-result button {padding:4px; border:0; background:transparent; color:var(--wt-primary); font:inherit; cursor:pointer;}
.copy-result button:disabled {color:var(--wt-text-tertiary); cursor:default;}
@media(max-width:500px){.copy-result{grid-template-columns:minmax(0,1fr) auto;gap:4px 8px;}.copy-result>span{grid-column:1/-1;}}
</style>
