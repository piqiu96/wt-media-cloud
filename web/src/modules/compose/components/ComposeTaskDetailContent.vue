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
const latestAttempt=computed(()=>props.attempts[0]||null)
const progressSteps=computed(()=>{
  const row=props.detail||{}
  const steps=attemptSteps(latestAttempt.value)
  const sumDuration=items=>items.reduce((sum,item)=>sum+(Number(item.duration_ms)||0),0)
  const bucketFor=step=>{
    const key=String(step.step||'').toLowerCase(),label=String(step.label||'')
    if(key.includes('cut')||key.includes('compose')||key.includes('render')||label.includes('视频合成'))return 'cutting'
    if(key.includes('upload')||key.includes('commit')||key.includes('save')||key.includes('cover')||label.includes('上传')||label.includes('保存')||label.includes('封面'))return 'save'
    return 'prepare'
  }
  const grouped={prepare:[],cutting:[],save:[]}
  for(const step of steps)grouped[bucketFor(step)].push(step)
  const stageBucket=row.stage==='cutting'?'cutting':['uploading','committing'].includes(row.stage)?'save':'prepare'
  const failedAt=grouped.save.some(s=>s.error_label)||grouped.save.length?'save':grouped.cutting.some(s=>s.error_label)||grouped.cutting.length?'cutting':'prepare'
  const statusOf=key=>{
    if(row.status==='success')return 'finish'
    if(row.status==='pending'||row.status==='cancelled')return 'default'
    const order=['prepare','cutting','save'],idx=order.indexOf(key)
    if(row.status==='running'){
      const activeIdx=order.indexOf(stageBucket)
      return idx<activeIdx?'finish':idx===activeIdx?'process':'default'
    }
    if(row.status==='failed'){
      const errIdx=order.indexOf(failedAt)
      return idx<errIdx?'finish':idx===errIdx?'error':'default'
    }
    return 'default'
  }
  const contentOf=(key,st)=>{
    const items=grouped[key],dur=sumDuration(items)
    if(st==='error')return items.find(s=>s.error_label)?.error_label||row.error_message||'执行失败'
    if(st==='process')return `${row.progress||0}%`
    if(dur>0)return formatDurationMs(dur)
    if(st==='finish')return '已完成'
    if(row.status==='cancelled'&&key==='prepare')return '已取消'
    return row.status==='pending'&&key==='prepare'?'排队等待处理':'等待执行'
  }
  return [
    {key:'prepare',title:'准备素材'},
    {key:'cutting',title:'视频合成'},
    {key:'save',title:'保存成片'},
  ].map(item=>{const status=statusOf(item.key);return {...item,status,content:contentOf(item.key,status)}})
})
const totalDuration=computed(()=>{
  const row=props.detail
  if(row?.status==='success'&&row.started_at&&row.finished_at){
    const ms=Date.parse(row.finished_at)-Date.parse(row.started_at)
    if(ms>0)return formatDurationMs(ms)
  }
  return ''
})
const formattedLogs=computed(()=>(current.value?.logs_json||[]).map(logLine).join('\n'))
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
  const template = props.templates.find((item) => item.code === row.template_code && row.version === item.template_version)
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
  <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="任务信息">
    <ResourceDescriptions class="compose-detail__fields">
      <t-descriptions-item label="任务名称" full><span>{{ taskName(detail) }}</span></t-descriptions-item>
      <t-descriptions-item label="任务 ID"><ResourceId :value="detail.id" /></t-descriptions-item>
      <t-descriptions-item label="当前状态"><span class="compose-detail__status"><ResourceStatusBadge :tone="statusTones[detail.status] || 'neutral'" :label="taskStatus(detail)" /><span v-if="totalDuration" class="compose-detail__duration">耗时 {{ totalDuration }}</span></span></t-descriptions-item>
      <t-descriptions-item label="触发方式"><span>{{ triggerLabel(detail.trigger_type) }}</span></t-descriptions-item>
      <t-descriptions-item label="负责人"><span>{{ detail.operator_name || '未记录' }}</span></t-descriptions-item>
      <t-descriptions-item label="关联素材"><ResourceNameLink behavior="preview" :title="detail.material_title" @click="emit('material', detail.material_id)">{{ detail.material_title }}</ResourceNameLink></t-descriptions-item>
      <t-descriptions-item label="合成策略"><ResourceNameLink behavior="preview" @click="emit('strategy', detail.compose_strategy_id)">{{ strategyName(detail) }}</ResourceNameLink></t-descriptions-item>
      <t-descriptions-item label="任务批次"><ResourceNameLink behavior="preview" v-if="detail.batch_id" @click="emit('batch', detail.batch_id)">{{ detail.batch_name }}</ResourceNameLink><span v-else>未记录</span></t-descriptions-item>
      <t-descriptions-item label="生成成片"><ResourceNameLink behavior="preview" v-if="outputID(detail)" :title="detail.output_name" @click="emit('output',outputID(detail))">{{detail.output_name}}</ResourceNameLink><span v-else class="compose-detail__muted">尚未生成</span></t-descriptions-item>
      <t-descriptions-item label="创建时间"><span>{{ formatDateTime(detail.created_at) }}</span></t-descriptions-item>
      <t-descriptions-item label="完成时间"><span>{{ formatDateTime(detail.finished_at) }}</span></t-descriptions-item>
    </ResourceDescriptions>
  </ResourceSection></component>
  <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="执行进度">
    <template #actions><t-button variant="text" theme="primary" @click="logsVisible=true">查看合成日志</t-button></template>
    <t-steps class="compose-detail__steps" readonly>
      <t-step-item v-for="item in progressSteps" :key="item.key" :title="item.title" :status="item.status" :content="item.content" />
    </t-steps>
    <div v-if="detail.status==='running'" class="compose-detail__progress"><t-progress :percentage="detail.progress" /></div>
    <FeedbackAlert v-if="detail.status === 'failed' && detail.error_message" class="compose-detail__failure" theme="error" :message="detail.error_message" />
  </ResourceSection></component>
  <component :is="summary ? 'div' : ResourceCard"><ResourceSection class="compose-detail__config" title="合成配置快照">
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
        <t-button class="wt-secondary-button" variant="outline" @click="copyLogs">复制诊断信息</t-button>
      </div>
      <ResourceSection v-if="attemptSteps(current).length" title="阶段耗时">
        <ResourceDescriptions :columns="1" class="compose-log-steps-desc">
          <t-descriptions-item v-for="step in attemptSteps(current)" :key="step.step" :label="step.label">
            <span>{{ formatDurationMs(step.duration_ms) }}<template v-if="stepMetricsText(step)">，{{ stepMetricsText(step) }}</template><span v-if="step.error_label" class="compose-log-error">，{{ step.error_label }}</span></span>
          </t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection>
      <ResourceSection title="诊断日志">
        <pre v-if="current.logs_json?.length" class="log-lines">{{ formattedLogs }}</pre>
        <p v-else class="compose-log-empty">暂无结构化日志</p>
      </ResourceSection>
    </div>
    <p v-else class="compose-log-empty">暂无执行记录</p>
  </ResourceOverlay>
</template>
<style scoped>
.compose-detail__status { display: inline-flex; align-items: center; gap: 8px; }
.compose-detail__duration { font-size: 13px; color: var(--wt-text-tertiary); font-variant-numeric: tabular-nums; }
.compose-detail__muted { color: var(--wt-text-tertiary); }
.compose-detail__steps { padding-top: 4px; }
.compose-detail__progress { margin-top: 16px; }
.compose-detail__failure { margin-top: 16px; }
.compose-detail__config :deep(.resource-descriptions) { --resource-description-label-width: 152px; }
.compose-detail__timeline { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--wt-color-border-subtle); }
.compose-detail__subhead { margin-bottom: 8px; font-size: 13px; font-weight: 500; color: var(--wt-text-tertiary); }
.compose-log-dialog { display: flex; flex-direction: column; gap: 16px; }
.compose-log-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.compose-log-select { width: 180px; }
.compose-log-steps-desc { --resource-description-label-width: 120px; }
.compose-log-error { color: var(--wt-danger); }
.log-lines { margin: 0; max-height: 320px; overflow: auto; padding: 12px 14px; border: 1px solid var(--wt-border); border-radius: var(--wt-radius-sm); background: var(--wt-color-bg-subtle); color: var(--wt-text-primary); font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 12px; line-height: 1.65; white-space: pre-wrap; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
.compose-log-empty { margin: 0; color: var(--wt-text-tertiary); font-size: 13px; }
</style>
