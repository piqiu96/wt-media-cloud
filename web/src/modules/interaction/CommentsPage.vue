<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { canRunLocalAgent } from '../../utils.js'
import { createMediaAccountClient } from '../../shared/api/mediaAccounts.js'
import { createSessionClient } from '../../shared/api/session.js'
import { cloudResourceURL } from '../../shared/api/http.js'
import { formatDateTime } from '../../shared/utils/datetime.js'
import { ACCOUNT_PLATFORM_OPTIONS, platformLabel } from '../../shared/utils/platforms.js'
import { useAutoRefresh } from '../../shared/utils/useAutoRefresh.js'
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue'
import FormError from '../../shared/ui/feedback/FormError.vue'
import { feedback } from '../../shared/ui/feedback/index.js'
import ResourceAdvancedToggle from '../../shared/ui/resource/ResourceAdvancedToggle.vue'
import ResourceCard from '../../shared/ui/resource/ResourceCard.vue'
import ResourceDateRange from '../../shared/ui/resource/ResourceDateRange.vue'
import ResourceEmptyState from '../../shared/ui/resource/ResourceEmptyState.vue'
import ResourceFilterBar from '../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceNameLink from '../../shared/ui/resource/ResourceNameLink.vue'
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue'
import ResourcePageHeader from '../../shared/ui/resource/ResourcePageHeader.vue'
import ResourceRowActions from '../../shared/ui/resource/ResourceRowActions.vue'
import ResourceSelectionToolbar from '../../shared/ui/resource/ResourceSelectionToolbar.vue'
import ResourceStatusBadge from '../../shared/ui/resource/ResourceStatusBadge.vue'
import { opColumnWidth } from '../../shared/ui/resource/opColumnWidth.js'
import { vField } from './CommentsField.js'
import { CommentSubmissionStale, CommentSubmissionUncertain, createCommentsClient, createCommentSubmitter } from './CommentsApi.js'
import CommentsReplyDialog from './CommentsReplyDialog.vue'
import TemplateDrawer from './TemplateDrawer.vue'

const route = useRoute()
const router = useRouter()
const client = createCommentsClient()
const session = createSessionClient()
const accounts = createMediaAccountClient()
const statuses = {
  unreplied: { label: '未回复', tone: 'warning' },
  replied: { label: '已回复', tone: 'success' },
  ignored: { label: '已忽略', tone: 'neutral' },
}
const statusOptions = Object.entries(statuses).map(([value, { label }]) => ({ value, label }))
const pinOptions = [{ value: true, label: '已置顶' }, { value: false, label: '未置顶' }]
const actionLabels = { reply: '回复', pin: '置顶', unpin: '取消置顶', delete: '删除' }
const isId = (value) => /^[1-9]\d*$/.test(value)
const lockedWorkId = computed(() => {
  const id = route.query.work_id
  return typeof id === 'string' && isId(id) ? id : ''
})
const blank = () => ({ work_id: lockedWorkId.value, platform: '', media_account_id: '', reply_status: '', is_pinned: '', keyword: '', dates: [] })
const filters = ref(blank())
const applied = ref({})
const advanced = ref(false)
const advancedCount = computed(() => Number(typeof applied.value.is_pinned === 'boolean') + Number(Boolean(applied.value.commented_from)))
const activeFilters = computed(() => Object.keys(applied.value).filter((key) => {
  const value = applied.value[key]
  return value !== undefined && value !== null && value !== ''
}))
const workLockOnly = computed(() => lockedWorkId.value && activeFilters.value.length === 1)
const filterError = ref('')
const page = ref(1)
const pageSize = ref(10)
const rows = ref([])
const total = ref(0)
const loading = ref(false)
const listError = ref(null)
const actor = ref(null)
const accountRows = ref([])
const accessLoading = ref(false)
const accessError = ref('')
const selected = ref([])
const operation = ref(null)
const operationUncertain = computed(() => Boolean(operation.value?.pending))
const operationTargets = computed(() => operation.value?.targets.map((target) =>
  rows.value.find((row) => row.id === target.id) ?? target))
const restoreError = ref('')
const busy = ref(false)
const operationError = ref('')
const syncing = ref(false)
const templatesOpen = ref(false)
let listVersion = 0
let disposed = false
let commentSubmitter

const canExecute = computed(() => canRunLocalAgent(actor.value))
const ownedAccounts = computed(() => new Set(accountRows.value
  .filter((account) => String(account.user_id) === String(actor.value?.id))
  .map((account) => String(account.id))))
const accountOptions = computed(() => accountRows.value
  .filter((account) => !filters.value.platform || account.platform === filters.value.platform)
  .map((account) => ({ value: String(account.id), label: `${account.platform_name || account.platform_account_id || `账号 ${account.id}`} · ${platformLabel(account.platform)}` })))
const canActOn = (row) => !loading.value && !listError.value && canExecute.value && ownedAccounts.value.has(String(row.media_account_id))
const selectedRows = computed(() => rows.value.filter((row) => selected.value.includes(row.id) && canActOn(row)))
const syncRestriction = computed(() => {
  if (accessLoading.value) return '正在读取账号归属'
  if (loading.value) return '正在读取当前筛选范围'
  if (accessError.value) return '请先重试读取账号归属'
  const { media_account_id: accountId, work_id: workId, platform } = applied.value
  const workAccountId = rows.value.find((row) => String(row.work_id) === workId)?.media_account_id
  if ((accountId && !ownedAccounts.value.has(accountId)) || (workAccountId && !ownedAccounts.value.has(String(workAccountId)))) {
    return '仅可拉取本人账号的评论'
  }
  if (!accountRows.value.some((account) => ownedAccounts.value.has(String(account.id)) && (!platform || account.platform === platform))) {
    return '当前范围内没有本人账号'
  }
  return ''
})
const columns = computed(() => [
  ...(canExecute.value ? [{ colKey: 'checked', type: 'multiple', width: 48, fixed: 'left', disabled: ({ row }) => !canActOn(row) }] : []),
  { colKey: 'id', title: '评论 ID', width: 128, ellipsis: true },
  { colKey: 'content', title: '评论内容', minWidth: 212 },
  { colKey: 'author_name', title: '评论人', width: 120, ellipsis: true },
  { colKey: 'work', title: '所属作品', width: 160, ellipsis: true },
  { colKey: 'account', title: '账号 / 平台', width: 164, ellipsis: true },
  { colKey: 'reply_status', title: '回复状态', width: 112 },
  { colKey: 'commented_at', title: '评论时间', width: 148 },
  ...(canExecute.value ? [{ colKey: 'actions', title: '操作', fixed: 'right', width: opColumnWidth(['回复', '取消置顶', '删除'], { variant: 'text', primary: true }) }] : []),
])

const refreshPaused = () => loading.value || selected.value.length || operation.value || syncing.value || templatesOpen.value

async function load({ quiet = false } = {}) {
  const version = ++listVersion
  if (!quiet) {
    loading.value = true
    listError.value = null
  }
  try {
    const data = await client.list({ ...applied.value, page: page.value, page_size: pageSize.value })
    if (disposed || version !== listVersion || (quiet && refreshPaused())) return
    const lastPage = Math.max(1, Math.ceil(data.total / pageSize.value))
    if (page.value > lastPage) {
      page.value = lastPage
      return load()
    }
    rows.value = data.items
    total.value = data.total
    listError.value = null
  } catch (error) {
    if (!quiet && !disposed && version === listVersion) {
      rows.value = []
      total.value = 0
      listError.value = error
    }
  } finally {
    if (!disposed && version === listVersion) loading.value = false
  }
}

async function loadAccess() {
  accessLoading.value = true
  accessError.value = ''
  try {
    const [user, visibleAccounts] = await Promise.allSettled([session.me(), accounts.list()])
    if (disposed) return
    if (user.status === 'fulfilled') bindCommentSubmitter(user.value)
    if (visibleAccounts.status === 'fulfilled') accountRows.value = visibleAccounts.value
    const failed = [user, visibleAccounts].find((result) => result.status === 'rejected')
    if (failed) accessError.value = failed.reason.message
  } finally {
    accessLoading.value = false
  }
}

function bindCommentSubmitter(user) {
  const userId = String(user.id)
  if (String(actor.value?.id) !== userId) {
    operation.value = null
    operationError.value = ''
    selected.value = []
  }
  actor.value = user
  commentSubmitter = undefined
  restoreError.value = ''
  if (!canExecute.value) return
  try {
    const origin = new URL(cloudResourceURL('/api/v1')).origin
    commentSubmitter = createCommentSubmitter(client.batchAction, {
      origin, runtime: window.__WT_MEDIA_APP__ || 'cloud', userId,
      async checkIdentity() {
        const current = await session.me()
        if (disposed || String(actor.value?.id) !== userId || !canRunLocalAgent(current) || String(current.id) !== userId ||
            new URL(cloudResourceURL('/api/v1')).origin !== origin) {
          throw new Error('登录身份或 Cloud 地址已变化，请重新打开评论管理')
        }
      },
    })
    const pending = commentSubmitter.readPending()
    if (pending) showPending(pending, '结果待确认，请重试原操作。')
  } catch (error) {
    restoreError.value = error.message
  }
}

function showPending(pending, message) {
  const targets = pending.comment_ids.map((id) => operation.value?.targets.find((target) => target.id === id) ?? { id })
  operation.value = { action: pending.action, targets, pending }
  operationError.value = message
  restoreError.value = ''
}

function query() {
  const { dates, work_id, keyword, ...other } = filters.value
  const workId = lockedWorkId.value || work_id.trim()
  filterError.value = workId && !isId(workId) ? '请输入有效的作品 ID' : ''
  if (filterError.value) return
  const [start, end] = dates || []
  applied.value = {
    ...other, work_id: workId, keyword: keyword.trim(),
    commented_from: start && `${start}T00:00:00+08:00`,
    commented_to: end && `${end}T23:59:59.999999+08:00`,
  }
  changePage({ current: 1, pageSize: pageSize.value })
}

function reset() {
  filters.value = blank()
  advanced.value = false
  query()
}

function changePage(next) {
  selected.value = []
  page.value = next.current
  pageSize.value = next.pageSize
  load()
}

function unlockWork() {
  const { work_id, ...query } = route.query
  router.replace({ query })
}

async function syncComments() {
  if (!canExecute.value || syncing.value || syncRestriction.value) return
  const { work_id, platform, media_account_id } = applied.value
  const scope = Object.fromEntries(Object.entries({ work_id, platform, media_account_id }).filter(([, value]) => value))
  syncing.value = true
  try {
    const { queued_count } = await client.sync(scope)
    if (!disposed) feedback.toast.info(queued_count ? '任务已提交' : '当前范围没有待拉取的作品')
  } catch (error) {
    if (!disposed) feedback.toast.error(error.message)
  } finally {
    syncing.value = false
  }
}

function openAction(action, targets) {
  if (!targets.length || !targets.every(canActOn) || operation.value) return
  operationError.value = ''
  operation.value = { action, targets: [...targets] }
}

const currentAction = computed(() => actionLabels[operation.value?.action])
const confirmation = computed(() => {
  if (!operation.value) return ''
  const { action, targets } = operation.value
  if (action === 'delete') return `将在平台删除 ${targets.length} 条评论，删除后无法恢复。作品和其他评论会保留。`
  if (action === 'pin') return `将置顶 ${targets.length} 条评论，可能替换当前置顶。`
  return `将取消 ${targets.length} 条评论的置顶。`
})

function closeAction() {
  if (!busy.value && !operationUncertain.value) operation.value = null
}

async function enqueue(fields = {}) {
  if (busy.value || !operation.value) return
  const { action, targets, pending } = operation.value
  const commentIds = targets.map((row) => row.id)
  busy.value = true
  operationError.value = ''
  try {
    if (!commentSubmitter) throw new Error('无法读取评论操作的登录身份，请重新打开评论管理')
    if (pending) await commentSubmitter.retry(pending.request_key)
    else await commentSubmitter.submit({ comment_ids: commentIds, action, ...fields })
    if (disposed) return
    selected.value = selected.value.filter((id) => !commentIds.includes(id))
    operation.value = null
    restoreError.value = ''
    feedback.toast.info('任务已提交')
  } catch (error) {
    if (disposed) return
    if (error instanceof CommentSubmissionUncertain) {
      showPending(error.pending, `结果待确认，请重试原操作。${error.message}`)
    } else if (error instanceof CommentSubmissionStale) {
      operation.value = null
      feedback.toast.info(error.message)
    } else {
      operationError.value = error.message
    }
  } finally {
    busy.value = false
  }
}

watch(lockedWorkId, (id) => {
  filters.value.work_id = id
  query()
}, { immediate: true })
onMounted(loadAccess)
onBeforeUnmount(() => { disposed = true })
useAutoRefresh(() => load({ quiet: true }), {
  shouldSkip: refreshPaused,
})
</script>

<template>
  <div class="wt-resource-page resource-visual-approved resource-list-page">
    <ResourcePageHeader title="评论管理">
      <template #actions>
        <t-button theme="default" variant="outline" @click="templatesOpen = true">评论模板</t-button>
        <span v-if="canExecute" :title="syncRestriction">
          <t-button :disabled="Boolean(syncRestriction)" :loading="syncing" @click="syncComments">拉取评论</t-button>
        </span>
      </template>
    </ResourcePageHeader>
    <FeedbackAlert v-if="accessError || (restoreError && !operation)" theme="error"
      :message="[accessError && `无法读取当前用户或账号（${accessError}）`, !operation && restoreError].filter(Boolean).join('；')">
      <t-button v-if="accessError" variant="text" @click="loadAccess">重试</t-button>
    </FeedbackAlert>
    <ResourceCard class="resource-list-panel">
      <ResourceFilterBar>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">平台</span>
          <t-select v-model="filters.platform" :options="ACCOUNT_PLATFORM_OPTIONS" placeholder="全部" clearable @change="filters.media_account_id = ''" />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">账号</span>
          <t-select v-model="filters.media_account_id" :options="accountOptions" :loading="accessLoading" placeholder="全部" clearable filterable />
        </label>
        <label class="wt-filter-field">
          <span class="wt-filter-field__label">回复状态</span>
          <t-select v-model="filters.reply_status" :options="statusOptions" placeholder="全部" clearable />
        </label>
        <label class="wt-filter-field wt-filter-field--wide">
          <span class="wt-filter-field__label">关键词</span>
          <t-input v-model="filters.keyword" :maxlength="100" placeholder="评论内容或评论人" clearable @enter="query" />
        </label>
        <label v-if="lockedWorkId" class="wt-filter-field">
          <span class="wt-filter-field__label">作品 ID</span>
          <t-input :value="lockedWorkId" readonly />
        </label>
        <div class="wt-filter-actions">
          <t-button v-if="lockedWorkId" variant="text" @click="unlockWork">解除作品锁定</t-button>
          <t-button theme="primary" @click="query">查询</t-button>
          <t-button theme="default" variant="outline" @click="reset">重置</t-button>
        </div>
        <ResourceAdvancedToggle v-model="advanced" :count="advancedCount + Number(Boolean(applied.work_id && !lockedWorkId))" controls="comment-advanced-filters" />
        <div v-if="advanced" id="comment-advanced-filters" class="wt-advanced-filters">
          <label v-if="!lockedWorkId" class="wt-filter-field">
            <span class="wt-filter-field__label">作品 ID</span>
            <t-input v-model="filters.work_id" clearable v-field="{ errorId: filterError ? 'comment-work-error' : '' }" @input="filterError = ''" @enter="query" />
            <FormError id="comment-work-error" :message="filterError" />
          </label>
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">置顶状态</span>
            <t-select v-model="filters.is_pinned" :options="pinOptions" placeholder="全部" clearable />
          </label>
          <label class="wt-filter-field">
            <span class="wt-filter-field__label">评论时间（北京时间）</span>
            <ResourceDateRange v-model:value="filters.dates" />
          </label>
        </div>
      </ResourceFilterBar>
      <ResourceSelectionToolbar :count="selectedRows.length" unit="条评论" @clear="selected = []">
        <t-button size="small" @click="openAction('reply', selectedRows)">批量回复</t-button>
        <t-button size="small" variant="outline" :disabled="selectedRows.some((row) => row.is_pinned)" title="可置顶尚未置顶的评论" @click="openAction('pin', selectedRows)">批量置顶</t-button>
        <t-button size="small" variant="outline" :disabled="selectedRows.some((row) => !row.is_pinned)" title="可取消已置顶评论的置顶状态" @click="openAction('unpin', selectedRows)">批量取消置顶</t-button>
        <t-button size="small" theme="danger" variant="outline" @click="openAction('delete', selectedRows)">批量删除</t-button>
      </ResourceSelectionToolbar>
      <t-table
        v-model:selected-row-keys="selected" class="resource-data-table" row-key="id" :columns="columns" :data="rows" :loading="loading"
        :pagination="{ current: page, pageSize, total, pageSizeOptions: [10, 20, 50], showJumper: false }"
        :disable-data-page="true" @page-change="changePage"
      >
        <template #content="{ row }">
          <ResourceStatusBadge v-if="row.is_pinned" tone="info" label="已置顶" />
          <div class="comment-content">{{ row.content || '—' }}</div>
        </template>
        <template #work="{ row }">
          <RouterLink :to="{ name: 'Work', query: { work_id: row.work_id } }" custom v-slot="{ href, navigate }">
            <ResourceNameLink as="a" :href="href" @click="navigate">{{ row.work_title || `作品 ${row.work_id}` }}</ResourceNameLink>
          </RouterLink>
        </template>
        <template #account="{ row }">{{ row.account_name || `账号 ${row.media_account_id}` }} · {{ platformLabel(row.platform) }}</template>
        <template #reply_status="{ row }"><ResourceStatusBadge v-bind="statuses[row.reply_status] || { label: '—' }" /></template>
        <template #commented_at="{ row }">{{ formatDateTime(row.commented_at, { timeZone: 'Asia/Shanghai' }) }}</template>
        <template #actions="{ row }">
          <ResourceRowActions :title="canActOn(row) ? undefined : '仅评论所属账号的运营可操作'">
            <t-button class="is-primary" variant="text" size="small" :disabled="!canActOn(row)" @click="openAction('reply', [row])">回复</t-button>
            <t-button variant="text" size="small" :disabled="!canActOn(row)" @click="openAction(row.is_pinned ? 'unpin' : 'pin', [row])">{{ row.is_pinned ? '取消置顶' : '置顶' }}</t-button>
            <t-button theme="danger" variant="text" size="small" :disabled="!canActOn(row)" @click="openAction('delete', [row])">删除</t-button>
          </ResourceRowActions>
        </template>
        <template #empty>
          <ResourceEmptyState v-if="listError?.status === 403" title="暂无评论查看权限" :description="listError.message" />
          <ResourceEmptyState v-else-if="listError" title="评论加载失败" :description="listError.message"><t-button variant="outline" @click="load()">重试</t-button></ResourceEmptyState>
          <ResourceEmptyState v-else-if="!loading && activeFilters.length" title="当前条件下没有评论">
            <t-button v-if="workLockOnly" variant="outline" @click="unlockWork">解除作品锁定</t-button>
            <t-button v-else variant="outline" @click="reset">重置筛选</t-button>
          </ResourceEmptyState>
          <ResourceEmptyState v-else-if="!loading" title="暂无评论" description="作品的评论将在同步后显示。">
            <t-button v-if="canExecute" variant="outline" :disabled="Boolean(syncRestriction)" :title="syncRestriction" :loading="syncing" @click="syncComments">拉取评论</t-button>
          </ResourceEmptyState>
        </template>
      </t-table>
    </ResourceCard>
    <TemplateDrawer v-if="templatesOpen" v-model:visible="templatesOpen" :actor="actor" />
    <CommentsReplyDialog
      v-if="operation?.action === 'reply'" :targets="operationTargets" :actor="actor" :busy="busy" :pending="operation.pending" :error="operationError"
      @close="closeAction" @save="enqueue"
    />
    <ResourceOverlay
      v-if="operation && operation.action !== 'reply'" :visible="true" :title="operation.targets.length > 1 ? `批量${currentAction}` : currentAction"
      :busy="busy || operationUncertain" form-actions @close="closeAction"
    >
      <template #alert><FeedbackAlert v-if="operationError" theme="error" :message="operationError" /></template>
      <p>{{ confirmation }}</p>
      <template #footer>
        <t-button theme="default" :disabled="busy || operationUncertain" @click="closeAction">取消</t-button>
        <t-button :theme="operation.action === 'delete' ? 'danger' : 'primary'" :loading="busy" @click="enqueue()">{{ operationUncertain ? '重试' : currentAction }}</t-button>
      </template>
    </ResourceOverlay>
  </div>
</template>

<style scoped>
.comment-content { overflow-wrap: anywhere; white-space: pre-wrap; }
</style>
