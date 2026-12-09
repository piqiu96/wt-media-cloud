<script setup>
import { computed, onDeactivated, ref, watch } from 'vue'
import ResourceCard from '../../src/shared/ui/resource/ResourceCard.vue'
import ResourceDescriptions from '../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceDetailHeader from '../../src/shared/ui/resource/ResourceDetailHeader.vue'
import ResourceDetailPage from '../../src/shared/ui/resource/ResourceDetailPage.vue'
import ResourceEmptyState from '../../src/shared/ui/resource/ResourceEmptyState.vue'
import ResourceForm from '../../src/shared/ui/resource/ResourceForm.vue'
import ResourceOverlay from '../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourceRecordInfo from '../../src/shared/ui/resource/ResourceRecordInfo.vue'
import ResourceSection from '../../src/shared/ui/resource/ResourceSection.vue'
import ResourceStatGrid from '../../src/shared/ui/resource/ResourceStatGrid.vue'
import ResourceStatusBadge from '../../src/shared/ui/resource/ResourceStatusBadge.vue'
import FormError from '../../src/shared/ui/feedback/FormError.vue'
import { feedback } from '../../src/shared/ui/feedback/index.js'
import { batchMetrics, batchStatuses, managementRows, platforms, updateBatch } from './managementData.js'

const props = defineProps({ id: { type: [String, Number], default: '' } })
const emit = defineEmits(['navigate'])
const batch = computed(() => props.id === '' ? managementRows.value[0] : managementRows.value.find(row => row.id === String(props.id)))
const metadata = computed(() => [
  { label: '批次 ID', value: batch.value.id, copyable: true },
  { label: '平台', value: platforms.find(item => item.value === batch.value.platform)?.label },
  { label: '发布账号', value: batch.value.account },
])
const recordInfo = computed(() => [
  { label: '创建人', value: batch.value.createdBy },
  { label: '创建时间', value: batch.value.createdAt },
  { label: '最近更新', value: batch.value.updatedAt },
])
const columns = [
  { colKey: 'id', title: '任务 ID', width: 104 },
  { colKey: 'title', title: '稿件名称', minWidth: 200 },
  { colKey: 'state', title: '发布状态', width: 176 },
]
const titles = ['精选片段', '实机演示', '玩法介绍', '赛事回顾', '精彩镜头', '专题解读', '赛季速览', '幕后花絮']
const tasks = computed(() => {
  const { id, target, published, scheduled, status } = batch.value
  return Array.from({ length: target }, (_, index) => {
    let state = { label: '待发布', tone: 'neutral' }
    const failed = status === 'failed' && index === 0
    if (index < published) state = { label: '已公开', tone: 'success' }
    else if (index < published + scheduled) state = { label: '已预约', tone: 'info' }
    else if (failed) state = batchStatuses.failed
    return { id: `${id}${index + 1}`, title: titles[index], state, failureReason: failed ? '发布账号授权已过期' : '' }
  })
})
const editing = ref(false), draftName = ref(''), nameError = ref('')
watch(() => props.id, () => { editing.value = false })
onDeactivated(() => { editing.value = false })

function openEditor() {
  draftName.value = batch.value.name
  nameError.value = ''
  editing.value = true
}
function save() {
  const name = draftName.value.trim()
  if (!name) {
    nameError.value = '请输入批次名称'
    return
  }
  updateBatch(batch.value, { name })
  editing.value = false
  feedback.toast.success('已保存')
}
</script>

<template>
  <ResourceDetailPage :title="batch?.name || '发布批次详情'" :hide-title="Boolean(batch)" back-label="返回发布批次"
    data-testid="detail-scene" @back="emit('navigate', 'management')">
    <template v-if="batch" #heading>
      <ResourceDetailHeader :title="batch.name" :metadata="metadata" data-testid="detail-header">
        <template #status><ResourceStatusBadge v-bind="batchStatuses[batch.status]" /></template>
      </ResourceDetailHeader>
    </template>
    <template v-if="batch">
      <ResourceCard>
        <ResourceSection title="发布进度">
          <ResourceStatGrid :items="batchMetrics(batch)" />
        </ResourceSection>
        <ResourceSection title="发布任务">
          <t-table class="resource-data-table" data-testid="detail-task-table" row-key="id" :data="tasks" :columns="columns">
            <template #state="{ row }">
              <ResourceStatusBadge v-bind="row.state" />
              <small v-if="row.failureReason" data-testid="detail-task-failure">{{ row.failureReason }}</small>
            </template>
          </t-table>
        </ResourceSection>
      </ResourceCard>
      <ResourceCard>
        <ResourceSection title="发布配置">
          <ResourceDescriptions>
            <t-descriptions-item label="内容类目">{{ batch.category }}</t-descriptions-item>
            <t-descriptions-item label="自动发布设置">{{ batch.autoPublish === null ? '尚未配置' : batch.autoPublish ? '已启用' : '已暂停' }}</t-descriptions-item>
            <t-descriptions-item label="本批次负责运营">{{ batch.owner }}</t-descriptions-item>
          </ResourceDescriptions>
        </ResourceSection>
      </ResourceCard>
      <ResourceRecordInfo :items="recordInfo" data-testid="detail-record-info" />
    </template>
    <ResourceEmptyState v-else variant="empty" title="发布批次不存在" />
    <template v-if="batch" #footer>
      <t-button theme="primary" variant="base" data-testid="detail-edit" @click="openEditor">编辑</t-button>
    </template>
  </ResourceDetailPage>

  <ResourceOverlay v-if="editing && batch" visible title="编辑批次" @close="editing = false">
    <ResourceForm @submit="save">
      <t-form-item label="批次名称" required-mark>
        <t-input v-model="draftName" aria-label="批次名称" data-testid="detail-name" :maxlength="60"
          :aria-describedby="nameError ? 'detail-name-error' : undefined" @change="nameError = ''" />
        <FormError id="detail-name-error" :message="nameError" />
      </t-form-item>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" variant="base" @click="editing = false">取消</t-button>
      <t-button theme="primary" variant="base" @click="save">保存</t-button>
    </template>
  </ResourceOverlay>
</template>
