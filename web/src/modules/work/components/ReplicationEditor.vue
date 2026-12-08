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
import ResourceForm from '../../../shared/ui/resource/ResourceForm.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue';
import { usePublicationPlatforms } from '../../publication/usePublicationPlatforms.js';
import ReplicationField from './ReplicationField.vue';
import {
  createReplicationClient, eligibleReplicationAccounts, isReplicationID, replicationFormErrors,
  replicationInput, replicationLinks, replicationRequest, replicationTargetLimit, replicationWriteUncertain,
} from '../replication.js';

const props = defineProps({ task: Object, sourceId: String, actor: Object, categories: Array });
const emit = defineEmits(['close', 'saved', 'busy']);
const api = createReplicationClient();
const compose = createComposeClient(), images = createImageClient(), accounts = createMediaAccountClient();
const work = createWorkClient(), publications = createPublicationClient(), materials = createMaterialsClient();
const platforms = usePublicationPlatforms();
const internal = props.task?.mode === 'internal' || Boolean(props.sourceId);
const form = ref({
  name: props.task?.name ?? '', mode: internal ? 'internal' : 'external',
  source_work_id: props.task?.source_work_id ?? props.sourceId ?? '', source_url: props.task?.source_url ?? '',
  reference_title: props.task?.reference_title ?? '', category_id: props.task?.category_id ?? '', platform: props.task?.platform ?? '',
  compose_strategy_id: props.task?.compose_strategy_id ?? '', target_count: props.task?.target_count ?? 1,
  account_ids: [...(props.task?.items || [])].sort((a, b) => a.item_order - b.item_order).map(item => item.media_account_id),
  content_preset: { copywriting_style_id: '', cover_template_id: '', ...props.task?.content_preset },
});
const currentTask = ref(props.task), source = ref(null), sourceContext = ref({});
const sourceLoading = ref(false), sourceError = ref(''), sourceReload = ref(0);
const strategies = ref([]), eligible = ref([]), styles = ref([]), covers = ref([]);
const defaultStyle = ref(''), catalogsLoading = ref(false), catalogError = ref(''), reload = ref(0);
const errors = ref({}), saveError = ref(''), busy = ref(false), pending = ref(null), conflict = ref(false);
watch(busy, value => emit('busy', value), { flush: 'sync' });
const locked = computed(() => busy.value || Boolean(pending.value));
const options = rows => rows.map(row => ({ value: String(row.id), label: row.name }));
const categoryOptions = computed(() => options(props.categories.filter(row => row.enabled && row.type === 'game' && (!props.actor.category_ids || props.actor.category_ids.map(String).includes(String(row.id))))));
const strategyOptions = computed(() => options(strategies.value));
const styleOptions = computed(() => styles.value.map(row => ({ value: row.key, label: row.label })));
const coverOptions = computed(() => options(covers.value));
const accountOptions = computed(() => eligible.value.map(row => ({ value: row.id, label: row.platform_name || `账号 ${row.id}` })));
const accountShortfall = computed(() => catalogsLoading.value || catalogError.value || !form.value.category_id || !form.value.platform
  ? 0 : Math.max(0, Number(form.value.target_count || 0) - accountOptions.value.length));

async function catalogPage(load) {
  const rows = [];
  const pageSize = 100;
  for (let page = 1; ; page++) {
    const result = await load({ page, page_size: pageSize });
    rows.push(...result.items);
    if (!result.items.length || rows.length >= result.total) return rows;
  }
}

watch(sourceReload, async (_, __, onCleanup) => {
  if (!internal) return;
  let active = true;
  onCleanup(() => { active = false; });
  sourceLoading.value = true;
  sourceError.value = '';
  try {
    const original = await work.get(form.value.source_work_id);
    if (!active) return;
    if (original.id !== form.value.source_work_id || !isReplicationID(original.category_id)) throw new Error('来源作品缺少有效类目');
    if (!props.task && !original.tags?.some(tag => tag.tag === 'viral')) throw new Error('请选择已标记为爆款的来源作品');
    const [publication, output] = await Promise.allSettled([
      isReplicationID(original.publication_id) ? publications.get(original.publication_id) : null,
      isReplicationID(original.composite_output_id) ? compose.getComposeOutput(original.composite_output_id) : null,
    ]);
    if (!active) return;
    const materialId = String(output.value?.trace?.material?.id || '');
    const [material] = await Promise.allSettled([isReplicationID(materialId) ? materials.get(materialId) : null]);
    if (!active) return;
    sourceContext.value = {
      cover: publication.value?.content?.cover_render?.template_id,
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
  const preset = form.value.content_preset;
  if (!preset.copywriting_style_id && styles.value.some(style => style.key === defaultStyle.value)) preset.copywriting_style_id = defaultStyle.value;
  if (!preset.cover_template_id && form.value.platform === source.value?.platform && covers.value.some(row => String(row.id) === sourceContext.value.cover)) {
    preset.cover_template_id = sourceContext.value.cover;
  }
}

watch([() => form.value.category_id, () => form.value.platform, source, reload], async ([category, platform, original], _, onCleanup) => {
  let active = true;
  onCleanup(() => { active = false; });
  strategies.value = []; eligible.value = []; styles.value = []; covers.value = [];
  catalogError.value = '';
  catalogsLoading.value = false;
  if (!category || !platform || (internal && !original)) return;
  catalogsLoading.value = true;
  try {
    const [strategyRows, accountRows, copy, coverRows] = await Promise.all([
      catalogPage(page => compose.listStrategies({ ...page, category_id: category, operator_id: props.actor.id, status: 'enabled' })),
      accounts.list({ user_id: props.actor.id, category_ids: category, platform, enabled: true }),
      publications.copyStyles(platform),
      catalogPage(page => images.listCoverTemplate({ ...page, category_id: category, platform, content_status: 'published', enabled: true })),
    ]);
    if (!active) return;
    strategies.value = strategyRows.filter(row => row.status === 'enabled' && String(row.category_id) === category &&
      String(row.operator_id) === String(props.actor.id) && String(row.team_id) === String(props.actor.team_id));
    styles.value = copy.styles;
    defaultStyle.value = copy.default_style;
    covers.value = coverRows.filter(row => row.enabled && row.published_revision > 0 && row.platform_codes?.includes(platform));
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
  form.value.content_preset = { copywriting_style_id: '', cover_template_id: '' };
  errors.value = {};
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
    validateOption('platform', form.value.platform, platforms.options.value, '请选择已启用的发布平台');
    validateOption('compose_strategy_id', form.value.compose_strategy_id, strategyOptions.value, '请选择当前类目可用的合成策略');
    validateOption('copywriting_style_id', form.value.content_preset.copywriting_style_id, styleOptions.value, '请选择当前平台可用的文案风格');
    validateOption('cover_template_id', form.value.content_preset.cover_template_id, coverOptions.value, '请选择当前类目可用的封面模板');
    errors.value = errorsFound;
    if (Object.keys(errorsFound).length || catalogsLoading.value || catalogError.value || sourceLoading.value || sourceError.value) return;
    pending.value = replicationRequest(replicationInput(form.value), currentTask.value?.revision);
  }
  const body = pending.value;
  busy.value = true;
  saveError.value = '';
  try {
    const saved = currentTask.value ? await api.update(currentTask.value.id, body) : await api.create(body);
    if (!isReplicationID(saved?.id)) throw new Error('响应缺少任务 ID');
    pending.value = null;
    emit('saved', saved);
  } catch (error) {
    const uncertain = replicationWriteUncertain(error);
    if (!uncertain) pending.value = null;
    conflict.value = Boolean(currentTask.value && error.status === 409);
    saveError.value = uncertain ? '保存结果待确认。重试会核实本次请求。' : error.message || '保存失败';
  } finally {
    busy.value = false;
  }
}
async function refreshRevision() {
  busy.value = true;
  try {
    const latest = await api.get(currentTask.value.id);
    if (latest.status !== 'pending' || latest.operator_id !== String(props.actor.id) || !isReplicationID(latest.revision)) {
      saveError.value = '任务已更新，当前状态无法保存。请返回详情。';
      return;
    }
    currentTask.value = latest;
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
    title: '退出复刻编辑', message: '保存结果待确认。退出后请先在复刻任务列表核对结果。', confirmText: '退出',
  })) return;
  emit('close');
}
</script>

<template>
  <ResourceOverlay visible kind="drawer" :width="800" form-actions :title="task ? '编辑复刻任务' : '新增复刻任务'" :busy="busy" @close="close">
    <FeedbackAlert v-if="saveError" :theme="pending ? 'warning' : 'error'" :message="saveError" />
    <FeedbackAlert v-if="sourceError" theme="error" :message="sourceError">
      <template #operation><t-button size="small" variant="text" @click="sourceReload++">重试</t-button></template>
    </FeedbackAlert>
    <FeedbackAlert v-if="platforms.error.value || catalogError" theme="error" :message="platforms.error.value || catalogError">
      <template #operation><t-button size="small" variant="text" @click="platforms.error.value ? platforms.reload() : reload++">重试</t-button></template>
    </FeedbackAlert>
    <t-loading :loading="sourceLoading" size="small">
      <ResourceForm v-if="!internal || source" @submit="submit">
        <ResourceSection title="基础信息" variant="form">
          <div class="resource-form-grid">
            <ReplicationField field="name" label="任务名称" required class="resource-form-full" :error="errors.name">
              <t-input v-model="form.name" :maxlength="60" :disabled="locked" @change="clearError('name')" />
            </ReplicationField>
            <template v-if="internal">
              <t-form-item label="来源作品" class="resource-form-full">
                <router-link :to="replicationLinks(form).source">{{ source.title || `作品 ${source.id}` }}</router-link>
                <router-link v-if="sourceContext.material" :to="replicationLinks({ material_id: sourceContext.material }).material">素材 {{ sourceContext.material }}</router-link>
                <span v-if="sourceContext.needsRecovery">原素材视频需重新抓取，抓取失败后可补传。</span>
                <span v-else-if="sourceContext.partial">原素材或封面记录暂不可用</span>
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
              <span v-if="internal" class="resource-form-value">{{ categories.find(row => String(row.id) === form.category_id)?.name || form.category_id }}</span>
              <t-select v-else :value="form.category_id" :options="categoryOptions" filterable :disabled="locked" @change="changeScope('category_id', $event)" />
            </ReplicationField>
            <ReplicationField field="platform" label="目标平台" required :error="errors.platform">
              <t-select :value="form.platform" :options="platforms.options.value" :loading="platforms.loading.value" :disabled="locked" :placeholder="platformLabel(form.platform, '请选择')" @change="changeScope('platform', $event)" />
            </ReplicationField>
          </div>
        </ResourceSection>
        <ResourceSection title="业务配置" variant="form">
          <div class="resource-form-grid">
            <ReplicationField field="compose_strategy_id" label="合成策略" required :error="errors.compose_strategy_id">
              <t-select v-model="form.compose_strategy_id" :options="strategyOptions" filterable :loading="catalogsLoading" :disabled="locked || !form.category_id || !form.platform" @change="clearError('compose_strategy_id')" />
            </ReplicationField>
            <ReplicationField field="target_count" label="目标成片数" required :error="errors.target_count">
              <t-input-number v-model="form.target_count" :min="1" :max="replicationTargetLimit" :disabled="locked" @change="clearError('target_count')" />
            </ReplicationField>
            <ReplicationField field="account_ids" label="发布账号" required class="resource-form-full" :error="errors.account_ids">
              <t-select v-model="form.account_ids" multiple filterable :options="accountOptions" :loading="catalogsLoading" :disabled="locked || !form.category_id || !form.platform" @change="clearError('account_ids')" />
              <span v-if="accountShortfall && !errors.account_ids">可用账号 {{ accountOptions.length }} 个，缺少 {{ accountShortfall }} 个</span>
            </ReplicationField>
            <ReplicationField field="copywriting_style_id" label="文案风格" required :error="errors.copywriting_style_id">
              <t-select v-model="form.content_preset.copywriting_style_id" :options="styleOptions" :loading="catalogsLoading" :disabled="locked || !form.platform" @change="clearError('copywriting_style_id')" />
            </ReplicationField>
            <ReplicationField field="cover_template_id" label="封面模板" required :error="errors.cover_template_id">
              <t-select v-model="form.content_preset.cover_template_id" :options="coverOptions" filterable :loading="catalogsLoading" :disabled="locked || !form.category_id || !form.platform" @change="clearError('cover_template_id')" />
            </ReplicationField>
          </div>
        </ResourceSection>
      </ResourceForm>
    </t-loading>
    <template #footer>
      <t-button theme="default" variant="outline" :disabled="busy" @click="close">取消</t-button>
      <t-button v-if="conflict" :loading="busy" @click="refreshRevision">读取最新版本</t-button>
      <t-button v-else theme="primary" :loading="busy" :disabled="sourceLoading || Boolean(sourceError) || catalogsLoading || Boolean(catalogError) || platforms.loading.value || Boolean(platforms.error.value)" @click="submit">{{ pending && !busy ? '重试' : '保存' }}</t-button>
    </template>
  </ResourceOverlay>
</template>
