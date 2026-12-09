<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createComposeClient } from '../../shared/api/compose.js'
import { createDiscoveryClient } from '../../shared/api/discovery.js'
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue'
import FormError from '../../shared/ui/feedback/FormError.vue'
import { isAdminRole } from '../../shared/utils/roles.js'
import { feedback } from '../../shared/ui/feedback/index.js'
import ResourceEmptyState from '../../shared/ui/resource/ResourceEmptyState.vue'
import ResourceFilterBar from '../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceForm from '../../shared/ui/resource/ResourceForm.vue'
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue'
import ResourceRowActions from '../../shared/ui/resource/ResourceRowActions.vue'
import ResourceStatusBadge from '../../shared/ui/resource/ResourceStatusBadge.vue'
import { opColumnWidth } from '../../shared/ui/resource/opColumnWidth.js'
import { vField } from './CommentsField.js'
import { createTemplateClient } from './TemplateApi.js'

const props = defineProps({
  visible: Boolean,
  actor: { type: Object, default: null },
  templateType: { type: String, default: '' },
})
const emit = defineEmits(['update:visible', 'select'])
const client = createTemplateClient()
const catalog = createDiscoveryClient()
const teamsClient = createComposeClient()
const scopeOptions = [{ value: 'personal', label: '我的' }, { value: 'team', label: '团队公共' }]
const typeOptions = [{ value: 'reply', label: '快捷回复' }, { value: 'first_comment', label: '首评引导' }]
const enabledOptions = [{ value: true, label: '已启用' }, { value: false, label: '已停用' }]
const blank = () => ({ scope: '', category_id: '', template_type: props.templateType, enabled: props.templateType ? true : '' })
const filters = ref(blank())
const applied = ref(blank())
const rows = ref([])
const categories = ref([])
const loading = ref(false)
const listError = ref(null)
const categoryError = ref('')
const teams = ref([])
const teamError = ref('')
const teamsLoading = ref(false)
const teamId = ref('')
const draft = ref(null)
const editing = ref(null)
const fields = ref({})
const confirmation = ref(null)
const busy = ref(false)
const mutationError = ref('')
const page = ref(1)
const pageSize = ref(10)
let sequence = 0
let disposed = false

const admin = computed(() => isAdminRole(props.actor))
const canManageTeam = computed(() => admin.value || props.actor?.role === 'senior_operator')
const canManagePersonal = computed(() => ['operator', 'senior_operator'].includes(props.actor?.role))
const ownerScopes = computed(() => scopeOptions.filter(({ value }) => value === 'team' ? canManageTeam.value : canManagePersonal.value))
const picking = computed(() => Boolean(props.templateType))
const hasFilters = computed(() => Object.entries(applied.value).some(([key, value]) => value !== '' && value !== blank()[key]))
const categoryOptions = computed(() => [{ value: '0', label: '通用' }, ...categories.value.map((row) => ({ value: String(row.id), label: row.name }))])
const ownsCategory = (id) => String(id) === '0' || props.actor?.category_ids?.some((category) => String(category) === String(id))
const canEdit = (row) => row.scope === 'team'
  ? admin.value || (canManageTeam.value && ownsCategory(row.category_id))
  : canManagePersonal.value
const canCopy = (row) => row.scope === 'team' && row.enabled && canManagePersonal.value
const categoryChoices = computed(() => categoryOptions.value.filter(({ value }) => {
  if (value === draft.value?.category_id || value === '0') return true
  const available = categories.value.some((category) => String(category.id) === value && category.enabled !== false)
  return available && (draft.value?.scope !== 'team' || admin.value || ownsCategory(value))
}))
const teamOptions = computed(() => teams.value.map((row) => ({ value: String(row.id), label: row.name })))
const optionLabel = (options, value) => options.find((option) => option.value === value)?.label || '—'
const categoryLabel = (id) => categoryOptions.value.find((option) => option.value === String(id))?.label || `类目 ${id}`
const columns = computed(() => [
  { colKey: 'title', title: '模板', minWidth: 164 },
  { colKey: 'category', title: '类目 / 用途', width: 120 },
  { colKey: 'scope', title: '归属', width: admin.value ? 120 : 88 },
  { colKey: 'enabled', title: '状态', width: 82 },
  ...(ownerScopes.value.length || picking.value ? [{
    colKey: 'actions', title: '操作', fixed: 'right',
    width: opColumnWidth(picking.value ? ['插入', '复制'] : canManageTeam.value && canManagePersonal.value ? ['复制', '编辑', '停用', '删除'] : ['编辑', '停用', '删除'], { variant: 'text' }),
  }] : []),
])

async function load() {
  const current = ++sequence
  listError.value = null
  loading.value = true
  try {
    const { items } = await client.list(applied.value)
    if (disposed || current !== sequence) return
    rows.value = items
    page.value = Math.min(page.value, Math.max(1, Math.ceil(items.length / pageSize.value)))
  } catch (error) {
    if (disposed || current !== sequence) return
    rows.value = []
    listError.value = error
  } finally {
    if (!disposed && current === sequence) loading.value = false
  }
}

async function loadCategories() {
  categoryError.value = ''
  try {
    const data = await catalog.listCategories({ scope: 'all', type: 'game' })
    if (!disposed) categories.value = data
  } catch (error) {
    if (!disposed) categoryError.value = error.message
  }
}

async function loadTeams() {
  teamsLoading.value = true
  teamError.value = ''
  try {
    const data = await teamsClient.listTeams()
    if (!disposed) teams.value = data
  } catch (error) {
    if (!disposed) teamError.value = error.message
  } finally {
    teamsLoading.value = false
  }
}

function query() {
  applied.value = { ...filters.value }
  page.value = 1
  load()
}

function reset() {
  filters.value = blank()
  query()
}

function templateFields(row) {
  return {
    scope: row.scope,
    category_id: String(row.category_id),
    template_type: row.template_type,
    title: row.title,
    content: row.content,
    enabled: row.enabled,
  }
}

function edit(row = null) {
  if (busy.value || (row ? !canEdit(row) : !ownerScopes.value.length)) return
  editing.value = row
  teamId.value = ''
  fields.value = {}
  mutationError.value = ''
  draft.value = row ? templateFields(row) : {
    scope: ownerScopes.value[0].value, category_id: '0', template_type: 'reply', title: '', content: '', enabled: true,
  }
}

async function mutate(request, message) {
  busy.value = true
  mutationError.value = ''
  try {
    await request()
    if (disposed) return
    draft.value = null
    confirmation.value = null
    feedback.toast.success(message)
    await load()
  } catch (error) {
    if (disposed) return
    if (draft.value || confirmation.value) mutationError.value = error.message
    else feedback.toast.error(error.message)
  } finally {
    busy.value = false
  }
}

function changeScope(scope) {
  if (scope === 'team' && !admin.value && !ownsCategory(draft.value.category_id)) draft.value.category_id = '0'
}

function save() {
  if (busy.value || !draft.value) return
  const input = { ...draft.value, title: draft.value.title.trim(), content: draft.value.content.trim() }
  const row = editing.value
  const needsTeam = admin.value && !row
  fields.value = {
    title: input.title ? '' : '请输入模板标题',
    content: input.content ? '' : '请输入模板正文',
    team: needsTeam && !teamId.value ? '请选择运营团队' : '',
  }
  if (Object.values(fields.value).some(Boolean)) return
  if (needsTeam) input.team_id = teamId.value
  return mutate(() => row ? client.update(row.id, { ...input, revision: row.revision }) : client.create(input), '已保存模板')
}

function copy(row) {
  if (busy.value || !canCopy(row)) return
  return mutate(() => client.copyToPersonal(row.id), '已复制到我的模板')
}

function confirm(row, action) {
  if (busy.value || !canEdit(row)) return
  mutationError.value = ''
  confirmation.value = { row, action, label: action === 'delete' ? '删除' : row.enabled ? '停用' : '启用' }
}

function runConfirmedAction() {
  if (busy.value || !confirmation.value) return
  const { row, action, label } = confirmation.value
  return mutate(() => action === 'delete'
    ? client.delete(row.id, row.revision)
    : client.update(row.id, { enabled: !row.enabled, revision: row.revision }), `已${label}模板`)
}

onMounted(() => {
  load()
  loadCategories()
})
watch(admin, (value) => { if (value) loadTeams() }, { immediate: true })
onBeforeUnmount(() => { disposed = true })
</script>

<template>
  <ResourceOverlay
    :visible="visible" :title="picking ? '选用评论模板' : '评论模板'" kind="drawer" :busy="busy"
    @update:visible="emit('update:visible', $event)"
  >
    <template #alert>
      <FeedbackAlert v-if="categoryError || teamError" theme="error"
        :message="[categoryError && `类目加载失败（${categoryError}）`, teamError && `运营团队加载失败（${teamError}）`].filter(Boolean).join('；')">
        <t-button v-if="categoryError" variant="text" @click="loadCategories">重试类目</t-button>
        <t-button v-if="teamError" variant="text" @click="loadTeams">重试运营团队</t-button>
      </FeedbackAlert>
    </template>
    <ResourceFilterBar class="template-filters">
      <label class="wt-filter-field">
        <span class="wt-filter-field__label">归属</span>
        <t-select v-model="filters.scope" :options="scopeOptions" placeholder="全部" clearable />
      </label>
      <label class="wt-filter-field">
        <span class="wt-filter-field__label">游戏类目</span>
        <t-select v-model="filters.category_id" :options="categoryOptions" placeholder="全部" clearable filterable />
      </label>
      <label v-if="!picking" class="wt-filter-field">
        <span class="wt-filter-field__label">用途</span>
        <t-select v-model="filters.template_type" :options="typeOptions" placeholder="全部" clearable />
      </label>
      <label v-if="!picking" class="wt-filter-field">
        <span class="wt-filter-field__label">状态</span>
        <t-select v-model="filters.enabled" :options="enabledOptions" placeholder="全部" clearable />
      </label>
      <div class="wt-filter-actions">
        <t-button theme="primary" :disabled="busy" @click="query">查询</t-button>
        <t-button theme="default" variant="outline" :disabled="busy" @click="reset">重置</t-button>
        <t-button v-if="!picking && ownerScopes.length" variant="outline" :disabled="busy" @click="edit()">新增</t-button>
      </div>
    </ResourceFilterBar>
    <t-table
      class="resource-data-table resource-embedded-table" row-key="id" :data="rows" :columns="columns" :loading="loading"
      :pagination="{ current: page, pageSize, total: rows.length, pageSizeOptions: [10, 20, 50], showJumper: false }"
      @page-change="(next) => { page = next.current; pageSize = next.pageSize }"
    >
      <template #title="{ row }">
        <strong>{{ row.title }}</strong>
        <div class="template-content">{{ row.content }}</div>
      </template>
      <template #category="{ row }">{{ categoryLabel(row.category_id) }}<br />{{ optionLabel(typeOptions, row.template_type) }}</template>
      <template #scope="{ row }">
        {{ optionLabel(scopeOptions, row.scope) }}
        <template v-if="admin && row.team_id"><br />{{ teamOptions.find((option) => option.value === row.team_id)?.label || `团队 ${row.team_id}` }}</template>
      </template>
      <template #enabled="{ row }"><ResourceStatusBadge :tone="row.enabled ? 'success' : 'neutral'" :label="row.enabled ? '已启用' : '已停用'" /></template>
      <template #actions="{ row }">
        <ResourceRowActions>
          <t-button v-if="picking && row.enabled" variant="text" size="small" :disabled="busy" @click="emit('select', row)">插入</t-button>
          <t-button v-if="canCopy(row)" variant="text" size="small" :disabled="busy" @click="copy(row)">复制</t-button>
          <template v-if="!picking && canEdit(row)">
            <t-button variant="text" size="small" :disabled="busy" @click="edit(row)">编辑</t-button>
            <t-button variant="text" size="small" :disabled="busy" @click="confirm(row, 'toggle')">{{ row.enabled ? '停用' : '启用' }}</t-button>
            <t-button variant="text" size="small" theme="danger" :disabled="busy" @click="confirm(row, 'delete')">删除</t-button>
          </template>
        </ResourceRowActions>
      </template>
      <template #empty>
        <ResourceEmptyState v-if="listError?.status === 403" title="暂无模板查看权限" :description="listError.message" />
        <ResourceEmptyState v-else-if="listError" title="模板加载失败" :description="listError.message"><t-button variant="outline" @click="load">重试</t-button></ResourceEmptyState>
        <ResourceEmptyState v-else-if="!loading && hasFilters" title="当前条件下没有模板"><t-button variant="outline" @click="reset">重置筛选</t-button></ResourceEmptyState>
        <ResourceEmptyState v-else-if="!loading" :title="picking ? '暂无可用模板' : '暂无评论模板'" />
      </template>
    </t-table>
  </ResourceOverlay>
  <ResourceOverlay v-if="draft" :visible="true" :busy="busy" :title="editing ? '编辑评论模板' : '新增评论模板'" form-actions @close="draft = null">
    <template #alert><FeedbackAlert v-if="mutationError" theme="error" :message="mutationError" /></template>
    <ResourceForm>
      <t-form-item v-if="admin && !editing" label="运营团队" required-mark>
        <t-select v-model="teamId" :options="teamOptions" v-field="{ label: '运营团队', errorId: fields.team ? 'template-team-error' : '' }" :loading="teamsLoading" :disabled="busy" filterable @change="fields.team = ''" />
        <FormError id="template-team-error" :message="fields.team" />
      </t-form-item>
      <t-form-item label="归属" required-mark>
        <t-select v-model="draft.scope" :options="ownerScopes" v-field="{ label: '模板归属' }" :disabled="busy || Boolean(editing)" @change="changeScope" />
      </t-form-item>
      <t-form-item label="游戏类目" required-mark>
        <t-select v-model="draft.category_id" :options="categoryChoices" v-field="{ label: '模板类目' }" :disabled="busy" filterable />
      </t-form-item>
      <t-form-item label="用途" required-mark>
        <t-select v-model="draft.template_type" :options="typeOptions" v-field="{ label: '模板用途' }" :disabled="busy" />
      </t-form-item>
      <t-form-item label="模板标题" required-mark>
        <t-input v-model="draft.title" :maxlength="128" v-field="{ label: '模板标题', errorId: fields.title ? 'template-title-error' : '' }" :disabled="busy" @change="fields.title = ''" />
        <FormError id="template-title-error" :message="fields.title" />
      </t-form-item>
      <t-form-item label="话术正文" required-mark>
        <t-textarea v-model="draft.content" :maxlength="4096" v-field="{ label: '话术正文', errorId: fields.content ? 'template-content-error' : '' }" :autosize="{ minRows: 4, maxRows: 8 }" :disabled="busy" @change="fields.content = ''" />
        <FormError id="template-content-error" :message="fields.content" />
      </t-form-item>
      <t-form-item><t-checkbox v-model="draft.enabled" :disabled="busy">启用模板</t-checkbox></t-form-item>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" :disabled="busy" @click="draft = null">取消</t-button>
      <t-button :loading="busy" @click="save">保存</t-button>
    </template>
  </ResourceOverlay>
  <ResourceOverlay v-if="confirmation" :visible="true" :busy="busy" :title="`${confirmation.label}模板`" form-actions @close="confirmation = null">
    <template #alert><FeedbackAlert v-if="mutationError" theme="error" :message="mutationError" /></template>
    <p v-if="confirmation.action === 'delete'">将永久删除模板「{{ confirmation.row.title }}」。已有评论与回复会保留，删除的模板无法恢复。</p>
    <p v-else>将{{ confirmation.label }}模板「{{ confirmation.row.title }}」。{{ confirmation.row.enabled ? '停用后将从可选模板中移除。' : '启用后将重新出现在可选模板中。' }}</p>
    <template #footer>
      <t-button theme="default" :disabled="busy" @click="confirmation = null">取消</t-button>
      <t-button :theme="confirmation.action === 'delete' ? 'danger' : 'primary'" :loading="busy" @click="runConfirmedAction">{{ confirmation.label }}</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.template-filters :deep(.wt-filter-field) { flex-basis: 112px; }
.template-filters .wt-filter-actions :deep(.t-button) { min-height: 36px; }
.template-content { overflow-wrap: anywhere; white-space: pre-wrap; }
</style>
