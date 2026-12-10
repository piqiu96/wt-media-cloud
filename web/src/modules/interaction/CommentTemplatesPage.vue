<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { createComposeClient } from '../../shared/api/compose.js'
import { createDiscoveryClient } from '../../shared/api/discovery.js'
import { createSessionClient } from '../../shared/api/session.js'
import { ACCOUNT_PLATFORM_OPTIONS, platformLabel } from '../../shared/utils/platforms.js'
import { isAdminRole } from '../../shared/utils/roles.js'
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue'
import FormError from '../../shared/ui/feedback/FormError.vue'
import { feedback } from '../../shared/ui/feedback/index.js'
import ResourceCard from '../../shared/ui/resource/ResourceCard.vue'
import ResourceEmptyState from '../../shared/ui/resource/ResourceEmptyState.vue'
import ResourceFilterBar from '../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceForm from '../../shared/ui/resource/ResourceForm.vue'
import ResourceId from '../../shared/ui/resource/ResourceId.vue'
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue'
import ResourcePageLayout from '../../shared/ui/resource/ResourcePageLayout.vue'
import ResourceRowActions from '../../shared/ui/resource/ResourceRowActions.vue'
import { opColumnWidth } from '../../shared/ui/resource/opColumnWidth.js'
import { vField } from './CommentsField.js'
import { createTemplateClient } from './TemplateApi.js'

const client = createTemplateClient()
const session = createSessionClient()
const catalog = createDiscoveryClient()
const teamsClient = createComposeClient()

const scopeOptions = [
  { value: 'personal', label: '我的' },
  { value: 'team', label: '团队' },
]
const typeOptions = [
  { value: 'first_comment', label: '首评引导' },
  { value: 'reply', label: '快捷回复' },
]
const enabledOptions = [
  { value: true, label: '已启用' },
  { value: false, label: '已停用' },
]
const formPlatformOptions = [
  { value: '', label: '通用平台' },
  ...ACCOUNT_PLATFORM_OPTIONS,
]
const blank = () => ({ keyword: '', platform: '', category_id: '', scope: '', enabled: '' })

const actor = ref(null)
const actorError = ref('')
const filters = ref(blank())
const applied = ref(blank())
const rows = ref([])
const categories = ref([])
const teams = ref([])
const loading = ref(false)
const listError = ref(null)
const categoryError = ref('')
const teamError = ref('')
const teamsLoading = ref(false)
const draft = ref(null)
const editing = ref(null)
const teamId = ref('')
const fields = ref({})
const busy = ref(false)
const togglingId = ref('')
const mutationError = ref('')
const page = ref(1)
const pageSize = ref(10)
let sequence = 0
let disposed = false

const admin = computed(() => isAdminRole(actor.value))
const canManageTeam = computed(() => admin.value || actor.value?.role === 'senior_operator')
const canManagePersonal = computed(() => ['operator', 'senior_operator'].includes(actor.value?.role))
const ownerScopes = computed(() => scopeOptions.filter(({ value }) => (value === 'team' ? canManageTeam.value : canManagePersonal.value)))
const hasFilters = computed(() => Object.values(applied.value).some((value) => value !== '' && value !== undefined && value !== null))
const categoryOptions = computed(() => [
  { value: '0', label: '通用类目' },
  ...categories.value.map((row) => ({ value: String(row.id), label: row.name })),
])
const ownsCategory = (id) => String(id) === '0' || actor.value?.category_ids?.some((category) => String(category) === String(id))
const canEdit = (row) => (row.scope === 'team'
  ? admin.value || (canManageTeam.value && ownsCategory(row.category_id))
  : canManagePersonal.value)
const canCopy = (row) => row.scope === 'team' && row.enabled && canManagePersonal.value
const categoryChoices = computed(() => categoryOptions.value.filter(({ value }) => {
  if (value === draft.value?.category_id || value === '0') return true
  const available = categories.value.some((category) => String(category.id) === value && category.enabled !== false)
  return available && (draft.value?.scope !== 'team' || admin.value || ownsCategory(value))
}))
const teamOptions = computed(() => teams.value.map((row) => ({ value: String(row.id), label: row.name })))
const optionLabel = (options, value) => options.find((option) => option.value === value)?.label || '—'
const categoryLabel = (id) => categoryOptions.value.find((option) => option.value === String(id))?.label || `类目 ${id}`

const filteredRows = computed(() => {
  const kw = applied.value.keyword.trim().toLowerCase()
  if (!kw) return rows.value
  return rows.value.filter((row) => `${row.title || ''} ${row.content || ''}`.toLowerCase().includes(kw))
})
const pagedRows = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return filteredRows.value.slice(start, start + pageSize.value)
})

const columns = computed(() => [
  { colKey: 'id', title: '模板 ID', width: 120 },
  { colKey: 'title', title: '模板名称', width: 180, ellipsis: true },
  { colKey: 'content', title: '模板正文', minWidth: 240 },
  { colKey: 'platform', title: '适用平台', width: 104 },
  { colKey: 'category', title: '类目 / 用途', width: 148 },
  { colKey: 'scope', title: '归属', width: admin.value ? 120 : 88 },
  { colKey: 'enabled', title: '状态', width: 96 },
  ...(ownerScopes.value.length ? [{
    colKey: 'actions',
    title: '操作',
    fixed: 'right',
    width: opColumnWidth(canManageTeam.value && canManagePersonal.value ? ['复制', '编辑', '删除'] : ['编辑', '删除'], { variant: 'text' }) + 24,
  }] : []),
])

async function loadActor() {
  actorError.value = ''
  try {
    const user = await session.me()
    if (!disposed) actor.value = user
    if (!disposed && isAdminRole(user)) void loadTeams()
  } catch (error) {
    if (!disposed) actorError.value = error.message || '会话信息加载失败'
  }
}

async function loadCategories() {
  categoryError.value = ''
  try {
    const data = await catalog.listCategories({ scope: 'all', type: 'game' })
    if (!disposed) categories.value = data
  } catch (error) {
    if (!disposed) categoryError.value = error.message || '类目加载失败'
  }
}

async function loadTeams() {
  teamsLoading.value = true
  teamError.value = ''
  try {
    const data = await teamsClient.listTeams()
    if (!disposed) teams.value = data
  } catch (error) {
    if (!disposed) teamError.value = error.message || '运营团队加载失败'
  } finally {
    if (!disposed) teamsLoading.value = false
  }
}

async function load() {
  const current = ++sequence
  listError.value = null
  loading.value = true
  try {
    const params = {}
    if (applied.value.platform) params.platform = applied.value.platform
    if (applied.value.category_id !== '') params.category_id = applied.value.category_id
    if (applied.value.scope) params.scope = applied.value.scope
    if (applied.value.enabled !== '') params.enabled = applied.value.enabled
    const { items } = await client.list(params)
    if (disposed || current !== sequence) return
    rows.value = items || []
    page.value = Math.min(page.value, Math.max(1, Math.ceil(filteredRows.value.length / pageSize.value)))
  } catch (error) {
    if (disposed || current !== sequence) return
    rows.value = []
    listError.value = error
  } finally {
    if (!disposed && current === sequence) loading.value = false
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

function openEditor(row = null) {
  if (busy.value || (row ? !canEdit(row) : !ownerScopes.value.length)) return
  editing.value = row
  teamId.value = ''
  fields.value = {}
  mutationError.value = ''
  draft.value = row ? {
    scope: row.scope,
    platform: row.platform || '',
    category_id: String(row.category_id ?? '0'),
    template_type: row.template_type,
    title: row.title,
    content: row.content,
    enabled: row.enabled,
  } : {
    scope: ownerScopes.value[0].value,
    platform: '',
    category_id: '0',
    template_type: 'first_comment',
    title: '',
    content: '',
    enabled: true,
  }
}

function closeEditor() {
  if (busy.value) return
  draft.value = null
  editing.value = null
  fields.value = {}
  mutationError.value = ''
}

function validate() {
  const next = {}
  if (admin.value && !editing.value && !teamId.value) next.team_id = '请选择运营团队'
  const title = draft.value.title.trim()
  const content = draft.value.content.trim()
  if (!title) next.title = '请输入模板名称'
  else if ([...title].length > 128) next.title = '模板名称不能超过 128 个字符'
  if (!content) next.content = '请输入模板正文'
  else if ([...content].length > 4096) next.content = '模板正文不能超过 4096 个字符'
  fields.value = next
  return !Object.keys(next).length
}

async function save() {
  if (busy.value || !draft.value || !validate()) return
  busy.value = true
  mutationError.value = ''
  try {
    const payload = {
      platform: draft.value.platform || '',
      category_id: draft.value.category_id,
      template_type: draft.value.template_type,
      title: draft.value.title.trim(),
      content: draft.value.content.trim(),
    }
    if (editing.value) {
      await client.update(editing.value.id, { revision: String(editing.value.revision), ...payload })
    } else {
      await client.create({
        scope: draft.value.scope,
        enabled: true,
        ...(admin.value ? { team_id: teamId.value } : {}),
        ...payload,
      })
    }
    feedback.toast.success('已保存评论模板')
    draft.value = null
    editing.value = null
    await load()
  } catch (error) {
    mutationError.value = error.message || '保存失败'
  } finally {
    busy.value = false
  }
}

async function toggleEnabled(row, nextEnabled = !row.enabled) {
  if (busy.value || togglingId.value || !canEdit(row)) return
  const actionLabel = nextEnabled ? '启用' : '停用'
  const confirmed = await feedback.confirmWarning({
    title: `${actionLabel}评论模板`,
    message: `确认${actionLabel}模板「${row.title}」？`,
    confirmText: actionLabel,
    cancelText: '取消',
  })
  if (!confirmed) return
  togglingId.value = String(row.id)
  try {
    await client.update(row.id, { revision: String(row.revision), enabled: Boolean(nextEnabled) })
    feedback.toast.success(nextEnabled ? '已启用模板' : '已停用模板')
    await load()
  } catch (error) {
    feedback.toast.error(error.message || '操作失败')
  } finally {
    togglingId.value = ''
  }
}

async function copyTemplate(row) {
  if (busy.value || !canCopy(row)) return
  busy.value = true
  try {
    await client.copyToPersonal(row.id)
    feedback.toast.success('已复制到我的模板')
    await load()
  } catch (error) {
    feedback.toast.error(error.message || '复制失败')
  } finally {
    busy.value = false
  }
}

async function removeTemplate(row) {
  if (busy.value || !canEdit(row)) return
  const confirmed = await feedback.confirmWarning({
    title: '删除评论模板',
    message: `确认删除模板「${row.title}」？删除后无法恢复。`,
    confirmText: '删除',
    cancelText: '取消',
    danger: true,
  })
  if (!confirmed) return
  busy.value = true
  try {
    await client.delete(row.id, String(row.revision))
    feedback.toast.success('已删除评论模板')
    await load()
  } catch (error) {
    feedback.toast.error(error.message || '删除失败')
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  void loadActor()
  void loadCategories()
  void load()
})
onBeforeUnmount(() => { disposed = true })
</script>

<template>
  <ResourcePageLayout title="评论模板" class="resource-visual-approved resource-list-page">
    <template v-if="ownerScopes.length" #actions>
      <t-button theme="primary" :disabled="busy" @click="openEditor()">新增模板</t-button>
    </template>
    <template #alert>
      <FeedbackAlert v-if="actorError || categoryError || teamError" theme="error"
        :message="[actorError, categoryError, teamError].filter(Boolean).join('；')">
        <t-button v-if="actorError" variant="text" @click="loadActor">重试</t-button>
        <t-button v-if="categoryError" variant="text" @click="loadCategories">重试加载类目</t-button>
      </FeedbackAlert>
    </template>
    <ResourceCard class="resource-list-panel">
      <ResourceFilterBar>
        <label class="wt-filter-field wt-filter-field--wide">
          <span class="wt-filter-field__label">关键词</span>
          <t-input v-model="filters.keyword" clearable placeholder="模板名称或正文" @enter="query" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">平台</span>
          <t-select v-model="filters.platform" :options="ACCOUNT_PLATFORM_OPTIONS" clearable placeholder="全部" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">类目</span>
          <t-select v-model="filters.category_id" :options="categoryOptions" clearable filterable placeholder="全部" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">归属</span>
          <t-select v-model="filters.scope" :options="scopeOptions" clearable placeholder="全部" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">状态</span>
          <t-select v-model="filters.enabled" :options="enabledOptions" clearable placeholder="全部" />
        </label>
        <div class="wt-filter-actions">
          <t-button theme="primary" @click="query">查询</t-button>
          <t-button theme="default" variant="base" @click="reset">重置</t-button>
        </div>
      </ResourceFilterBar>
      <ResourceEmptyState v-if="listError" :variant="listError.status === 403 ? 'forbidden' : 'error'"
        :title="listError.status === 403 ? '无权查看评论模板' : '评论模板加载失败'" :description="listError.message" @action="load" />
      <t-table v-else class="resource-data-table" row-key="id" table-layout="fixed" :columns="columns" :data="pagedRows"
        :loading="loading" :disable-data-page="true"
        :pagination="{ current: page, pageSize, total: filteredRows.length, pageSizeOptions: [10, 20, 50], showJumper: false }"
        @page-change="p => { page = p.current; pageSize = p.pageSize }">
        <template #id="{ row }">
          <ResourceId :value="row.id" label="模板 ID" />
        </template>
        <template #title="{ row }">
          <span class="template-name" :title="row.title">{{ row.title }}</span>
        </template>
        <template #content="{ row }">
          <span class="template-content-preview" :title="row.content">{{ row.content || '—' }}</span>
        </template>
        <template #platform="{ row }">{{ row.platform ? platformLabel(row.platform) : '通用平台' }}</template>
        <template #category="{ row }">
          <div>{{ categoryLabel(row.category_id) }}</div>
          <small>{{ optionLabel(typeOptions, row.template_type) }}</small>
        </template>
        <template #scope="{ row }">
          {{ optionLabel(scopeOptions, row.scope) }}
          <small v-if="admin && row.team_id">团队 {{ row.team_id }}</small>
        </template>
        <template #enabled="{ row }">
          <t-switch
            v-if="canEdit(row)"
            :value="row.enabled"
            :label="['启用', '停用']"
            :loading="togglingId === String(row.id)"
            :disabled="busy || Boolean(togglingId)"
            @change="value => toggleEnabled(row, value)"
          />
          <t-switch v-else :value="row.enabled" :label="['启用', '停用']" disabled title="当前角色仅可查看模板状态" />
        </template>
        <template #actions="{ row }">
          <ResourceRowActions>
            <t-button v-if="canCopy(row)" variant="text" size="small" :disabled="busy" @click="copyTemplate(row)">复制</t-button>
            <t-button v-if="canEdit(row)" variant="text" size="small" :disabled="busy" @click="openEditor(row)">编辑</t-button>
            <t-button v-if="canEdit(row)" theme="danger" variant="text" size="small" :disabled="busy" @click="removeTemplate(row)">删除</t-button>
          </ResourceRowActions>
        </template>
        <template #empty>
          <ResourceEmptyState v-if="!loading" :variant="hasFilters ? 'filtered-empty' : 'empty'"
            :title="hasFilters ? '没有符合筛选条件的模板' : '暂无评论模板'" @action="reset" />
        </template>
      </t-table>
    </ResourceCard>

    <ResourceOverlay v-if="draft" visible :title="editing ? '编辑评论模板' : '新增评论模板'" :width="640" :busy="busy" form-actions @close="closeEditor">
      <template #alert>
        <FeedbackAlert v-if="mutationError" theme="error" :message="mutationError" />
      </template>
      <ResourceForm @submit="save">
        <div class="template-form-grid">
          <t-form-item v-if="!editing && ownerScopes.length > 1" label="归属" required-mark>
            <t-radio-group v-model="draft.scope" :options="ownerScopes" :disabled="busy" />
          </t-form-item>
          <t-form-item v-if="admin && !editing" label="运营团队" required-mark>
            <t-select v-model="teamId" :options="teamOptions" :loading="teamsLoading" placeholder="请选择运营团队" :disabled="busy"
              v-field="{ label: '运营团队', errorId: fields.team_id ? 'tpl-team-err' : '' }" />
            <FormError id="tpl-team-err" :message="fields.team_id" />
          </t-form-item>
          <t-form-item label="适用平台">
            <t-select v-model="draft.platform" :options="formPlatformOptions" :disabled="busy" v-field="{ label: '适用平台' }" />
          </t-form-item>
          <t-form-item label="内容类目">
            <t-select v-model="draft.category_id" :options="categoryChoices" filterable :disabled="busy" v-field="{ label: '内容类目' }" />
          </t-form-item>
          <t-form-item label="模板名称" required-mark>
            <t-input v-model="draft.title" :maxlength="128" placeholder="请输入模板名称" :disabled="busy"
              v-field="{ label: '模板名称', errorId: fields.title ? 'tpl-title-err' : '' }" />
            <FormError id="tpl-title-err" :message="fields.title" />
          </t-form-item>
          <t-form-item label="模板用途" required-mark>
            <t-radio-group v-model="draft.template_type" :options="typeOptions" :disabled="busy" />
          </t-form-item>
          <t-form-item label="模板正文" required-mark class="template-form-full">
            <div class="template-content-editor">
              <t-textarea v-model="draft.content" :maxlength="4096" :autosize="{ minRows: 6, maxRows: 12 }" placeholder="输入可复用的首评或回复正文" :disabled="busy"
                v-field="{ label: '模板正文', errorId: fields.content ? 'tpl-content-err' : '' }" />
            </div>
            <FormError id="tpl-content-err" :message="fields.content" />
          </t-form-item>
        </div>
      </ResourceForm>
      <template #footer>
        <t-button theme="default" variant="base" :disabled="busy" @click="closeEditor">取消</t-button>
        <t-button theme="primary" :loading="busy" @click="save">保存</t-button>
      </template>
    </ResourceOverlay>
  </ResourcePageLayout>
</template>

<style scoped>
.template-name { color: var(--wt-text-primary); }
.template-content-preview {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--wt-text-secondary);
}
.template-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 20px;
}
.template-form-full {
  grid-column: 1 / -1;
}
.template-content-editor :deep(textarea) {
  line-height: 1.7;
  padding: 10px 12px;
}
@media (max-width: 640px) {
  .template-form-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
