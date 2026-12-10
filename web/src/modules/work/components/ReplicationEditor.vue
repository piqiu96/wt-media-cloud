<script setup>
import { computed, ref, watch } from 'vue';
import { createComposeClient } from '../../../shared/api/compose.js';
import { createImageClient } from '../../../shared/api/image.js';
import { createMaterialsClient } from '../../../shared/api/materials.js';
import { createMediaAccountClient } from '../../../shared/api/mediaAccounts.js';
import { createPublicationClient } from '../../../shared/api/publication.js';
import { createWorkClient } from '../../../shared/api/work.js';
import { platformLabel } from '../../../shared/utils/platforms.js';
import { feedback } from '../../../shared/ui/feedback/index.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue';
import ResourceForm from '../../../shared/ui/resource/ResourceForm.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue';
import { formatPublicationTime } from '../../publication/dateTime.js';
import { usePublicationPlatforms } from '../../publication/usePublicationPlatforms.js';
import ReplicationField from './ReplicationField.vue';
import {
  createReplicationClient, eligibleReplicationAccounts, eligibleReplicationCover, isReplicationID, replicationDraftForm,
  replicationEffectiveCoverMode, replicationFormErrors, replicationInput, replicationRequest, replicationTargetLimit, replicationWriteUncertain,
} from '../replication.js';

const props = defineProps({ task: Object, sourceId: String, actor: Object, categories: Array });
const emit = defineEmits(['close', 'saved', 'busy']);
const api = createReplicationClient();
const compose = createComposeClient(), images = createImageClient(), accounts = createMediaAccountClient();
const work = createWorkClient(), publications = createPublicationClient(), materials = createMaterialsClient();
const platforms = usePublicationPlatforms();
const form = ref(replicationDraftForm(props.task, props.sourceId));
const internal = computed(() => form.value.mode === 'internal');
const currentTask = ref(props.task), source = ref(null), sourceContext = ref({});
const sourceLoading = ref(false), sourceError = ref(''), sourceReload = ref(0);
const strategies = ref([]), eligible = ref([]), styles = ref([]), covers = ref([]), backgroundAssets = ref([]);
const defaultStyle = ref(''), catalogsLoading = ref(false), catalogError = ref(''), bgAssetError = ref(''), reload = ref(0);
const errors = ref({}), saveError = ref(''), busy = ref(false), pending = ref(null), conflict = ref(false);
const workPreviewOpen = ref(false);
const presetExpanded = ref(false);
const presetTouched = ref(Boolean(props.task));
const bgSourceMode = ref(isReplicationID(form.value.content_preset.background_image_asset_id) ? 'asset' : 'output');
const internalCategoryName = computed(() => props.categories.find(row => String(row.id) === form.value.category_id)?.name || form.value.category_id || '');
watch(busy, value => emit('busy', value), { flush: 'sync' });
const locked = computed(() => busy.value || Boolean(pending.value) || conflict.value);
const options = rows => rows.map(row => ({ value: String(row.id), label: row.name }));
const categoryOptions = computed(() => options(props.categories.filter(row => row.enabled && row.type === 'game' && (!props.actor.category_ids || props.actor.category_ids.map(String).includes(String(row.id))))));
const strategyOptions = computed(() => options(strategies.value));
const styleOptions = computed(() => styles.value.map(row => ({ value: row.key, label: row.label })));
const coverOptions = computed(() => options(covers.value));
const backgroundAssetOptions = computed(() => backgroundAssets.value.map(row => ({ value: String(row.id), label: row.name || `图片 ${row.id}` })));
const accountOptions = computed(() => eligible.value.map(row => ({ value: row.id, label: row.platform_name || `账号 ${row.id}` })));
const accountShortfall = computed(() => catalogsLoading.value || catalogError.value || !form.value.category_id || !form.value.platform
  ? 0 : Math.max(0, Number(form.value.target_count || 0) - accountOptions.value.length));
const selectedCoverTemplate = computed(() => covers.value.find(row => String(row.id) === form.value.content_preset.cover_template_id) || null);
const templateNeedsBusinessBg = computed(() => selectedCoverTemplate.value?.published_config?.backgroundMode === 'business');
const coverMode = computed(() => replicationEffectiveCoverMode(form.value.content_preset));
const inheritedTemplateActive = computed(() =>
  internal.value && coverMode.value === 'template' &&
  isReplicationID(sourceContext.value.cover) &&
  form.value.content_preset.cover_template_id === sourceContext.value.cover,
);
const presetSummaryText = computed(() => {
  const styleLabel = styles.value.find(row => row.key === form.value.content_preset.copywriting_style_id)?.label || '默认风格';
  if (coverMode.value !== 'template') return `AI 文案：${styleLabel} · 封面：直接用图`;
  const tplName = selectedCoverTemplate.value?.name || '模板合成';
  const coverDesc = inheritedTemplateActive.value ? `沿用原模板换字（${tplName}）` : `模板合成（${tplName}）`;
  const bgDesc = templateNeedsBusinessBg.value && bgSourceMode.value === 'asset' && isReplicationID(form.value.content_preset.background_image_asset_id)
    ? ' · 图库底图' : '';
  return `AI 文案：${styleLabel} · 封面：${coverDesc}${bgDesc}`;
});
const excludedAccountHint = computed(() => {
  if (!internal.value || !source.value) return '';
  const name = source.value.account_name || (source.value.media_account_id ? `账号 ${source.value.media_account_id}` : '');
  return name ? `已自动排除原发布账号「${name}」；勾选账号自动同步目标成片数` : '已自动排除原发布账号；勾选账号自动同步目标成片数';
});

function strategyStorageKey(categoryId) {
  return `wt:replication:lastStrategy:${props.actor?.id || ''}:${categoryId || ''}`;
}
function readLastStrategy(categoryId) {
  try { return globalThis.localStorage?.getItem(strategyStorageKey(categoryId)) || ''; } catch { return ''; }
}
function rememberLastStrategy(categoryId, strategyId) {
  if (!categoryId || !strategyId) return;
  try { globalThis.localStorage?.setItem(strategyStorageKey(categoryId), String(strategyId)); } catch { /* ignore storage errors */ }
}

async function catalogPage(load) {
  const rows = [];
  const pageSize = 100;
  const maxPages = 50;
  for (let page = 1; page <= maxPages; page++) {
    const result = await load({ page, page_size: pageSize });
    rows.push(...(result.items || []));
    if (!result.items?.length || rows.length >= (result.total || 0)) return rows;
  }
  return rows;
}

watch([internal, () => form.value.source_work_id, sourceReload], async ([fromWork, sourceId], _, onCleanup) => {
  source.value = null;
  sourceContext.value = {};
  sourceError.value = '';
  sourceLoading.value = false;
  if (!fromWork) return;
  let active = true;
  onCleanup(() => { active = false; });
  sourceLoading.value = true;
  try {
    const original = await work.get(sourceId);
    if (!active) return;
    if (original.id !== sourceId || !isReplicationID(original.category_id)) throw new Error('来源作品缺少有效类目');
    const [publication, output] = await Promise.allSettled([
      isReplicationID(original.publication_id) ? publications.get(original.publication_id) : null,
      isReplicationID(original.composite_output_id) ? compose.getComposeOutput(original.composite_output_id) : null,
    ]);
    if (!active) return;
    const materialId = String(output.value?.trace?.material?.id || '');
    const [material] = await Promise.allSettled([isReplicationID(materialId) ? materials.get(materialId) : null]);
    if (!active) return;
    const coverRender = publication.value?.content?.cover_render || null;
    sourceContext.value = {
      cover: isReplicationID(coverRender?.template_id) ? coverRender.template_id : '',
      backgroundAssetId: isReplicationID(coverRender?.background_image_asset_id) ? coverRender.background_image_asset_id : '',
      material: isReplicationID(materialId) ? materialId : '',
      needsRecovery: material.value && material.value.video_status !== 'ready',
      partial: [publication, output, material].some(result => result.status === 'rejected'),
    };
    source.value = original;
    if (!props.task) {
      form.value.name = [...(original.title || '')].slice(0, 60).join('');
      form.value.category_id = original.category_id;
      form.value.platform = original.platform;
    }
  } catch (error) {
    if (active) sourceError.value = error.message || '来源作品加载失败';
  } finally {
    if (active) sourceLoading.value = false;
  }
}, { immediate: true });

function applyDefaults() {
  if (props.task || catalogsLoading.value || catalogError.value) return;
  if (!form.value.compose_strategy_id && strategies.value.length) {
    const remembered = readLastStrategy(form.value.category_id);
    if (remembered && strategies.value.some(row => String(row.id) === remembered)) {
      form.value.compose_strategy_id = remembered;
    } else if (strategies.value.length === 1) {
      form.value.compose_strategy_id = String(strategies.value[0].id);
    }
  }
  const preset = form.value.content_preset;
  if (!preset.copywriting_style_id && styles.value.some(style => style.key === defaultStyle.value)) {
    preset.copywriting_style_id = defaultStyle.value;
  }
  if (!presetTouched.value) {
    const inheritedCover = internal.value && sourceContext.value.cover
      ? covers.value.find(row => String(row.id) === sourceContext.value.cover) : null;
    if (inheritedCover) {
      preset.cover_mode = 'template';
      preset.cover_template_id = String(inheritedCover.id);
      if (inheritedCover.published_config?.backgroundMode === 'business' &&
        sourceContext.value.backgroundAssetId &&
        backgroundAssets.value.some(row => String(row.id) === sourceContext.value.backgroundAssetId)) {
        preset.background_image_asset_id = sourceContext.value.backgroundAssetId;
        bgSourceMode.value = 'asset';
      } else {
        preset.background_image_asset_id = '';
        bgSourceMode.value = 'output';
      }
    } else {
      preset.cover_mode = 'direct';
      preset.cover_template_id = '';
      preset.background_image_asset_id = '';
      bgSourceMode.value = 'output';
    }
  }
}

watch([() => form.value.category_id, () => form.value.platform, source, reload], async ([category, platform, original], _, onCleanup) => {
  let active = true;
  onCleanup(() => { active = false; });
  strategies.value = []; eligible.value = []; styles.value = []; covers.value = []; backgroundAssets.value = [];
  catalogError.value = '';
  bgAssetError.value = '';
  catalogsLoading.value = false;
  if (!category || !platform || (internal.value && !original)) return;
  catalogsLoading.value = true;
  try {
    const [strategyRows, accountRows, copy, coverRows, assetResult] = await Promise.all([
      catalogPage(page => compose.listStrategies({ ...page, category_id: category, operator_id: props.actor.id, status: 'enabled' })),
      accounts.list({ user_id: props.actor.id, category_ids: category, platform, enabled: true }),
      publications.copyStyles(platform),
      catalogPage(page => images.listCoverTemplate({ ...page, category_id: category, platform, content_status: 'published', enabled: true })),
      catalogPage(page => images.listImageAsset({ ...page, category_id: category, usage: 'background', enabled: true }))
        .catch(err => {
          if (active) bgAssetError.value = err?.message || '图片库底图加载失败';
          return [];
        }),
    ]);
    if (!active) return;
    strategies.value = strategyRows.filter(row => row.status === 'enabled' && String(row.category_id) === category &&
      String(row.operator_id) === String(props.actor.id) && String(row.team_id) === String(props.actor.team_id));
    styles.value = copy.styles;
    defaultStyle.value = copy.default_style;
    covers.value = coverRows.filter(row => eligibleReplicationCover(row, category, platform));
    backgroundAssets.value = assetResult.filter(row => row.enabled !== false && row.allow_as_background !== false);
    eligible.value = eligibleReplicationAccounts(accountRows, form.value, props.actor, original);
  } catch (error) {
    if (active) catalogError.value = error.message || '复刻配置加载失败';
  } finally {
    if (active) { catalogsLoading.value = false; applyDefaults(); }
  }
}, { immediate: true });

function changeScope(field, value) {
  if (form.value[field] === value) return;
  form.value[field] = value;
  if (field === 'category_id') form.value.compose_strategy_id = '';
  form.value.account_ids = [];
  form.value.content_preset = { copywriting_style_id: '', cover_mode: 'direct', cover_template_id: '', background_image_asset_id: '' };
  bgSourceMode.value = 'output';
  presetTouched.value = false;
  errors.value = {};
}
function onAccountsChange(ids) {
  clearError('account_ids');
  if (Array.isArray(ids) && ids.length > 0) {
    form.value.target_count = Math.min(replicationTargetLimit, ids.length);
    clearError('target_count');
  }
}
function onCoverModeChange(mode) {
  presetTouched.value = true;
  form.value.content_preset.cover_mode = mode;
  clearError('cover_template_id');
  clearError('background_image_asset_id');
  if (mode === 'direct') {
    form.value.content_preset.cover_template_id = '';
    form.value.content_preset.background_image_asset_id = '';
    bgSourceMode.value = 'output';
  } else if (!form.value.content_preset.cover_template_id && covers.value.length === 1) {
    form.value.content_preset.cover_template_id = String(covers.value[0].id);
  }
}
function onCoverTemplateChange(id) {
  presetTouched.value = true;
  form.value.content_preset.cover_template_id = id || '';
  clearError('cover_template_id');
  const tpl = covers.value.find(row => String(row.id) === String(id));
  if (tpl?.published_config?.backgroundMode !== 'business') {
    form.value.content_preset.background_image_asset_id = '';
    bgSourceMode.value = 'output';
  }
}
function onBgSourceModeChange(mode) {
  presetTouched.value = true;
  bgSourceMode.value = mode;
  clearError('background_image_asset_id');
  if (mode === 'output') form.value.content_preset.background_image_asset_id = '';
}
function clearError(field) {
  delete errors.value[field];
}
async function submit() {
  if (busy.value || conflict.value) return;
  if (!pending.value) {
    const errorsFound = replicationFormErrors(form.value, eligible.value.map(row => row.id));
    const validateOption = (field, value, choices, message) => {
      if (value && !choices.some(choice => choice.value === value)) errorsFound[field] = message;
    };
    validateOption('category_id', form.value.category_id, categoryOptions.value, '请选择可用的游戏类目');
    if (!internal.value) validateOption('platform', form.value.platform, platforms.options.value, '请选择已启用的发布平台');
    validateOption('compose_strategy_id', form.value.compose_strategy_id, strategyOptions.value, '请选择当前类目可用的合成策略');
    validateOption('copywriting_style_id', form.value.content_preset.copywriting_style_id, styleOptions.value, '请选择当前平台可用的 AI 文案风格');
    if (coverMode.value === 'template') {
      validateOption('cover_template_id', form.value.content_preset.cover_template_id, coverOptions.value, '请选择与目标平台封面比例匹配的模板');
      if (templateNeedsBusinessBg.value && bgSourceMode.value === 'asset') {
        if (!form.value.content_preset.background_image_asset_id) {
          errorsFound.background_image_asset_id = '请从图片库选择底图';
        } else {
          validateOption('background_image_asset_id', form.value.content_preset.background_image_asset_id, backgroundAssetOptions.value, '请选择可用的图片库底图');
        }
      }
    }
    errors.value = errorsFound;
    if (errorsFound.copywriting_style_id || errorsFound.cover_template_id || errorsFound.background_image_asset_id) {
      presetExpanded.value = true;
    }
    if (Object.keys(errorsFound).length || catalogsLoading.value || catalogError.value || sourceLoading.value || sourceError.value) return;
    pending.value = replicationRequest(
      replicationInput(form.value, { startImmediately: !currentTask.value }),
      currentTask.value?.revision,
    );
  }
  const body = pending.value;
  busy.value = true;
  saveError.value = '';
  try {
    const saved = currentTask.value ? await api.update(currentTask.value.id, body) : await api.create(body);
    if (!isReplicationID(saved?.id)) throw new Error('保存结果待确认');
    rememberLastStrategy(form.value.category_id, form.value.compose_strategy_id);
    pending.value = null;
    emit('saved', saved);
  } catch (error) {
    const uncertain = replicationWriteUncertain(error);
    if (!uncertain) pending.value = null;
    conflict.value = Boolean(currentTask.value && error.status === 409);
    saveError.value = conflict.value ? '任务已被更新。读取最新版本会替换当前未保存的内容。'
      : uncertain ? '保存结果待确认' : error.message || '保存失败';
  } finally {
    busy.value = false;
  }
}
async function refreshRevision() {
  if (busy.value || !conflict.value) return;
  busy.value = true;
  try {
    const latest = await api.get(currentTask.value.id);
    if (latest.id !== currentTask.value.id || latest.status !== 'pending' || latest.operator_id !== String(props.actor.id) || !isReplicationID(latest.revision)) {
      saveError.value = '任务已更新，当前状态无法保存。请返回详情。';
      return;
    }
    form.value = replicationDraftForm(latest);
    bgSourceMode.value = isReplicationID(form.value.content_preset.background_image_asset_id) ? 'asset' : 'output';
    currentTask.value = latest;
    errors.value = {};
    if (internal.value) sourceReload.value++;
    reload.value++;
    conflict.value = false;
    saveError.value = '';
  } catch (error) {
    saveError.value = error.message || '读取任务版本失败';
  } finally {
    busy.value = false;
  }
}
async function close() {
  if (busy.value) return;
  if (pending.value && !await feedback.confirmWarning({
    title: '退出复刻编辑', message: '请先在复刻任务列表核对保存结果。', confirmText: '退出',
  })) return;
  emit('close');
}
</script>

<template>
  <ResourceOverlay visible kind="drawer" :width="800" form-actions :title="task ? '编辑复刻任务' : (internal ? '一键复刻' : '新增复刻任务')" :busy="busy" @close="close">
    <template #alert>
      <FeedbackAlert v-if="saveError || sourceError || platforms.error.value || catalogError"
        :theme="sourceError || platforms.error.value || catalogError || !pending ? 'error' : 'warning'"
        :message="[saveError, sourceError, platforms.error.value, catalogError].filter(Boolean).join('；')">
        <template #operation>
          <t-button v-if="sourceError" size="small" variant="text" @click="sourceReload++">重试读取来源</t-button>
          <t-button v-if="platforms.error.value || catalogError" size="small" variant="text" @click="platforms.error.value ? platforms.reload() : reload++">重试</t-button>
        </template>
      </FeedbackAlert>
    </template>
    <t-loading :loading="sourceLoading" size="small">
      <ResourceForm v-if="!internal || source" @submit="submit">
        <ResourceSection title="基础信息" variant="form">
          <div class="resource-form-grid">
            <ReplicationField field="name" label="任务名称" required class="resource-form-full" :error="errors.name">
              <t-input v-model="form.name" :maxlength="60" :disabled="locked" @change="clearError('name')" />
            </ReplicationField>
            <template v-if="internal">
              <t-form-item label="来源作品" class="resource-form-full">
                <div class="replication-source-row">
                  <t-input :value="source.title || `作品 ${source.id}`" disabled :input-props="{ 'aria-label': '来源作品' }" />
                  <t-button theme="primary" variant="text" size="small" @click="workPreviewOpen = true">详情</t-button>
                </div>
                <span v-if="sourceContext.needsRecovery" class="replication-source-hint">原素材视频需重新抓取，抓取失败后可补传。</span>
                <span v-else-if="sourceContext.partial" class="replication-source-hint">原素材或封面记录暂不可用</span>
              </t-form-item>
            </template>
            <template v-else>
              <ReplicationField field="source_url" label="作品链接" required class="resource-form-full" :error="errors.source_url">
                <t-input v-model="form.source_url" :maxlength="2048" :disabled="locked" @change="clearError('source_url')" />
              </ReplicationField>
              <ReplicationField field="reference_title" label="参考标题" class="resource-form-full" :error="errors.reference_title">
                <t-input v-model="form.reference_title" :maxlength="2000" :disabled="locked" @change="clearError('reference_title')" />
              </ReplicationField>
            </template>
            <ReplicationField field="category_id" label="游戏类目" required :error="errors.category_id">
              <t-input v-if="internal" :value="internalCategoryName" disabled :input-props="{ 'aria-label': '游戏类目' }" />
              <t-select v-else :value="form.category_id" :options="categoryOptions" filterable :disabled="locked" @change="changeScope('category_id', $event)" />
            </ReplicationField>
            <ReplicationField field="platform" label="目标平台" required :error="errors.platform">
              <t-input v-if="internal" :value="platformLabel(form.platform)" disabled :input-props="{ 'aria-label': '目标平台' }" />
              <t-select v-else :value="form.platform" :options="platforms.options.value" :loading="platforms.loading.value" :disabled="locked" :placeholder="platformLabel(form.platform, '请选择')" @change="changeScope('platform', $event)" />
            </ReplicationField>
          </div>
        </ResourceSection>
        <ResourceSection title="业务配置" variant="form">
          <div class="resource-form-grid">
            <ReplicationField field="compose_strategy_id" label="合成策略" required :error="errors.compose_strategy_id">
              <t-select v-model="form.compose_strategy_id" :options="strategyOptions" filterable :loading="catalogsLoading" :disabled="locked || !form.category_id || !form.platform" @change="clearError('compose_strategy_id')" />
            </ReplicationField>
            <ReplicationField field="target_count" label="目标成片数" required :error="errors.target_count">
              <t-input-number v-model="form.target_count" theme="normal" :min="1" :max="replicationTargetLimit" :disabled="locked" @change="clearError('target_count')" />
            </ReplicationField>
            <ReplicationField field="account_ids" label="发布账号" required class="resource-form-full" :error="errors.account_ids">
              <t-select v-model="form.account_ids" multiple filterable :options="accountOptions" :loading="catalogsLoading" :disabled="locked || !form.category_id || !form.platform" @change="onAccountsChange" />
              <span v-if="accountShortfall && !errors.account_ids" class="replication-source-hint">可用账号 {{ accountOptions.length }} 个，缺少 {{ accountShortfall }} 个</span>
              <span v-else-if="excludedAccountHint && !errors.account_ids" class="replication-source-hint">{{ excludedAccountHint }}</span>
            </ReplicationField>
            <div class="resource-form-full replication-preset-card">
              <div class="replication-preset-header">
                <div class="replication-preset-meta">
                  <span class="replication-preset-title">内容生成预设</span>
                  <span class="replication-preset-summary">{{ presetSummaryText }}</span>
                </div>
                <t-button theme="primary" variant="text" size="small" :disabled="locked" @click="presetExpanded = !presetExpanded">
                  {{ presetExpanded ? '收起' : '修改预设' }}
                </t-button>
              </div>
              <div v-if="presetExpanded" class="resource-form-grid replication-preset-body">
                <ReplicationField field="copywriting_style_id" label="AI 文案风格" required :error="errors.copywriting_style_id">
                  <t-select v-model="form.content_preset.copywriting_style_id" :options="styleOptions" :loading="catalogsLoading" :disabled="locked || !form.platform" @change="presetTouched = true; clearError('copywriting_style_id')" />
                </ReplicationField>
                <t-form-item label="封面方式" required-mark>
                  <t-radio-group :value="coverMode" :disabled="locked || !form.category_id || !form.platform" @change="onCoverModeChange">
                    <t-radio value="direct">直接用图</t-radio>
                    <t-radio value="template">模板合成</t-radio>
                  </t-radio-group>
                </t-form-item>
                <ReplicationField v-if="coverMode === 'template'" field="cover_template_id" label="封面模板" required class="resource-form-full" :error="errors.cover_template_id">
                  <t-select :value="form.content_preset.cover_template_id" :options="coverOptions" filterable :loading="catalogsLoading" :disabled="locked || !form.category_id || !form.platform" @change="onCoverTemplateChange" />
                </ReplicationField>
                <template v-if="coverMode === 'template' && templateNeedsBusinessBg">
                  <t-form-item label="模板底图" class="resource-form-full">
                    <t-radio-group :value="bgSourceMode" :disabled="locked" @change="onBgSourceModeChange">
                      <t-radio value="output">成片画面帧</t-radio>
                      <t-radio value="asset">图片库选底图</t-radio>
                    </t-radio-group>
                  </t-form-item>
                  <ReplicationField v-if="bgSourceMode === 'asset'" field="background_image_asset_id" label="图片库底图" required class="resource-form-full" :error="errors.background_image_asset_id || bgAssetError">
                    <t-select v-model="form.content_preset.background_image_asset_id" :options="backgroundAssetOptions" filterable clearable :loading="catalogsLoading" :disabled="locked" placeholder="请选择图片库底图" @change="presetTouched = true; clearError('background_image_asset_id')" />
                  </ReplicationField>
                </template>
              </div>
            </div>
          </div>
        </ResourceSection>
      </ResourceForm>
    </t-loading>
    <template #footer>
      <t-button theme="default" variant="base" :disabled="busy" @click="close">取消</t-button>
      <t-button v-if="conflict" :loading="busy" @click="refreshRevision">读取最新版本</t-button>
      <t-button v-else theme="primary" :loading="busy" :disabled="sourceLoading || Boolean(sourceError) || catalogsLoading || Boolean(catalogError) || platforms.loading.value || Boolean(platforms.error.value)" @click="submit">
        {{ pending && !busy ? '重试' : (task ? '保存' : '开始复刻') }}
      </t-button>
    </template>
  </ResourceOverlay>
  <ResourceOverlay v-if="workPreviewOpen && source" visible title="来源作品速览" :width="560" :footer="false" @close="workPreviewOpen = false">
    <ResourceDescriptions :columns="2">
      <t-descriptions-item label="作品标题" :span="2">{{ source.title || `作品 ${source.id}` }}</t-descriptions-item>
      <t-descriptions-item label="作品 ID">{{ source.id }}</t-descriptions-item>
      <t-descriptions-item label="发布平台">{{ platformLabel(source.platform) }}</t-descriptions-item>
      <t-descriptions-item label="内容类目">{{ internalCategoryName || '—' }}</t-descriptions-item>
      <t-descriptions-item label="发布账号">{{ source.account_name || (source.media_account_id ? `账号 ${source.media_account_id}` : '—') }}</t-descriptions-item>
      <t-descriptions-item v-if="source.published_at" label="发布时间" :span="2">{{ formatPublicationTime(source.published_at) }}</t-descriptions-item>
      <t-descriptions-item v-if="sourceContext.material" label="关联素材" :span="2">素材 {{ sourceContext.material }}</t-descriptions-item>
    </ResourceDescriptions>
  </ResourceOverlay>
</template>

<style scoped>
.replication-source-row { display: flex; align-items: center; gap: 10px; width: 100%; }
.replication-source-row :deep(.t-input__wrap) { flex: 1; min-width: 0; }
.replication-source-hint { display: block; margin-top: 6px; color: var(--wt-text-tertiary); font-size: 12px; }
.replication-preset-card {
  border: 1px solid var(--wt-color-border-subtle, #e7ebef);
  border-radius: var(--wt-radius, 6px);
  background: var(--wt-color-bg-subtle, #f6f8fb);
  padding: 12px 16px;
}
.replication-preset-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.replication-preset-meta { display: grid; gap: 2px; min-width: 0; }
.replication-preset-title { font-size: 14px; font-weight: 500; color: var(--wt-text-primary); }
.replication-preset-summary { font-size: 12px; color: var(--wt-text-secondary); overflow-wrap: anywhere; }
.replication-preset-body {
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px solid var(--wt-color-border-subtle, #e7ebef);
}
</style>
