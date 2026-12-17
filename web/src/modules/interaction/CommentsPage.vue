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
import FileThumbnail from '../../shared/ui/resource/FileThumbnail.vue'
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
const statusOptions = [
  { value: 'unreplied', label: '有未回复' },
  { value: 'replied', label: '已全部回复' },
]
const pinOptions = [{ value: true, label: '有置顶' }, { value: false, label: '无置顶' }]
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

// 主表：按作品维度聚合
const page = ref(1)
const pageSize = ref(10)
const workRows = ref([])
const total = ref(0)
const loading = ref(false)
const listError = ref(null)
const selectedWorkIds = ref([])
const syncingSelection = ref(false)

// 权限与账号
const actor = ref(null)
const accountRows = ref([])
const accessLoading = ref(false)
const accessError = ref('')

// 右侧抽屉：单作品评论处理
const drawerWork = ref(null)
const drawerComments = ref([])
const drawerLoading = ref(false)
const drawerSyncing = ref(false)
const drawerError = ref('')
const drawerStatusFilter = ref('')
const selectedCommentIds = ref([])

// 评论互动提交状态机
const operation = ref(null)
const operationUncertain = computed(() => Boolean(operation.value?.pending))
const operationTargets = computed(() => operation.value?.targets.map((target) =>
  drawerComments.value.find((row) => row.id === target.id) ?? target))
const restoreError = ref('')
const busy = ref(false)
const operationError = ref('')

let listVersion = 0
let drawerVersion = 0
let disposed = false
let commentSubmitter

const canExecute = computed(() => canRunLocalAgent(actor.value))
const ownedAccounts = computed(() => new Set(accountRows.value
  .filter((account) => String(account.user_id) === String(actor.value?.id))
  .map((account) => String(account.id))))
const accountOptions = computed(() => accountRows.value
  .filter((account) => !filters.value.platform || account.platform === filters.value.platform)
  .map((account) => ({ value: String(account.id), label: `${account.platform_name || account.platform_account_id || `账号 ${account.id}`} · ${platformLabel(account.platform)}` })))

const canActOnAccount = (mediaAccountId) => canExecute.value && ownedAccounts.value.has(String(mediaAccountId))
const canSelectWork = (row) => !loading.value && !listError.value && canActOnAccount(row.media_account_id)
const selectedWorkAccountCount = computed(() => {
  const idSet = new Set(selectedWorkIds.value.map(String))
  const accs = new Set(
    workRows.value
      .filter((row) => idSet.has(String(row.work_id)) && row.media_account_id)
      .map((row) => String(row.media_account_id)),
  )
  return accs.size || (selectedWorkIds.value.length ? 1 : 0)
})

const filteredDrawerComments = computed(() => {
  if (!drawerStatusFilter.value) return drawerComments.value
  if (drawerStatusFilter.value === 'pinned') return drawerComments.value.filter((c) => c.is_pinned)
  return drawerComments.value.filter((c) => c.reply_status === drawerStatusFilter.value)
})
const canActOnComment = (row) => !drawerLoading.value && canActOnAccount(row.media_account_id)
const selectedDrawerComments = computed(() =>
  filteredDrawerComments.value.filter((row) => selectedCommentIds.value.includes(row.id) && canActOnComment(row)),
)

const workColumns = computed(() => [
  ...(canExecute.value ? [{ colKey: 'checked', type: 'multiple', width: 48, fixed: 'left', disabled: ({ row }) => !canSelectWork(row) }] : []),
  { colKey: 'work', title: '作品', minWidth: 260 },
  { colKey: 'account', title: '账号 / 平台', width: 176, ellipsis: true },
  { colKey: 'comment_stats', title: '评论概况', width: 200 },
  { colKey: 'last_commented_at', title: '最新评论时间', width: 156 },
  { colKey: 'sync_state', title: '同步状态', width: 184 },
  { colKey: 'actions', title: '操作', fixed: 'right', width: opColumnWidth(['处理评论'], { variant: 'text', primary: true }) + 24 },
])

const refreshPaused = () => loading.value || selectedWorkIds.value.length || Boolean(drawerWork.value) || Boolean(operation.value) || syncingSelection.value

const SYNC_ERROR_LABELS = {
  profile_busy: '浏览器窗口占用中',
  profile_unavailable: '浏览器窗口暂不可用',
  page_not_ready: '平台页面未就绪',
  auth_expired: '账号登录已失效，请打开窗口重新登录',
  rate_limited: '平台请求受限，已暂停同步',
  identity_mismatch: '账号身份不匹配',
  unavailable: '平台接口暂时不可用',
}
function formatRetryHint(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime()) || d.getTime() <= Date.now()) return ''
  return `（预计 ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')} 后重试）`
}
function workSyncText(row) {
  const sync = row.sync_state
  if (!sync) return '尚未同步'
  if (sync.status === 'paused') return sync.last_error_message || '账号触发风控/登录暂停，请人工打开窗口恢复'
  if (sync.status === 'queued' || sync.status === 'running') return '同步中…'
  if (sync.last_error_code) {
    const base = sync.last_error_message || SYNC_ERROR_LABELS[sync.last_error_code] || '同步异常，请稍后重试'
    return `${base}${formatRetryHint(sync.next_due_at)}`
  }
  return sync.last_synced_at ? `更新于 ${formatDateTime(sync.last_synced_at, { timeZone: 'Asia/Shanghai' })}` : '尚未同步'
}

function workSyncIsError(row) {
  const sync = row.sync_state
  return sync?.status === 'paused' || (sync?.status === 'idle' && Boolean(sync?.last_error_code))
}

async function load({ quiet = false } = {}) {
  const version = ++listVersion
  if (!quiet) {
    loading.value = true
    listError.value = null
  }
  try {
    const data = await client.listWorks({ ...applied.value, page: page.value, page_size: pageSize.value })
    if (disposed || version !== listVersion || (quiet && refreshPaused())) return
    const lastPage = Math.max(1, Math.ceil((data.total || 0) / pageSize.value))
    if (page.value > lastPage) {
      page.value = lastPage
      return load()
    }
    workRows.value = data.items || []
    total.value = data.total || 0
    listError.value = null
    if (lockedWorkId.value && !drawerWork.value) {
      const target = workRows.value.find((w) => String(w.work_id) === lockedWorkId.value)
      if (target) openDrawer(target)
    }
  } catch (error) {
    if (!quiet && !disposed && version === listVersion) {
      workRows.value = []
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
    selectedWorkIds.value = []
    selectedCommentIds.value = []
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
  selectedWorkIds.value = []
  page.value = next.current
  pageSize.value = next.pageSize
  load()
}

function unlockWork() {
  const { work_id, ...rest } = route.query
  router.replace({ query: rest })
}

async function syncSelectedWorks() {
  if (!canExecute.value || syncingSelection.value || !selectedWorkIds.value.length) return
  const workIds = selectedWorkIds.value.map(String)
  syncingSelection.value = true
  try {
    const res = await client.sync({ work_ids: workIds })
    if (disposed) return
    selectedWorkIds.value = []
    const qAccs = res.queued_account_ids || []
    const cdAccs = res.cooldown_account_ids || []
    const pAccs = res.paused_account_ids || []
    let msg
    if (qAccs.length > 0) {
      const parts = [`已触发 ${qAccs.length} 个账号评论同步`]
      if (cdAccs.length) parts.push(`${cdAccs.length} 个账号冷却中`)
      if (pAccs.length) parts.push(`${pAccs.length} 个账号风控暂停`)
      msg = parts.join('，')
    } else if (pAccs.length > 0 && cdAccs.length === 0) {
      msg = '所选账号处于风控/登录暂停状态，请先打开窗口恢复'
    } else if (cdAccs.length > 0) {
      msg = '所选账号刚刚同步过评论，请 3 分钟后再试'
    } else {
      msg = '当前所选范围暂无可同步作品'
    }
    feedback.toast.info(msg)
    await load()
  } catch (error) {
    if (!disposed) feedback.toast.error(error.message)
  } finally {
    syncingSelection.value = false
  }
}

async function openDrawer(row) {
  drawerWork.value = row
  drawerStatusFilter.value = ''
  selectedCommentIds.value = []
  await loadDrawerComments(row.work_id)
}

function closeDrawer() {
  if (operation.value) return
  drawerWork.value = null
  drawerComments.value = []
  selectedCommentIds.value = []
  drawerError.value = ''
}

async function loadDrawerComments(workId) {
  const version = ++drawerVersion
  drawerLoading.value = true
  drawerError.value = ''
  try {
    const data = await client.list({ work_id: String(workId), page: 1, page_size: 100 })
    if (disposed || version !== drawerVersion) return
    drawerComments.value = data.items || []
  } catch (error) {
    if (!disposed && version === drawerVersion) {
      drawerError.value = error.message || '加载评论失败'
      drawerComments.value = []
    }
  } finally {
    if (!disposed && version === drawerVersion) drawerLoading.value = false
  }
}

async function syncDrawerWorkDirect() {
  if (!drawerWork.value || drawerSyncing.value || !canActOnAccount(drawerWork.value.media_account_id)) return
  const workId = String(drawerWork.value.work_id)
  drawerSyncing.value = true
  drawerError.value = ''
  try {
    const data = await client.syncWorkDirect(workId)
    if (disposed || String(drawerWork.value?.work_id) !== workId) return
    drawerComments.value = data.items || []
    feedback.toast.info('该作品评论已即时同步')
    await load({ quiet: true })
  } catch (error) {
    if (!disposed) drawerError.value = error.message || '即时同步评论失败'
  } finally {
    drawerSyncing.value = false
  }
}

function toggleCommentSelect(id, checked) {
  if (checked) {
    if (!selectedCommentIds.value.includes(id)) selectedCommentIds.value = [...selectedCommentIds.value, id]
  } else {
    selectedCommentIds.value = selectedCommentIds.value.filter((x) => x !== id)
  }
}

function openAction(action, targets) {
  if (!targets.length || !targets.every(canActOnComment) || operation.value) return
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
    selectedCommentIds.value = selectedCommentIds.value.filter((id) => !commentIds.includes(id))
    operation.value = null
    restoreError.value = ''
    feedback.toast.info('互动任务已提交')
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
    <ResourcePageHeader title="评论管理" />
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
          <t-input v-model="filters.keyword" :maxlength="100" placeholder="作品标题、评论内容或评论人" clearable @enter="query" />
        </label>
        <div class="wt-filter-actions">
          <t-button theme="primary" @click="query">查询</t-button>
          <t-button theme="default" variant="base" @click="reset">重置</t-button>
        </div>
        <div v-if="lockedWorkId" class="comment-work-lock">
          <t-tag theme="primary" variant="light" closable @close="unlockWork">已锁定作品 {{ lockedWorkId }}</t-tag>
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
            <span class="wt-filter-field__label">最新评论时间（北京时间）</span>
            <ResourceDateRange v-model:value="filters.dates" />
          </label>
        </div>
      </ResourceFilterBar>

      <ResourceSelectionToolbar :count="selectedWorkIds.length" unit="个作品" @clear="selectedWorkIds = []">
        <t-popconfirm
          :content="`所选 ${selectedWorkIds.length} 个作品归属 ${selectedWorkAccountCount} 个账号，确认后同账号下近期评论将一并同步。`"
          confirm-btn="确认同步"
          cancel-btn="取消"
          @confirm="syncSelectedWorks"
        >
          <t-button theme="primary" size="small" :disabled="syncingSelection">批量同步评论</t-button>
        </t-popconfirm>
      </ResourceSelectionToolbar>

      <t-table
        v-model:selected-row-keys="selectedWorkIds"
        class="resource-data-table"
        row-key="work_id"
        table-layout="fixed"
        :columns="workColumns"
        :data="workRows"
        :loading="loading"
        :pagination="{ current: page, pageSize, total, pageSizeOptions: [10, 20, 50], showJumper: false }"
        :disable-data-page="true"
        @page-change="changePage"
      >
        <template #work="{ row }">
          <div class="comment-work-cell">
            <div v-if="row.cover_thumbnail_url || row.cover_resource_path || row.platform_cover_url" class="comment-work-thumb">
              <FileThumbnail :preferred-src="row.platform_cover_url" :thumbnail-url="row.cover_thumbnail_url" :src="row.cover_resource_path" />
            </div>
            <div class="comment-work-meta">
              <ResourceNameLink class="comment-work-link" :title="row.title || `作品 ${row.work_id}`" @click="openDrawer(row)">
                {{ row.title || `作品 ${row.work_id}` }}
              </ResourceNameLink>
              <div v-if="row.pinned_comment_summary" class="comment-pinned-summary">
                置顶：{{ row.pinned_comment_summary }}
              </div>
            </div>
          </div>
        </template>
        <template #account="{ row }">{{ row.account_name || `账号 ${row.media_account_id}` }} · {{ platformLabel(row.platform) }}</template>
        <template #comment_stats="{ row }">
          <div class="comment-stats-cell">
            <span>{{ row.comment_count ?? 0 }} 条评论</span>
            <t-tag v-if="row.unread_comment_count > 0" theme="warning" variant="light" size="small">
              {{ row.unread_comment_count }} 未回复
            </t-tag>
            <ResourceStatusBadge v-if="row.has_pinned_comment" tone="info" label="已置顶" />
          </div>
        </template>
        <template #last_commented_at="{ row }">
          {{ row.last_commented_at ? formatDateTime(row.last_commented_at, { timeZone: 'Asia/Shanghai' }) : '—' }}
        </template>
        <template #sync_state="{ row }">
          <span :class="{ 'comment-sync-error': workSyncIsError(row), 'comment-sync-muted': !workSyncIsError(row) }">
            {{ workSyncText(row) }}
          </span>
        </template>
        <template #actions="{ row }">
          <ResourceRowActions>
            <t-button class="is-primary" variant="text" size="small" @click="openDrawer(row)">处理评论</t-button>
          </ResourceRowActions>
        </template>
        <template #empty>
          <ResourceEmptyState v-if="listError?.status === 403" variant="forbidden" title="暂无评论查看权限" :description="listError.message" />
          <ResourceEmptyState v-else-if="listError" variant="error" title="作品评论列表加载失败" :description="listError.message" @action="load" />
          <ResourceEmptyState v-else-if="!loading && activeFilters.length" variant="filtered-empty" title="当前条件下没有作品" @action="workLockOnly ? unlockWork() : reset()" />
          <ResourceEmptyState v-else-if="!loading" variant="empty" title="暂无已发布作品" />
        </template>
      </t-table>
    </ResourceCard>

    <t-drawer
      :visible="Boolean(drawerWork)"
      :close-btn="true"
      size="680px"
      :header="drawerWork ? `${drawerWork.title || `作品 ${drawerWork.work_id}`}` : '处理评论'"
      :footer="false"
      @close="closeDrawer"
    >
      <div v-if="drawerWork" class="comment-drawer">
        <div class="comment-drawer__bar">
          <div class="comment-drawer__meta">
            <span>{{ drawerWork.account_name || `账号 ${drawerWork.media_account_id}` }} · {{ platformLabel(drawerWork.platform) }}</span>
            <RouterLink :to="{ name: 'Work', query: { work_id: drawerWork.work_id } }" custom v-slot="{ href, navigate }">
              <ResourceNameLink as="a" :href="href" @click="navigate">查看作品</ResourceNameLink>
            </RouterLink>
          </div>
          <div class="comment-drawer__controls">
            <t-radio-group v-model="drawerStatusFilter" variant="default-filled" size="small">
              <t-radio-button value="">全部 ({{ drawerComments.length }})</t-radio-button>
              <t-radio-button value="unreplied">未回复</t-radio-button>
              <t-radio-button value="replied">已回复</t-radio-button>
              <t-radio-button value="pinned">已置顶</t-radio-button>
            </t-radio-group>
            <t-button
              v-if="canActOnAccount(drawerWork.media_account_id)"
              size="small"
              variant="outline"
              :loading="drawerSyncing"
              @click="syncDrawerWorkDirect"
            >
              立即抓取评论
            </t-button>
          </div>
        </div>

        <FeedbackAlert v-if="drawerError" theme="error" :message="drawerError" />

        <ResourceSelectionToolbar v-if="selectedDrawerComments.length" :count="selectedDrawerComments.length" unit="条评论" @clear="selectedCommentIds = []">
          <t-button theme="primary" size="small" @click="openAction('reply', selectedDrawerComments)">批量回复</t-button>
          <t-button size="small" :disabled="selectedDrawerComments.some((r) => r.is_pinned)" @click="openAction('pin', selectedDrawerComments)">批量置顶</t-button>
          <t-button size="small" :disabled="selectedDrawerComments.some((r) => !r.is_pinned)" @click="openAction('unpin', selectedDrawerComments)">批量取消置顶</t-button>
          <t-button theme="danger" size="small" @click="openAction('delete', selectedDrawerComments)">批量删除</t-button>
        </ResourceSelectionToolbar>

        <div v-if="drawerLoading" class="comment-drawer__empty">正在加载评论…</div>
        <div v-else-if="!filteredDrawerComments.length" class="comment-drawer__empty">当前条件下暂无评论，可点击右上角「立即抓取评论」</div>
        <div v-else class="comment-drawer__list">
          <div
            v-for="item in filteredDrawerComments"
            :key="item.id"
            class="comment-item"
            :class="{ 'comment-item--sub': Boolean(item.parent_comment_id) }"
          >
            <div class="comment-item__head">
              <div class="comment-item__left">
                <t-checkbox
                  v-if="canActOnComment(item)"
                  :checked="selectedCommentIds.includes(item.id)"
                  @change="(val) => toggleCommentSelect(item.id, val)"
                />
                <span class="comment-item__author">{{ item.author_name || '未知用户' }}</span>
                <ResourceStatusBadge v-if="item.is_pinned" tone="info" label="已置顶" />
                <ResourceStatusBadge v-bind="statuses[item.reply_status] || { label: '—' }" />
                <span v-if="item.parent_comment_id" class="comment-item__parent">楼中楼</span>
              </div>
              <span class="comment-item__time">{{ formatDateTime(item.commented_at, { timeZone: 'Asia/Shanghai' }) }}</span>
            </div>
            <div class="comment-item__body">{{ item.content || '—' }}</div>
            <div v-if="canActOnComment(item)" class="comment-item__actions">
              <t-button class="is-primary" variant="text" size="small" @click="openAction('reply', [item])">回复</t-button>
              <t-button variant="text" size="small" @click="openAction(item.is_pinned ? 'unpin' : 'pin', [item])">{{ item.is_pinned ? '取消置顶' : '置顶' }}</t-button>
              <t-button theme="danger" variant="text" size="small" @click="openAction('delete', [item])">删除</t-button>
            </div>
          </div>
        </div>
      </div>
    </t-drawer>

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
.comment-work-lock { display: inline-flex; align-items: center; flex-basis: 100%; }
.comment-work-cell { display: flex; align-items: center; gap: 10px; min-width: 0; }
.comment-work-thumb { width: 56px; height: 36px; flex: 0 0 56px; border-radius: 4px; overflow: hidden; }
.comment-work-meta { min-width: 0; flex: 1; }
.comment-work-link { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.comment-pinned-summary { font-size: 12px; color: var(--td-text-color-secondary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin-top: 2px; }
.comment-stats-cell { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.comment-sync-muted { font-size: 12px; color: var(--td-text-color-secondary); }
.comment-sync-error { font-size: 12px; color: var(--td-error-color); }
.comment-drawer { display: flex; flex-direction: column; gap: 12px; }
.comment-drawer__bar { display: flex; flex-direction: column; gap: 10px; padding-bottom: 10px; border-bottom: 1px solid var(--td-component-stroke); }
.comment-drawer__meta { display: flex; align-items: center; justify-content: space-between; font-size: 13px; color: var(--td-text-color-secondary); }
.comment-drawer__controls { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.comment-drawer__empty { padding: 36px 0; text-align: center; color: var(--td-text-color-secondary); font-size: 13px; }
.comment-drawer__list { display: flex; flex-direction: column; gap: 10px; }
.comment-item { padding: 12px; border: 1px solid var(--td-component-stroke); border-radius: 6px; background: var(--td-bg-color-container); }
.comment-item--sub { margin-left: 20px; background: var(--td-bg-color-secondarycontainer); }
.comment-item__head { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 6px; }
.comment-item__left { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.comment-item__author { font-weight: 500; font-size: 13px; }
.comment-item__parent { font-size: 11px; color: var(--td-text-color-placeholder); }
.comment-item__time { font-size: 12px; color: var(--td-text-color-placeholder); }
.comment-item__body { font-size: 13px; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; }
.comment-item__actions { display: flex; gap: 4px; margin-top: 6px; }
</style>
