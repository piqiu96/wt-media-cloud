<script setup>
import { computed, ref, useId, watch } from 'vue';
import { createDiscoveryClient } from '../../shared/api/discovery.js';
import ResourceEmptyState from '../../shared/ui/resource/ResourceEmptyState.vue';
import ResourceFilterBar from '../../shared/ui/resource/ResourceFilterBar.vue';
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue';
import { ACCOUNT_PLATFORM_OPTIONS, platformLabel } from '../../shared/utils/platforms.js';
import { vField } from './CommentsField.js';
import { createTemplateClient } from './TemplateApi.js';

const props = defineProps({
  visible: Boolean,
  templateType: { type: String, default: 'first_comment' },
  platform: String,
  categoryId: [String, Number],
});
const emit = defineEmits(['select', 'update:visible']);
const client = createTemplateClient();
const catalog = createDiscoveryClient();
const radioName = `interaction-template-${useId()}`;
const scopeOptions = [{ value: 'personal', label: '我的' }, { value: 'team', label: '团队公共' }];
const platforms = [{ value: 'general', label: '通用' }, ...ACCOUNT_PLATFORM_OPTIONS];
const blankFilters = () => ({ platform: '', category: '', scope: '', keyword: '' });
const filters = ref(blankFilters());
const rows = ref([]);
const categories = ref([]);
const selectedID = ref('');
const loading = ref(false);
const listError = ref(null);
let sequence = 0;

const categoryOf = row => String(row.category_id ?? '0');
const categoryOptions = computed(() => {
  const options = new Map([['0', '通用']]);
  for (const category of categories.value) options.set(String(category.id), category.name);
  for (const id of [filters.value.category, ...rows.value.map(categoryOf)]) {
    if (id && !options.has(id)) options.set(id, `类目 ${id}`);
  }
  return [...options].map(([value, label]) => ({ value, label }));
});
const categoryNames = computed(() => new Map(categoryOptions.value.map(option => [option.value, option.label])));
const matchingRows = computed(() => {
  const { platform, category, scope, keyword } = filters.value;
  const search = (keyword || '').trim().toLocaleLowerCase();
  return rows.value.filter(template => {
    const templatePlatform = template.platform || 'general';
    const templateCategory = categoryOf(template);
    return (!platform || templatePlatform === platform || templatePlatform === 'general') &&
      (!category || templateCategory === category || templateCategory === '0') &&
      (!scope || template.scope === scope) &&
      (!search || [template.title, template.content].some(value => value.toLocaleLowerCase().includes(search)));
  });
});
const selected = computed(() => matchingRows.value.find(row => String(row.id) === selectedID.value));
const hasFilters = computed(() => Object.values(filters.value).some(value => value?.trim()));
const emptyState = computed(() => {
  if (listError.value) return listError.value.status === 403 ? 'forbidden' : 'error';
  return rows.value.length && hasFilters.value ? 'filtered-empty' : 'empty';
});
const emptyTitles = {
  empty: '暂无可用模板',
  'filtered-empty': '没有符合筛选条件的模板',
  forbidden: '无权查看评论模板',
  error: '模板加载失败',
};

function resetFilters() {
  filters.value = blankFilters();
}
function close() {
  selectedID.value = '';
  emit('update:visible', false);
}
function confirm() {
  if (!props.visible || loading.value || !selected.value) return;
  const template = selected.value;
  selectedID.value = '';
  emit('select', template);
  emit('update:visible', false);
}
async function loadTemplates() {
  const request = ++sequence;
  const type = props.templateType;
  const current = () => props.visible && request === sequence && type === props.templateType;
  selectedID.value = '';
  rows.value = [];
  loading.value = true;
  listError.value = null;
  try {
    const { items } = await client.list({ template_type: type, enabled: true });
    if (!Array.isArray(items)) throw new Error('模板列表返回不完整');
    if (current()) rows.value = items.filter(row => row.enabled === true && row.template_type === type);
  } catch (error) {
    if (current()) listError.value = error;
  } finally {
    if (current()) loading.value = false;
  }
}
function handleEmpty() {
  if (emptyState.value === 'error') loadTemplates();
  if (emptyState.value === 'filtered-empty') resetFilters();
}
watch(matchingRows, () => {
  if (!selected.value) selectedID.value = '';
});
watch(() => [props.visible, props.templateType, props.platform, props.categoryId], ([visible], _, onCleanup) => {
  if (!visible) return;
  let active = true;
  onCleanup(() => { sequence++; active = false; });
  filters.value = { ...blankFilters(), platform: props.platform || '', category: String(props.categoryId ?? '') };
  loadTemplates();
  // 类目名称不可用时，仍可按模板返回的类目 ID 筛选。
  catalog.listCategories({ scope: 'all', type: 'game' }).then(data => {
    if (active && Array.isArray(data)) categories.value = data;
  }).catch(() => {});
}, { immediate: true });
</script>

<template>
  <ResourceOverlay :visible="visible" title="选用评论模板" :width="loading || matchingRows.length ? 960 : 560"
    @update:visible="!$event && close()">
    <ResourceFilterBar class="interaction-template-filters">
      <label class="wt-filter-field wt-filter-field--wide">
        <span class="wt-filter-field__label">关键词</span>
        <t-input v-model="filters.keyword" v-field="{ label: '关键词' }" data-testid="interaction-template-keyword"
          clearable placeholder="模板标题或正文" />
      </label>
      <label class="wt-filter-field">
        <span class="wt-filter-field__label">平台</span>
        <t-select v-model="filters.platform" v-field="{ label: '平台' }" data-testid="interaction-template-platform"
          :options="platforms" clearable placeholder="全部" />
      </label>
      <label class="wt-filter-field">
        <span class="wt-filter-field__label">类目</span>
        <t-select v-model="filters.category" v-field="{ label: '类目' }" data-testid="interaction-template-category"
          :options="categoryOptions" clearable filterable placeholder="全部" />
      </label>
      <label class="wt-filter-field">
        <span class="wt-filter-field__label">归属</span>
        <t-select v-model="filters.scope" v-field="{ label: '归属' }" data-testid="interaction-template-scope"
          :options="scopeOptions" clearable placeholder="全部" />
      </label>
      <div class="wt-filter-actions">
        <t-button theme="default" variant="base" @click="resetFilters">清空筛选</t-button>
      </div>
    </ResourceFilterBar>

    <p v-if="loading" class="interaction-template-loading" role="status">正在加载模板</p>
    <ResourceEmptyState v-else-if="!matchingRows.length" :variant="emptyState" :title="emptyTitles[emptyState]" @action="handleEmpty" />
    <t-radio-group v-else v-model="selectedID" :name="radioName" class="interaction-template-options" role="radiogroup" aria-label="评论模板">
      <t-radio v-for="template in matchingRows" :key="template.id" :value="String(template.id)" class="interaction-template-option"
        :class="{ 'is-selected': selectedID === String(template.id) }" :data-testid="`interaction-template-row-${template.id}`">
        <span class="interaction-template-title">{{ template.title }}</span>
        <span class="interaction-template-meta">
          {{ [platformLabel(template.platform, '通用平台'), categoryNames.get(categoryOf(template)), scopeOptions.find(option => option.value === template.scope)?.label].filter(Boolean).join(' · ') }}
        </span>
        <span class="interaction-template-content">{{ template.content }}</span>
      </t-radio>
    </t-radio-group>

    <template #footer>
      <t-button theme="primary" variant="base" :disabled="loading || !selected" @click="confirm">确定</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.interaction-template-filters :deep(.wt-filter-field) { flex-basis: 128px; }
.interaction-template-filters :deep(.wt-filter-field--wide) { flex-basis: 220px; }
.interaction-template-loading { margin: 0; padding-block: 24px; text-align: center; }
.interaction-template-options { display: grid; width: 100%; gap: 8px; max-height: min(48dvh, 432px); overflow: auto; }
.interaction-template-option {
  box-sizing: border-box; display: flex; align-items: flex-start; border: 1px solid var(--wt-border);
  border-radius: var(--wt-radius-md); padding: 12px; margin: 0; min-width: 0;
}
.interaction-template-option:hover, .interaction-template-option:focus-within { border-color: var(--wt-primary); }
.interaction-template-option.is-selected { border-color: var(--wt-primary); background: var(--wt-info-bg); }
.interaction-template-option :deep(.t-radio__input) { flex-shrink: 0; margin-top: 3px; }
.interaction-template-option :deep(.t-radio__label) { min-width: 0; white-space: normal; }
.interaction-template-title, .interaction-template-meta, .interaction-template-content { display: block; overflow-wrap: anywhere; }
.interaction-template-title, .interaction-template-content { color: var(--wt-text-primary); }
.interaction-template-meta { color: var(--wt-text-secondary); font-size: var(--wt-font-size-assist); }
.interaction-template-content { margin-top: 4px; white-space: pre-wrap; }
</style>
