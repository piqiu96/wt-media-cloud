<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue';
import { createFilesClient } from '../../../shared/api/files.js';
import { createImageClient } from '../../../shared/api/image.js';
import FormError from '../../../shared/ui/feedback/FormError.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import PublishingCoverCrop from './PublishingCoverCrop.vue';
import PublishingResourcePicker from './PublishingResourcePicker.vue';
import { coverProfileProblem, emptyCoverConfig, publicationCoverSlot } from '../coverPreparation.js';
import { encodeCenteredCover, recipeForTemplate, renderPublicationCovers, selectPublicationTemplates, writePublicationCover } from '../publicationCoverEdits.js';

const props = defineProps({
  profiles: { type: Array, required: true }, platform: { type: String, required: true },
  configs: { type: Object, default: () => ({}) }, covers: { type: Object, default: () => ({}) },
  output: Object, category: String, draftKey: String, disabled: Boolean,
  groupName: { type: String, default: 'publication' },
});
const emit = defineEmits(['update:config', 'rendered', 'selected', 'busy-change']);
const files = createFilesClient(), images = createImageClient();
const fieldID = useId();
const templates = ref({}), loadingTemplates = ref(false), templateError = ref('');
const templateControls = ref(false), renderErrors = ref({}), directErrors = ref({});
const library = ref(null), crop = ref(null), magnified = ref(null);
const assetFiles = ref({}), directSources = ref({});
const processing = ref(false), generating = ref(false), savingCrop = ref(false);
const attempted = new Set();
let mounted = false, templateRequest, assetRequest, operation;

const configs = computed(() => Object.fromEntries(props.profiles.map(profile => [profile.key, {
  ...emptyCoverConfig(), ...props.configs[profile.key],
}])));
const strategy = computed(() => Object.values(configs.value).some(config => config.method === 'template') ? 'template' : 'image');
const title = computed(() => Object.values(configs.value).find(config => config.title)?.title || '');
const outputCover = computed(() => props.output?.thumbnail?.file_id ? {
  ...props.output.thumbnail, id: String(props.output.thumbnail.file_id),
  metadata: { width: props.output.thumbnail.width, height: props.output.thumbnail.height, format: 'png', ...props.output.thumbnail.metadata },
  origin: 'output', output_id: String(props.output.id), name: '成片封面',
} : null);
const candidates = computed(() => (props.output?.cover_candidates || []).map(candidate => {
  const seconds = Math.floor(candidate.frame_ms / 1000);
  const time = [Math.floor(seconds / 60), seconds % 60].map(value => String(value).padStart(2, '0')).join(':');
  return { ...candidate, id: String(candidate.file_id), origin: 'output', output_id: String(props.output.id),
    name: candidate.origin === 'output_material_cover' ? '原素材封面' : `截帧 ${time}`,
    metadata: { width: candidate.width, height: candidate.height, format: 'png' } };
}));
function outputBackground(config) {
  return config.background_file_id ? candidates.value.find(file => file.id === config.background_file_id) : outputCover.value;
}
function selectCandidate(file) {
  if (strategy.value === 'image') return prepareDirect(file, props.profiles, true);
  patchAll({ background_source: 'output', background_file_id: file.id, background_image_asset_id: '', background_crop: undefined });
}
const sourceKey = file => JSON.stringify([file?.file_id || file?.id, file?.sha256]);
const context = computed(() => JSON.stringify([props.platform, props.category, props.draftKey, props.output?.id, sourceKey(outputCover.value), props.profiles.map(profile => [profile.key, profile.aspect]), strategy.value]));
const templateContext = computed(() => JSON.stringify([props.platform, props.category, props.profiles.map(profile => [profile.key, profile.aspect]), strategy.value]));
const busy = computed(() => processing.value || generating.value || savingCrop.value);
const locked = computed(() => props.disabled || busy.value);
const recipeContext = computed(() => JSON.stringify([context.value, configs.value]));
const backgroundConfig = computed(() => props.profiles.map(activeRecipe).find(config => config.background_mode === 'business'));
const assetIDs = computed(() => [...new Set(props.profiles.map(profile => {
  const config = activeRecipe(profile);
  if (config.background_mode === 'fixed') return chosenTemplate(profile)?.published_config?.imageAssetId;
  return config.background_source === 'image' ? config.background_image_asset_id : '';
}).filter(Boolean).map(String))]);

function update(profile, patch) {
  const previous = configs.value[profile.key];
  const value = { ...previous, ...patch };
  if (JSON.stringify(previous) === JSON.stringify(value)) return;
  emit('update:config', profile, value);
}
function patchAll(patch) {
  for (const profile of props.profiles) update(profile, patch);
}
function selectStrategy(method) {
  if (locked.value || method === strategy.value) return;
  patchAll({ method });
}
function chooseTemplate(profile, id) {
  const template = (templates.value[profile.key] || []).find(row => String(row.id) === String(id));
  if (template) update(profile, { method: 'template', ...recipeForTemplate(template) });
}
function activeRecipe(profile) {
  const config = configs.value[profile.key];
  const fallback = templates.value[profile.key]?.[0];
  return config.template_id || !fallback ? config : { ...config, ...recipeForTemplate(fallback) };
}
function chosenTemplate(profile) {
  return (templates.value[profile.key] || []).find(row => String(row.id) === activeRecipe(profile).template_id);
}
function templateOptions(profile) {
  const options = (templates.value[profile.key] || []).map(row => ({ value: String(row.id), label: row.name }));
  const config = activeRecipe(profile);
  if (config.template_id && !options.some(option => option.value === config.template_id)) {
    options.unshift({ value: config.template_id, label: '已选模板', disabled: true });
  }
  return options;
}
async function loadTemplates() {
  templateRequest?.abort();
  const request = new AbortController();
  templateRequest = request;
  const key = templateContext.value;
  loadingTemplates.value = true;
  templateError.value = '';
  try {
    const result = await selectPublicationTemplates(images, { profiles: props.profiles, category: props.category, platform: props.platform, signal: request.signal });
    if (request.signal.aborted || templateContext.value !== key) return;
    templates.value = result;
    for (const profile of props.profiles) {
      const config = configs.value[profile.key];
      if (!config.template_id && result[profile.key]?.length && !props.disabled && !selectedCover(profile)) {
        chooseTemplate(profile, result[profile.key][0].id);
      }
    }
  } catch (error) {
    if (!request.signal.aborted && templateContext.value === key) templateError.value = error.message || '读取模板失败';
  } finally {
    if (templateRequest === request) loadingTemplates.value = false;
  }
}

function selectedCover(profile) {
  const provided = props.covers[profile.key];
  const id = provided?.file_id || provided?.id || provided?.fileId;
  if (['output', 'cropped_output'].includes(provided?.origin) && provided.output_id &&
      String(provided.output_id) !== outputCover.value?.output_id) return null;
  return id && String(id) !== '0' ? provided : null;
}
function src(file) {
  if (!file?.resource_path) return '';
  try {
    const url = new URL(files.resourceURL(file));
    // 同一草稿槽位可能保留文件 ID 与访问路径，图片必须随内容版本更新。
    if (file.sha256) url.searchParams.set('v', file.sha256);
    return url.href;
  } catch {
    return '';
  }
}
function asSelected(file, source) {
  const id = String(file.id || file.file_id);
  return { ...file, id, file_id: id, ...(source && { origin: source.output_id ? 'cropped_output' : 'publication_crop', output_id: source.output_id }) };
}
function startOperation() {
  const request = new AbortController();
  operation = request;
  return request;
}
async function prepareDirect(source, profiles, replace = false) {
  if (!source || !profiles.length || locked.value || strategy.value !== 'image') return;
  const key = context.value, request = startOperation();
  const current = () => !request.signal.aborted && context.value === key && !props.disabled;
  processing.value = true;
  try {
    await Promise.all(profiles.map(async profile => {
      const expected = selectedCover(profile);
      const stillCurrent = () => current() && sourceKey(expected) === sourceKey(selectedCover(profile));
      attempted.add(profile.key);
      delete directErrors.value[profile.key];
      if (!replace && expected) return;
      try {
        let file = asSelected(source);
        if (coverProfileProblem(source, profile, props.platform)) {
          if (!props.draftKey || !source.resource_path) throw new Error('请选择可读取的封面图片');
          const draft = props.draftKey, slot = publicationCoverSlot(props.platform, profile);
          const blob = await encodeCenteredCover(files, source, profile, props.platform, request.signal);
          const derived = await writePublicationCover(draft, slot, stillCurrent, () => files.savePublicationCrop(draft, slot, blob));
          if (!stillCurrent()) return;
          if (!derived?.id || !derived.resource_path) throw new Error('裁切封面未保存，请重试');
          const problem = coverProfileProblem(derived, profile, props.platform);
          if (problem) throw new Error(problem);
          file = asSelected(derived, source);
        }
        if (!stillCurrent()) return;
        directSources.value[profile.key] = source;
        emit('selected', profile, file);
      } catch (error) {
        if (stillCurrent()) directErrors.value[profile.key] = error.message || '准备封面失败，请重试';
      }
    }));
  } finally {
    processing.value = false;
    fillMissing();
  }
}
function fillMissing() {
  if (!mounted) return;
  prepareDirect(outputCover.value, props.profiles.filter(profile => !attempted.has(profile.key) && !selectedCover(profile)));
}
function retryDirect(profile) {
  prepareDirect(directSources.value[profile.key] || outputCover.value, [profile], true);
}
function isOutputCover(profile) {
  if (!outputCover.value) return false;
  const current = selectedCover(profile);
  if (!current) return false;
  return ['output', 'cropped_output'].includes(current.origin) && String(current.output_id || '') === outputCover.value.output_id;
}
const canRestoreAnyOutput = computed(() => Boolean(outputCover.value) && props.profiles.some(profile => !isOutputCover(profile)));
function restoreOutput(profiles = props.profiles) {
  if (!outputCover.value || locked.value) return;
  for (const profile of profiles) directSources.value[profile.key] = outputCover.value;
  prepareDirect(outputCover.value, profiles, true);
}
const backgroundThumb = computed(() => {
  if (!backgroundConfig.value) return null;
  return backgroundConfig.value.background_source === 'image'
    ? assetFiles.value[backgroundConfig.value.background_image_asset_id]
    : outputBackground(backgroundConfig.value);
});
function chooseImage(row) {
  const selection = library.value;
  library.value = null;
  if (!selection || locked.value) return;
  if (selection.kind === 'background') {
    const id = String(row.image_asset_id);
    assetFiles.value[id] = row;
    patchAll({ background_source: 'image', background_file_id: '', background_image_asset_id: id, background_crop: undefined });
    return;
  }
  const profiles = selection.profile ? [selection.profile] : props.profiles;
  for (const profile of profiles) directSources.value[profile.key] = row;
  prepareDirect(row, profiles, true);
}
function templateSource(profile) {
  const config = activeRecipe(profile);
  if (config.background_mode === 'solid') return null;
  if (config.background_mode === 'fixed') return assetFiles.value[chosenTemplate(profile)?.published_config?.imageAssetId];
  return config.background_source === 'image' ? assetFiles.value[config.background_image_asset_id] : outputBackground(config);
}
function previewFile(profile) {
  const file = selectedCover(profile);
  return strategy.value !== 'template' || file ? file : templateSource(profile);
}
function templatePosition(profile) {
  const config = configs.value[profile.key];
  if (config.background_crop) return config.background_crop;
  const anchor = chosenTemplate(profile)?.published_config?.imageAnchor || 'xMidYMid';
  const x = anchor.includes('xMin') ? 0 : anchor.includes('xMax') ? 1 : 0.5;
  const y = anchor.includes('YMin') ? 0 : anchor.includes('YMax') ? 1 : 0.5;
  return { x, y };
}
function previewStyle(profile) {
  if (selectedCover(profile) || strategy.value !== 'template') return {};
  const document = chosenTemplate(profile)?.published_config;
  const { x, y } = templatePosition(profile);
  return {
    objectPosition: `${x * 100}% ${y * 100}%`,
    objectFit: document?.imageFit === 'meet' && !configs.value[profile.key].background_crop ? 'contain' : 'cover',
  };
}
function openCrop(profile) {
  const current = selectedCover(profile);
  const source = directSources.value[profile.key] || (current?.output_id === outputCover.value?.output_id && outputCover.value) || current;
  if (source?.resource_path) crop.value = { profile, source };
}
function saveCrop(file) {
  if (!crop.value) return;
  const { profile, source } = crop.value;
  emit('selected', profile, asSelected(file, source));
  crop.value = null;
}
function openTemplateCrop(profile) {
  const source = templateSource(profile);
  if (source?.resource_path) crop.value = { profile, source, position: templatePosition(profile) };
}
function applyPosition(position) {
  if (!crop.value?.position) return;
  const { profile, position: previous } = crop.value;
  crop.value = null;
  if (previous.x !== position.x || previous.y !== position.y) {
    update(profile, { ...activeRecipe(profile), method: 'template', background_crop: position });
  }
}

const canGenerate = computed(() => Boolean(props.draftKey && props.category && title.value.trim() && props.profiles.every(profile => {
  const config = activeRecipe(profile);
  return config.template_id && config.published_revision && (config.background_mode !== 'business' || Boolean(templateSource(profile)));
})));
async function generate() {
  if (locked.value || !canGenerate.value) return;
  const expectedContext = context.value, request = startOperation();
  let key;
  const current = () => !request.signal.aborted && context.value === expectedContext &&
    (!key || recipeContext.value === key) && !props.disabled;
  generating.value = true;
  renderErrors.value = {};
  try {
    const sharedTitle = title.value;
    for (const profile of props.profiles) {
      const recipe = activeRecipe(profile);
      if (!configs.value[profile.key].template_id || recipe.method !== 'template' || recipe.title !== sharedTitle) {
        update(profile, { ...recipe, method: 'template', title: sharedTitle });
      }
    }
    await nextTick();
    if (!current()) return;
    key = recipeContext.value;
    const resolved = Object.fromEntries(props.profiles.map(profile => [profile.key, { ...activeRecipe(profile), title: sharedTitle }]));
    const { results, errors } = await renderPublicationCovers(images, {
      profiles: props.profiles, configs: resolved, output: props.output, platform: props.platform, category: props.category,
      draftKey: props.draftKey, signal: request.signal, current,
    });
    if (!current()) return;
    renderErrors.value = errors;
    for (const profile of props.profiles) if (results[profile.key]) emit('rendered', profile, results[profile.key]);
  } catch (error) {
    if (current()) renderErrors.value = Object.fromEntries(props.profiles.map(profile => [profile.key, error.message || '封面生成失败']));
  } finally {
    generating.value = false;
    fillMissing();
  }
}

watch(busy, value => emit('busy-change', value), { flush: 'sync' });
watch(context, () => {
  operation?.abort();
  attempted.clear();
  directErrors.value = {};
  directSources.value = {};
  crop.value = null;
  library.value = null;
  magnified.value = null;
  fillMissing();
}, { flush: 'post' });
watch(() => props.disabled, disabled => {
  if (disabled && busy.value) {
    operation?.abort();
    attempted.clear();
  } else if (!disabled) fillMissing();
});
watch(recipeContext, () => { renderErrors.value = {}; });
watch(() => [props.output?.id, props.output?.thumbnail?.file_id], ([id, fileID], [previousID, previousFileID]) => {
  if (!previousID || (id === previousID && fileID === previousFileID)) return;
  for (const profile of props.profiles) {
    const config = configs.value[profile.key];
    if (config.background_source === 'output') update(profile, { background_file_id: '', background_crop: undefined });
  }
});
watch(templateContext, () => {
  templateRequest?.abort();
  templates.value = {};
  if (strategy.value === 'template') loadTemplates();
});
watch(() => assetIDs.value.join(','), async () => {
  assetRequest?.abort();
  const request = new AbortController();
  assetRequest = request;
  await Promise.all(assetIDs.value.filter(id => !assetFiles.value[id]).map(async id => {
    try {
      const file = await images.getImageAsset(id);
      if (!request.signal.aborted) assetFiles.value[id] = file;
    } catch (error) {
      if (!request.signal.aborted) templateError.value = error.message || '读取底图失败';
    }
  }));
}, { immediate: true });
onMounted(() => {
  mounted = true;
  if (strategy.value === 'template') loadTemplates();
  fillMissing();
});
onBeforeUnmount(() => {
  mounted = false;
  operation?.abort();
  templateRequest?.abort();
  assetRequest?.abort();
  if (busy.value) emit('busy-change', false);
});
</script>

<template>
  <div class="publication-cover-panel" data-testid="publication-cover-panel">
    <div class="cover-strategy">
      <t-radio-group :value="strategy" :name="`${groupName}-cover-strategy`" aria-label="封面策略" :disabled="locked" @change="selectStrategy">
        <t-radio value="image">直接用图</t-radio>
        <t-radio value="template">模板合成</t-radio>
      </t-radio-group>
      <div v-if="strategy === 'image'" class="cover-strategy-actions">
        <t-button v-if="canRestoreAnyOutput" theme="default" variant="text" :disabled="locked" @click="restoreOutput()">恢复成片图</t-button>
        <t-button theme="primary" variant="text" :disabled="locked" @click="library = { kind: 'cover' }">从图片库选主图</t-button>
      </div>
    </div>

    <template v-if="strategy === 'template'">
      <div v-if="backgroundConfig || loadingTemplates" class="cover-field cover-background-card">
        <div class="cover-background-thumb">
          <img v-if="src(backgroundThumb)" :src="src(backgroundThumb)" alt="底图预览" />
          <span v-else class="cover-muted">无图</span>
        </div>
        <div class="cover-background-info">
          <span class="cover-background-label">合成底图</span>
          <span class="cover-background-name">{{ backgroundConfig?.background_source === 'image' ? (assetFiles[backgroundConfig.background_image_asset_id]?.name || '图片库底图') : (backgroundThumb?.name || '未选择底图') }}</span>
        </div>
        <div class="cover-background-ops">
          <t-button v-if="outputCover && backgroundConfig?.background_source === 'image'" theme="default" variant="text" :disabled="locked"
            @click="patchAll({ background_source: 'output', background_file_id: '', background_image_asset_id: '', background_crop: undefined })">恢复成片图</t-button>
          <t-button theme="primary" variant="text" :disabled="locked" @click="library = { kind: 'background' }">更换底图</t-button>
        </div>
      </div>
    </template>
    <div v-if="candidates.length && (strategy === 'image' || backgroundConfig)" class="cover-candidates">
      <button v-for="file in candidates" :key="file.id" type="button" :disabled="locked" @click="selectCandidate(file)"
        :aria-pressed="file.id === (strategy === 'image' ? (directSources[profiles[0].key] || selectedCover(profiles[0])) : backgroundThumb)?.id">
        <img :src="src(file)" alt="" />{{ file.name }}
      </button>
    </div>
    <template v-if="strategy === 'template'">
      <div class="cover-field cover-title">
        <label class="cover-title-input">
          <span>封面短标题</span>
          <t-input aria-label="封面短标题" :value="title" :maxlength="100" :disabled="locked" @change="patchAll({ title: $event })" />
        </label>
        <t-button theme="primary" variant="text" :disabled="locked" :aria-expanded="templateControls" @click="templateControls = !templateControls">{{ templateControls ? '收起模板' : '更换模板' }}</t-button>
      </div>
      <div v-if="templateControls" class="cover-grid">
        <label v-for="profile in profiles" :key="profile.key" class="cover-template-field">
          {{ profile.label }}
          <t-select :value="activeRecipe(profile).template_id" :options="templateOptions(profile)" :loading="loadingTemplates" :disabled="locked"
            :aria-label="`${profile.label}模板`" placeholder="选择模板" filterable @change="chooseTemplate(profile, $event)" />
        </label>
      </div>
      <p v-if="loadingTemplates" class="cover-muted" role="status">正在读取模板</p>
      <div v-else-if="templateError">
        <FormError :id="`${fieldID}-templates-error`" :message="templateError" />
        <t-button theme="primary" variant="text" :disabled="locked" @click="loadTemplates">重试</t-button>
      </div>
    </template>

    <div class="cover-grid">
      <div v-for="profile in profiles" :key="profile.key" class="cover-card" :data-testid="`publication-cover-${profile.key}`">
        <div class="cover-label">{{ profile.label }}</div>
        <div class="cover-frame" :style="{ '--cover-ratio': profile.aspect.join('/'), '--cover-width': `${208 * profile.aspect[0] / profile.aspect[1]}px`, backgroundColor: strategy === 'template' && !selectedCover(profile) ? chosenTemplate(profile)?.published_config?.background : undefined }">
          <button v-if="src(previewFile(profile))" type="button" class="cover-preview" :aria-label="`预览${profile.label}`"
            @click="magnified = { src: src(previewFile(profile)), profile, style: previewStyle(profile) }">
            <img :src="src(previewFile(profile))" :alt="profile.label" :style="previewStyle(profile)" />
          </button>
          <span v-else>{{ selectedCover(profile) ? '预览暂不可用' : processing ? '正在准备封面' : '未选择封面' }}</span>
        </div>
        <div v-if="strategy === 'image'" class="cover-actions">
          <t-button v-if="selectedCover(profile)?.resource_path" theme="primary" variant="text" :disabled="locked" @click="openCrop(profile)">微调裁切</t-button>
          <t-button theme="primary" variant="text" :disabled="locked" @click="library = { kind: 'cover', profile }">从图片库更换</t-button>
          <t-button v-if="outputCover && !isOutputCover(profile)" theme="default" variant="text" :disabled="locked" @click="restoreOutput([profile])">恢复成片图</t-button>
          <t-button v-if="directErrors[profile.key]" theme="primary" variant="text" :disabled="locked" @click="retryDirect(profile)">重试</t-button>
        </div>
        <div v-else class="cover-actions">
          <small class="cover-muted">{{ chosenTemplate(profile)?.name || (configs[profile.key].template_id ? '已选模板' : '暂无可用模板') }}</small>
          <t-button v-if="activeRecipe(profile).background_mode === 'business' && src(templateSource(profile))"
            theme="primary" variant="text" :disabled="locked" @click="openTemplateCrop(profile)">调整裁切</t-button>
        </div>
        <FormError :id="`${fieldID}-${profile.key}-error`" :message="strategy === 'image' ? directErrors[profile.key] : renderErrors[profile.key]" />
      </div>
    </div>
    <div v-if="strategy === 'template'">
      <t-button theme="primary" variant="base" :loading="generating" :disabled="locked || loadingTemplates || !canGenerate" @click="generate">生成封面</t-button>
    </div>

    <PublishingResourcePicker v-if="library" visible kind="image" :usage="library.kind" :category="category" :platform="platform"
      :aspect="library.profile?.aspect" :crop-existing="library.kind === 'cover'" @selected="chooseImage" @update:visible="!$event && (library = null)" />
    <PublishingCoverCrop v-if="crop" :source="crop.source" :aspect="crop.profile.aspect" :draft-key="draftKey"
      :slot="publicationCoverSlot(platform, crop.profile)" :position-only="Boolean(crop.position)" :initial-position="crop.position"
      @close="crop = null" @saved="saveCrop" @adjusted="applyPosition" @busy-change="savingCrop = $event" />
    <ResourceOverlay v-if="magnified" visible title="预览封面" :width="800" :footer="false" @update:visible="!$event && (magnified = null)">
      <div class="cover-enlarged" :style="{ aspectRatio: magnified.profile.aspect.join('/') }">
        <img :src="magnified.src" :alt="magnified.profile.label" :style="magnified.style" />
      </div>
    </ResourceOverlay>
  </div>
</template>

<style scoped>
.cover-candidates { display: flex; gap: 8px; overflow-x: auto; }
.cover-candidates button { flex: 1; max-width: 144px; min-width: 92px; padding: 4px; color: var(--wt-text-primary); font-size: 12px; background: var(--wt-bg-card); border: 1px solid var(--wt-border); border-radius: 8px; cursor: pointer; }
.cover-candidates button[aria-pressed=true] { border-color: var(--td-brand-color); color: var(--td-brand-color); }
.cover-candidates img { width: 100%; height: 60px; object-fit: contain; display: block; margin-bottom: 4px; }

.cover-strategy-actions { display: inline-flex; align-items: center; gap: 8px; }
.cover-background-card { display: flex; align-items: center; gap: 12px; padding: 8px 12px; border: 1px solid var(--wt-border); border-radius: 8px; background: var(--wt-color-bg-subtle, #f6f8fb); }
.cover-background-thumb { width: 56px; height: 36px; flex: none; border-radius: 4px; overflow: hidden; border: 1px solid var(--wt-border); background: var(--wt-bg-card); display: grid; place-items: center; font-size: 11px; }
.cover-background-thumb img { width: 100%; height: 100%; object-fit: cover; display: block; }
.cover-background-info { display: grid; gap: 2px; min-width: 0; flex: 1; }
.cover-background-label { font-size: 12px; color: var(--wt-text-tertiary); line-height: 16px; }
.cover-background-name { font-size: 13px; color: var(--wt-text-primary); line-height: 18px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cover-background-ops { display: inline-flex; align-items: center; gap: 4px; flex: none; }
.publication-cover-panel { display: grid; gap: 16px; min-width: 0; }
.cover-strategy, .cover-field, .cover-actions { display: flex; gap: 8px 12px; align-items: center; flex-wrap: wrap; }
.cover-strategy { justify-content: space-between; }
.cover-title-input { display: flex; flex: 1 1 280px; align-items: center; gap: 12px; max-width: 480px; min-width: 0; }
.cover-title-input > span { flex-shrink: 0; }
.cover-background > span:first-child { margin-inline-end: 8px; }
.cover-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.cover-card { min-width: 0; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; justify-items: start; align-items: start; gap: 8px; }
.cover-template-field { display: grid; gap: 8px; min-width: 0; }
.cover-label { color: var(--wt-text-primary); }
.cover-muted { margin: 0; color: var(--wt-text-secondary); }
.cover-frame { display: grid; place-items: center; width: min(100%, var(--cover-width)); aspect-ratio: var(--cover-ratio); margin: 0; overflow: hidden; color: var(--wt-text-secondary); background: var(--wt-bg-page); border: 1px solid var(--wt-border); border-radius: var(--wt-radius-md); }
.cover-preview { border: 0; padding: 0; width: 100%; height: 100%; min-width: 0; min-height: 0; background: transparent; cursor: zoom-in; }
.cover-preview:focus-visible { outline: 2px solid var(--wt-color-primary); outline-offset: -2px; }
.cover-preview img, .cover-enlarged img { display: block; width: 100%; height: 100%; object-fit: contain; }
.cover-enlarged { width: auto; height: min(66vh, 480px); max-width: 100%; margin-inline: auto; overflow: hidden; }
@media (max-width: 560px) { .cover-grid { grid-template-columns: minmax(0, 1fr); } }
</style>
