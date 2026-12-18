<script setup>
import { assetText, platformText } from '../strategySettings.js'
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue'
import ResourceStatusBadge from '../../../shared/ui/resource/ResourceStatusBadge.vue'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { formatDurationMs } from '../../../shared/utils/units.js'
import { attemptSteps, stepMetricsText } from '../attemptSteps.js'
import { schemaFields } from '../schemaFields.js'
import { triggerLabel } from '../labels.js'
import {computed,ref,watch} from 'vue'
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue'
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue'
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue'
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue'
import ResourceId from '../../../shared/ui/resource/ResourceId.vue'
import {feedback} from '../../../shared/ui/feedback/index.js'
import {taskStatus} from '../batchActions.js'
const props=defineProps({summary: Boolean, detail:Object,templates:{type:Array,default:()=>[]},attempts:{type:Array,default:()=>[]},attemptsError:String})
const emit=defineEmits(['material','strategy','output','batch'])
const logsVisible=ref(false), selectedAttempt=ref(null)
watch(() => props.detail?.id, () => {
  selectedAttempt.value = null
  logsVisible.value = false
})
function logLine(entry) {
  const fields = Object.entries(entry.detail || {}).map(([key,value]) => `${key}=${Array.isArray(value) ? value.join('，') : value}`)
  return [formatDateTime(entry.ts), `[${entry.level || 'info'}]`, entry.stage, entry.event, ...fields].filter(Boolean).join(' ')
}
const current=computed(()=>props.attempts.find(item=>item.attempt===selectedAttempt.value)||props.attempts[0])
async function copyLogs(){
  try {
    await navigator.clipboard.writeText(JSON.stringify({task_id:props.detail.id,attempt:current.value.attempt,logs:current.value.logs_json,steps:current.value.steps},null,2))
    feedback.toast.success('诊断信息已复制')
  } catch { feedback.toast.error('复制失败，请手动复制') }
}
const segmentLabels = {source_before_ad:'正片前段',ad_pip:'广告引导',source_after_ad:'正片后段',ending:'配乐片尾'}
const seconds = value => `${Number(value).toFixed(2)} 秒`
const taskName = row => row.display_name?.trim() || `合成任务 ${row.id}`
const outputID = row => row.status === 'success' ? row.composite_output_id : null
const strategyName = row => row.strategy_name || `策略 ${row.compose_strategy_id}`
const statusTones = { pending: 'warning', running: 'info', success: 'success', failed: 'danger', cancelled: 'neutral' }
function snapshotFields(row) {
  const template = props.templates.find((item) => item.code === row.template_code && item.version === row.template_version)
  return schemaFields(template?.schema).filter((field) => Object.hasOwn(row.config_snapshot || {}, field.key))
}
function snapshotValue(row, field) {
  const value = row.config_snapshot?.[field.key]
  if (field.resource_type) return assetText(field, value, row)
  if (typeof value === 'boolean') return value ? '开启' : '关闭'
  if (typeof value === 'number' && field.key.endsWith('_seconds')) return `${value} 秒`
  return typeof value === 'number' ? String(value) : typeof value === 'string' && !value.includes('://') ? value : '—'
}

</script>
<template>
  <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="基本信息">
    <template #actions><t-button variant="outline" @click="logsVisible=true">查看合成日志</t-button></template>
    <ResourceDescriptions class="compose-detail__fields">
      <t-descriptions-item label="任务名称" full><span>{{ taskName(detail) }}</span></t-descriptions-item>
      <t-descriptions-item label="任务 ID"><ResourceId :value="detail.id" /></t-descriptions-item>
      <t-descriptions-item label="触发方式"><span>{{ triggerLabel(detail.trigger_type) }}</span></t-descriptions-item>
      <t-descriptions-item label="任务批次"><ResourceNameLink behavior="preview" v-if="detail.batch_id" @click="emit('batch', detail.batch_id)">{{ detail.batch_name }}</ResourceNameLink><span v-else>未记录</span></t-descriptions-item>
      <t-descriptions-item label="负责人"><span>{{ detail.operator_name || '未记录' }}</span></t-descriptions-item>
      <t-descriptions-item label="创建时间"><span>{{ formatDateTime(detail.created_at) }}</span></t-descriptions-item>
      <t-descriptions-item label="完成时间"><span>{{ formatDateTime(detail.finished_at) }}</span></t-descriptions-item>
      <t-descriptions-item label="状态"><ResourceStatusBadge :tone="statusTones[detail.status] || 'neutral'" :label="taskStatus(detail)" /></t-descriptions-item>
      <t-descriptions-item v-if="detail.status === 'failed'" label="失败原因" full><span class="compose-detail__failure-reason">{{ detail.error_message }}</span></t-descriptions-item>
    </ResourceDescriptions>
    <t-progress v-if="detail.status==='running'" :percentage="detail.progress" />
  </ResourceSection></component>
  <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="制作来源">
    <ResourceDescriptions class="compose-detail__fields">
      <t-descriptions-item label="关联素材"><ResourceNameLink behavior="preview" @click="emit('material', detail.material_id)">{{ detail.material_title }}</ResourceNameLink></t-descriptions-item>
      <t-descriptions-item label="合成策略"><ResourceNameLink behavior="preview" @click="emit('strategy', detail.compose_strategy_id)">{{ strategyName(detail) }}</ResourceNameLink></t-descriptions-item>
      <t-descriptions-item v-if="outputID(detail)" label="生成成片"><ResourceNameLink behavior="preview" @click="emit('output',outputID(detail))">{{detail.output_name}}</ResourceNameLink></t-descriptions-item>
    </ResourceDescriptions>
  </ResourceSection></component>
  <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="创建时配置">
    <ResourceDescriptions class="compose-detail__fields">
      <t-descriptions-item label="模板"><span>{{ templates.find(row => row.code === detail.template_code && row.version === detail.template_version)?.name || detail.template_code }}</span></t-descriptions-item>
      <t-descriptions-item label="成片设置"><span>{{ detail.setting_name || '未记录' }}，第 {{ detail.copy_index || 1 }} 份</span></t-descriptions-item>
      <t-descriptions-item label="适用平台"><span>{{ platformText(detail.platforms) }}</span></t-descriptions-item>
      <t-descriptions-item label="模板版本"><span>v{{ detail.template_version }}</span></t-descriptions-item>
      <t-descriptions-item v-for="field in snapshotFields(detail)" :key="field.key" :label="field.label"><span>{{ snapshotValue(detail, field) }}</span></t-descriptions-item>
    </ResourceDescriptions>
    <template v-if="detail.execution_timeline?.segments?.length">
    <ResourceDescriptions class="compose-detail__fields">
      <t-descriptions-item v-for="segment in detail.execution_timeline.segments" :key="segment.name" :label="segmentLabels[segment.name] || segment.name"><span>{{ seconds(segment.start) }} ～ {{ seconds(segment.end) }}</span></t-descriptions-item>
    </ResourceDescriptions>
    </template>
  </ResourceSection></component>
  <ResourceOverlay kind="dialog" v-model:visible="logsVisible" title="合成日志" :width="800" :footer="false">
    <FeedbackAlert v-if="attemptsError" theme="error" :message="attemptsError" />
    <template v-else-if="current">
      <t-space><t-select :value="current.attempt" @change="selectedAttempt=$event" :options="attempts.map(item=>({value:item.attempt,label:`第 ${item.attempt} 次执行`}))" />
      <t-button variant="outline" @click="copyLogs">复制诊断信息</t-button></t-space>
      <p v-for="step in attemptSteps(current)" :key="step.step">{{step.label}} {{formatDurationMs(step.duration_ms)}} {{stepMetricsText(step)}} {{step.error_label}}</p>
      <div class="log-lines"><p v-for="(entry,index) in current.logs_json" :key="index">{{ logLine(entry) }}</p></div>
    </template>
    <p v-else>暂无执行记录</p>
  </ResourceOverlay>
</template>
<style scoped>
.log-lines { max-height: 36vh; overflow: auto; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
</style>
