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
function logDetailText(entry) {
  const fields = Object.entries(entry.detail || {}).map(([key,value]) => `${key}=${Array.isArray(value) ? value.join('，') : value}`)
  return [entry.stage, entry.event, ...fields].filter(Boolean).join(' ')
}
function logLevelClass(level) {
  const normalized = String(level || 'info').toLowerCase()
  if (normalized === 'error' || normalized === 'fatal') return 'is-error'
  if (normalized === 'warn' || normalized === 'warning') return 'is-warn'
  return 'is-info'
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
      <t-descriptions-item label="关联素材"><ResourceNameLink behavior="preview" :title="detail.material_title" @click="emit('material', detail.material_id)">{{ detail.material_title }}</ResourceNameLink></t-descriptions-item>
      <t-descriptions-item label="合成策略"><ResourceNameLink behavior="preview" @click="emit('strategy', detail.compose_strategy_id)">{{ strategyName(detail) }}</ResourceNameLink></t-descriptions-item>
      <t-descriptions-item v-if="outputID(detail)" label="生成成片"><ResourceNameLink behavior="preview" @click="emit('output',outputID(detail))">{{detail.output_name}}</ResourceNameLink></t-descriptions-item>
    </ResourceDescriptions>
  </ResourceSection></component>
  <component :is="summary ? 'div' : ResourceCard"><ResourceSection class="compose-detail__config" title="创建时配置">
    <ResourceDescriptions class="compose-detail__fields">
      <t-descriptions-item label="模板"><span>{{ templates.find(row => row.code === detail.template_code && row.version === detail.template_version)?.name || detail.template_code }}</span></t-descriptions-item>
      <t-descriptions-item label="成片设置"><span>{{ detail.setting_name || '未记录' }}，第 {{ detail.copy_index || 1 }} 份</span></t-descriptions-item>
      <t-descriptions-item label="适用平台"><span>{{ platformText(detail.platforms) }}</span></t-descriptions-item>
      <t-descriptions-item label="模板版本"><span>v{{ detail.template_version }}</span></t-descriptions-item>
      <t-descriptions-item v-for="field in snapshotFields(detail)" :key="field.key" :label="field.label"><span>{{ snapshotValue(detail, field) }}</span></t-descriptions-item>
    </ResourceDescriptions>
    <template v-if="detail.execution_timeline?.segments?.length">
    <div class="compose-detail__timeline">
      <div class="compose-detail__subhead">执行时间线</div>
      <ResourceDescriptions class="compose-detail__fields">
        <t-descriptions-item v-for="segment in detail.execution_timeline.segments" :key="segment.name" :label="segmentLabels[segment.name] || segment.name"><span>{{ seconds(segment.start) }} ～ {{ seconds(segment.end) }}</span></t-descriptions-item>
      </ResourceDescriptions>
    </div>
    </template>
  </ResourceSection></component>
  <ResourceOverlay kind="dialog" v-model:visible="logsVisible" title="合成日志" :width="800" :footer="false">
    <FeedbackAlert v-if="attemptsError" theme="error" :message="attemptsError" />
    <div v-else-if="current" class="compose-log-dialog">
      <div class="compose-log-toolbar">
        <t-select class="compose-log-select" :value="current.attempt" @change="selectedAttempt=$event" :options="attempts.map(item=>({value:item.attempt,label:`第 ${item.attempt} 次执行`}))" />
        <t-button variant="outline" @click="copyLogs">复制诊断信息</t-button>
      </div>
      <div v-if="attemptSteps(current).length" class="compose-log-steps">
        <div v-for="step in attemptSteps(current)" :key="step.step" class="compose-log-step">
          <div class="compose-log-step__main">
            <span class="compose-log-step__label">{{ step.label }}</span>
            <span v-if="stepMetricsText(step)" class="compose-log-step__metrics">{{ stepMetricsText(step) }}</span>
            <span v-if="step.error_label" class="compose-log-step__error">{{ step.error_label }}</span>
          </div>
          <span class="compose-log-step__duration">{{ formatDurationMs(step.duration_ms) }}</span>
        </div>
      </div>
      <div class="log-lines">
        <div v-for="(entry,index) in current.logs_json" :key="index" class="log-line">
          <span class="log-line__ts">{{ formatDateTime(entry.ts) }}</span>
          <span class="log-line__level" :class="logLevelClass(entry.level)">[{{ entry.level || 'info' }}]</span>
          <span class="log-line__msg">{{ logDetailText(entry) }}</span>
        </div>
      </div>
    </div>
    <p v-else class="compose-log-empty">暂无执行记录</p>
  </ResourceOverlay>
</template>
<style scoped>
.compose-detail__failure-reason { color: var(--wt-danger); }
.compose-detail__config :deep(.resource-descriptions) { --resource-description-label-width: 152px; }
.compose-detail__timeline { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--wt-color-border-subtle); }
.compose-detail__subhead { margin-bottom: 8px; font-size: 13px; font-weight: 500; color: var(--wt-text-tertiary); }
.compose-log-dialog { display: flex; flex-direction: column; gap: 16px; }
.compose-log-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.compose-log-select { width: 180px; }
.compose-log-steps { display: grid; gap: 8px; padding: 12px 14px; border-radius: var(--wt-radius-md); background: var(--wt-color-bg-subtle); border: 1px solid var(--wt-color-border-subtle); }
.compose-log-step { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; font-size: 13px; }
.compose-log-step__main { display: flex; align-items: baseline; flex-wrap: wrap; gap: 8px; min-width: 0; }
.compose-log-step__label { color: var(--wt-text-primary); font-weight: 500; }
.compose-log-step__metrics { color: var(--wt-text-tertiary); font-size: 12px; }
.compose-log-step__error { color: var(--wt-danger); font-size: 12px; }
.compose-log-step__duration { flex: none; color: var(--wt-text-tertiary); font-size: 12px; font-variant-numeric: tabular-nums; }
.log-lines { max-height: 360px; overflow: auto; padding: 12px 14px; border: 1px solid var(--wt-border); border-radius: var(--wt-radius-md); background: var(--wt-color-bg-subtle); font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 12px; line-height: 1.7; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
.log-line { display: flex; align-items: baseline; gap: 8px; padding: 2px 0; }
.log-line__ts { flex: none; color: var(--wt-text-tertiary); }
.log-line__level { flex: none; font-weight: 500; }
.log-line__level.is-info { color: var(--wt-primary); }
.log-line__level.is-warn { color: var(--wt-warning); }
.log-line__level.is-error { color: var(--wt-danger); }
.log-line__msg { min-width: 0; color: var(--wt-text-primary); }
.compose-log-empty { margin: 0; color: var(--wt-text-tertiary); font-size: 13px; }
</style>
