<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import ResourceDescriptions from '../../../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceEmptyState from '../../../../src/shared/ui/resource/ResourceEmptyState.vue'
import ResourceCard from '../../../../src/shared/ui/resource/ResourceCard.vue'
import OperationsFilters from '../works/OperationsFilters.vue'
import OperationsTable from '../works/OperationsTable.vue'
import ResourceRowActions from '../../../../src/shared/ui/resource/ResourceRowActions.vue'
import ResourceId from '../../../../src/shared/ui/resource/ResourceId.vue'
import ResourceNameLink from '../../../../src/shared/ui/resource/ResourceNameLink.vue'
import ResourceOverlay from '../../../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourcePageHeader from '../../../../src/shared/ui/resource/ResourcePageHeader.vue'
import { feedback } from '../../../../src/shared/ui/feedback/index.js'
import { operationURL } from '../routes.js'
import { accountName, commentSyncSettings, dateText, isOwnWork, matchesWorkRoute, syncCommentInbox, updateCommentSync, worksList } from '../works/operationsModel.js'
import { useOperationsList } from '../works/useOperationsList.js'

const props = defineProps({ db: Object, actor: Object, route: Object, persist: Function })
const emit = defineEmits(['navigate'])
const sending = ref(null)
const works = computed(() => worksList(props.db, props.actor).filter(isOwnWork)
  .map(work => sending.value?.workId === work.id ? { ...work, unreplied: sending.value.unreplied } : work))
const accounts = computed(() => [...new Set(works.value.map(work => work.accountId).filter(Boolean))].map(id => ({ label: accountName(props.db, id), value: id })))
const linkedWork = computed(() => works.value.find(item => matchesWorkRoute(item, props.route.workId) &&
  (!props.route.accountId || String(item.accountId) === props.route.accountId)))
const filtered = computed(() => works.value.filter(work => (!props.route.workId || work.id === linkedWork.value?.id) &&
  (!list.applied.account || work.accountId === list.applied.account) &&
  (!list.applied.search || `${work.title} ${work.platformId} ${work.recordId}`.toLowerCase().includes(list.applied.search.trim().toLowerCase())) &&
  (!list.applied.reply || (work.unreplied > 0) === (list.applied.reply === 'unreplied'))).sort((a, b) => b.recordId - a.recordId))
const list = useOperationsList('comments', { account: '', search: '', reply: '' }, () => filtered.value)
const { filters, page, pageSize, visible } = list
const columns = [
  { colKey: 'id', title: '作品 ID', width: 130 },
  { colKey: 'title', title: '作品', width: 225 },
  { colKey: 'platform', title: '平台', width: 90 },
  { colKey: 'account', title: '发布账号', width: 144 },
  { colKey: 'total', title: '评论总数', width: 105 },
  { colKey: 'unreplied', title: '未回复', width: 100 },
  { colKey: 'published', title: '实际发布时间', width: 155 },
  { colKey: 'actions', title: '操作', width: 90, fixed: 'right' },
]
const open = ref(false), workId = ref(null), onlyUnreplied = ref(false), selected = ref(null), busy = ref(false)
const schedule = computed(() => commentSyncSettings(props.db, props.actor.id))
const scheduleOpen = ref(false), scheduleError = ref('')
const scheduleDraft = reactive({ enabled: true, time: '09:00' })
const work = computed(() => works.value.find(item => item.id === workId.value))
const writing = computed(() => work.value && props.actor.role !== '管理员' && props.db.accounts.some(account => account.id === work.value.accountId && account.ownerId === props.actor.id))
const hasReply = comment => Boolean(comment.reply) && sending.value?.commentId !== comment.id
const comments = computed(() => props.db.operations.comments.filter(comment => comment.workId === workId.value && (!onlyUnreplied.value || !hasReply(comment))).sort((a, b) => b.id - a.id))
const drafts = new Map(), text = ref(''), error = ref(''), skipped = ref([]), editor = ref(null)
function show(item, unread = false) {
  workId.value = item.id
  onlyUnreplied.value = unread
  selected.value = null
  skipped.value = []
  open.value = true
  error.value = ''
}
watch([() => linkedWork.value?.id, () => props.route.replyStatus], ([target, status]) => {
  if (!target) { open.value = false; return }
  filters.account = linkedWork.value.accountId
  filters.reply = status === 'unreplied' ? status : ''
  filters.search = ''
  list.apply()
  show(linkedWork.value, status === 'unreplied')
}, { immediate: true })
watch(() => props.actor.id, () => { drafts.clear(); selected.value = null; skipped.value = []; error.value = '' })
function clearScope() {
  list.reset()
  if (props.route.workId) emit('navigate', operationURL('comments'))
}
function edit(comment) {
  selected.value = comment.id
  text.value = drafts.get(comment.id) || ''
  error.value = ''
  nextTick(() => editor.value?.querySelector('textarea')?.focus())
}
watch(text, value => { if (selected.value) drafts.set(selected.value, value) }, { flush: 'sync' })
function advance(comment, order = comments.value) {
  const index = order.findIndex(item => item.id === comment.id)
  const inOrder = [...order.slice(index + 1), ...order.slice(0, index)]
  const next = inOrder.find(item => !item.reply && !skipped.value.includes(item.id))
  selected.value = null
  error.value = ''
  if (next) edit(next)
}
function skip(comment) {
  if (!skipped.value.includes(comment.id)) skipped.value.push(comment.id)
  advance(comment)
}
async function reply(comment) {
  if (!writing.value || busy.value || comment.reply || selected.value !== comment.id) return
  const message = text.value.trim()
  if (!message) { error.value = '请输入回复内容。'; return }
  busy.value = true
  try {
    const nextOrder = comments.value
    sending.value = { commentId: comment.id, workId: work.value.id, unreplied: work.value.unreplied }
    comment.reply = message; comment.repliedAt = new Date().toISOString()
    if (!await props.persist()) { delete comment.reply; delete comment.repliedAt; error.value = '发送未保存，草稿已保留。'; return }
    drafts.delete(comment.id)
    feedback.toast.success('已回复（演示）')
    advance(comment, nextOrder)
  } finally { sending.value = null; busy.value = false }
}
async function sync() {
  if (busy.value) return
  busy.value = true
  const previous = { ...schedule.value }, count = props.db.operations.comments.length
  try {
    syncCommentInbox(props.db, props.actor, { manual: true })
    if (await props.persist()) feedback.toast.success('评论已同步（演示）')
    else {
      updateCommentSync(props.db, props.actor.id, previous)
      props.db.operations.comments.splice(count)
    }
  } finally { busy.value = false }
}
function openSchedule() {
  Object.assign(scheduleDraft, { enabled: schedule.value.enabled, time: schedule.value.time })
  scheduleError.value = ''
  scheduleOpen.value = true
}
async function saveSchedule() {
  if (busy.value) return
  scheduleError.value = ''
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(scheduleDraft.time)) { scheduleError.value = '请选择有效的同步时间。'; return }
  busy.value = true
  const previous = { ...schedule.value }
  try {
    updateCommentSync(props.db, props.actor.id, scheduleDraft)
    if (await props.persist()) { scheduleOpen.value = false; feedback.toast.success('定时同步已保存') }
    else { updateCommentSync(props.db, props.actor.id, previous); scheduleError.value = '设置未保存，请重试。' }
  } finally { busy.value = false }
}
</script>

<template>
  <div class="breadcrumbs">互动管理 / 评论管理</div>
  <ResourcePageHeader title="评论管理">
    <template v-if="actor.role !== '管理员'" #actions>
      <t-button theme="default" variant="outline" :disabled="busy" @click="openSchedule">定时同步设置</t-button>
      <t-button :loading="busy" @click="sync">立即同步</t-button>
    </template>
  </ResourcePageHeader>
  <p v-if="actor.role !== '管理员'" class="ops-comment-sync-line">
    {{ schedule.enabled ? `每日 ${schedule.time} 定时同步（北京时间）` : '定时同步已停用' }} · {{ schedule.lastAt ? `最近${schedule.lastMode}同步 ${dateText(schedule.lastAt)}` : '尚无同步记录' }} · 人工回复
  </p>
  <t-alert v-if="route.workId && !linkedWork" theme="warning" message="关联作品不存在、账号不匹配或当前身份暂无查看权限。" />
  <ResourceCard class="resource-list-panel"><OperationsFilters @apply="list.apply" @reset="clearScope">
      <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">综合搜索</span><t-input v-model="filters.search" aria-label="综合搜索" placeholder="作品标题 / 作品 ID" clearable /></label>
      <label class="wt-filter-field"><span class="wt-filter-field__label">发布账号</span><t-select v-model="filters.account" aria-label="发布账号" :options="accounts" placeholder="全部" filterable clearable /></label>
      <label class="wt-filter-field"><span class="wt-filter-field__label">回复状态</span><t-select v-model="filters.reply" aria-label="回复状态" :options="[{ label: '有未回复', value: 'unreplied' }, { label: '无未回复', value: 'none' }]" placeholder="全部" clearable /></label>
      <template v-if="linkedWork" #advanced>
        <div class="ops-actions"><span>作品范围 · {{ linkedWork.title }}</span><t-button variant="text" @click="clearScope">清除作品范围</t-button></div>
      </template>
    </OperationsFilters>
    <OperationsTable v-model:page="page" v-model:page-size="pageSize" :rows="visible" :columns="columns" :total="filtered.length" empty-title="没有符合条件的作品评论" empty-description="调整筛选条件后重新查询。">
      <template #id="{ row }"><ResourceId :value="row.recordId" label="作品 ID" /></template>
      <template #account="{ row }">{{ accountName(db, row.accountId) }}</template>
      <template #unreplied="{ row }"><ResourceNameLink v-if="row.unreplied" :aria-label="`查看 ${row.unreplied} 条未回复：${row.title}`" @click="show(row, true)">{{ row.unreplied }}</ResourceNameLink><span v-else>0</span></template>
      <template #published="{ row }">{{ dateText(row.publishedAt) }}</template>
      <template #actions="{ row }"><ResourceRowActions><t-button variant="text" @click="show(row)">详情</t-button></ResourceRowActions></template>
    </OperationsTable>
  </ResourceCard>
  <ResourceOverlay v-model:visible="open" title="作品评论" kind="drawer" :width="800" :busy="busy" :footer="false">
    <div v-if="work" class="ops-stack">
      <ResourceDescriptions><t-descriptions-item label="作品">{{ work.title }}</t-descriptions-item><t-descriptions-item label="发布账号">{{ accountName(db, work.accountId) }}</t-descriptions-item><t-descriptions-item label="评论">评论 {{ work.total }} 条 · {{ work.unreplied }} 条未回复</t-descriptions-item></ResourceDescriptions>
      <div class="ops-section-heading">
        <t-checkbox v-model="onlyUnreplied" :disabled="busy">只看未回复</t-checkbox>
        <t-button variant="text" :disabled="busy" @click="emit('navigate', operationURL('works', { workId: work.recordId }))">查看作品详情</t-button>
      </div>
      <ResourceEmptyState v-if="!comments.length" :title="onlyUnreplied ? '当前没有未回复评论' : '尚无评论记录'" />
      <article v-for="comment in comments" :key="comment.id" class="ops-comment">
        <div class="ops-section-heading"><strong>{{ comment.author }}</strong><span class="ops-row-sub"><ResourceId :value="comment.id" label="评论 ID" /> · {{ dateText(comment.receivedAt) }}</span></div>
        <p>{{ comment.text }}</p>
        <div v-if="hasReply(comment)" class="ops-comment-reply"><span class="ops-row-sub">{{ accountName(db, comment.accountId) }} 回复 · {{ dateText(comment.repliedAt) }}</span><p>{{ comment.reply }}</p></div>
        <span v-else-if="skipped.includes(comment.id)" class="ops-row-sub">本轮已跳过 · 仍待回复</span>
        <t-button v-if="writing && !hasReply(comment) && selected !== comment.id" size="small" variant="text" :disabled="busy" @click="edit(comment)">回复</t-button>
        <div v-if="writing && !hasReply(comment) && selected === comment.id" class="ops-stack">
          <label :ref="el => { if (el) editor = el }" class="ops-field">回复内容<t-textarea v-model="text" :disabled="busy" placeholder="输入评论回复" /></label>
          <t-alert v-if="error" theme="error" :message="error" />
          <div class="ops-actions"><t-button :loading="busy" @click="reply(comment)">发送回复（演示）</t-button><t-button variant="text" :disabled="busy" @click="skip(comment)">跳过此条</t-button><t-button variant="text" :disabled="busy" @click="selected = null">收起</t-button></div>
        </div>
      </article>
    </div>
  </ResourceOverlay>
  <ResourceOverlay v-model:visible="scheduleOpen" title="定时同步设置" :width="560" :busy="busy" form-actions>
    <div class="ops-stack">
      <t-checkbox v-model="scheduleDraft.enabled">开启每日定时同步</t-checkbox>
      <label v-if="scheduleDraft.enabled" class="ops-field">每日同步时间（北京时间）<t-time-picker v-model="scheduleDraft.time" format="HH:mm" :popup-props="{ attach: 'body', zIndex: 5500 }" /></label>
      <p class="ops-note">定时同步拉取评论，回复由运营确认发送。可以随时立即同步。</p>
      <t-alert v-if="scheduleError" theme="error" :message="scheduleError" />
    </div>
    <template #footer>
      <t-button theme="default" variant="outline" :disabled="busy" @click="scheduleOpen = false">取消</t-button>
      <t-button :loading="busy" @click="saveSchedule">保存设置</t-button>
    </template>
  </ResourceOverlay>
</template>
