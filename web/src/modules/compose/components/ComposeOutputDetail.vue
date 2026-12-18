<script setup>
import { assetText, settingFields, platformText } from '../strategySettings.js'
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue'
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue'
import { computed, ref, watch } from 'vue'
import { CopyIcon, CheckIcon } from 'tdesign-icons-vue-next'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { formatBytes,formatDurationMs } from '../../../shared/utils/units.js'
import ResourceStatusBadge from '../../../shared/ui/resource/ResourceStatusBadge.vue'
import { feedback } from '../../../shared/ui/feedback/index.js'
import { outputTitle, publicationLabel } from '../outputManagement.js'
const props=defineProps({summary: Boolean, detail:Object,previewUrl:{type:String,default:''},previewLoading:Boolean,inlineVideo:Boolean,templates:{type:Array,default:()=>[]},linkable:Boolean,management:Boolean,title:String,triggerType:String,taskName:String,downloadState:{type:Object,default:()=>({})},tabs:Array,tab:String})
const emit=defineEmits(['update:tab','retry-preview','open-material','open-strategy','open-task','open-batch','open-folder','open-file','cancel-download'])
const playbackFailed=ref(false),copiedLink=ref(false)
watch(()=>props.previewUrl,()=>{playbackFailed.value=false;copiedLink.value=false})
const task=computed(()=>props.detail?.trace?.compose_task||{})
const fields=computed(()=>{
 const trace=props.detail?.trace
 const template=props.templates.find(row=>row.code===task.value.template_code&&row.version===task.value.template_version)
 const schema=trace?.strategy?.template_schema||template?.schema
 return settingFields(schema).map(field=>{const value=task.value.config_snapshot?.[field.key];let text='—';if(field.resource_type)text=assetText(field,value,task.value);else if(typeof value==='boolean')text=value?'开启':'关闭';else if(typeof value==='number')text=field.key.endsWith('_seconds')?`${value} 秒`:String(value);else if(typeof value==='string'&&!value.includes('://'))text=value;return {...field,text}})
})
const metadata=computed(()=>{const output=props.detail?.output,media=output?.media||{};return [formatDurationMs(media.duration_ms),media.width&&media.height?`${media.width} × ${media.height}`:'—',output?.file_size_bytes>0?formatBytes(output.file_size_bytes):'—']})
const publishing=computed(()=>props.detail?.trace?.publishing)
const platformRows=computed(()=>publishing.value?.platforms||[])
const publicationTone = status => ({ published: 'success', arranged: 'info', unarranged: 'neutral' })[status] || 'neutral'
const templateName = computed(() => task.value.template_name || props.templates.find(item => item.code === task.value.template_code && item.version === task.value.template_version)?.name)
async function copyPreview() {
  try {
    await navigator.clipboard.writeText(props.previewUrl)
    copiedLink.value = true
    feedback.toast.success('临时链接已复制')
  } catch { feedback.toast.error('复制临时链接失败') }
}
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue'
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue'
import ResourceId from '../../../shared/ui/resource/ResourceId.vue'
import {progressOf} from '../../transfer/downloadFacts.js'
</script>
<template>
 <div class="output-detail" :class="{ 'output-detail--summary': summary }">
  <div>
    <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="成片预览">
    <video v-if="inlineVideo && previewUrl && !playbackFailed" class="output-detail__video"
     :src="previewUrl" :poster="detail.output.cover_candidates?.[0]?.resource_path || undefined" controls preload="metadata" aria-label="成片预览" @error="playbackFailed=true" />
    <p v-if="inlineVideo && playbackFailed" class="output-detail__hint" role="alert">
     成片预览加载失败 <t-link theme="primary" :disabled="previewLoading" @click="emit('retry-preview')">重试预览</t-link>
    </p>
    <div class="output-detail__specs">
     <span>时长 {{metadata[0]}}</span>
     <span>分辨率 {{metadata[1]}}</span>
     <span>文件大小 {{metadata[2]}}</span>
    </div>
    <div class="output-detail__file-list">
     <div class="output-detail__file-row">
      <div class="output-detail__file-info">
       <span class="output-detail__file-label">云端文件</span>
       <a v-if="previewUrl" class="output-detail__file-link" :href="previewUrl" target="_blank" rel="noopener noreferrer" :title="detail.output.file_name || '打开云端文件'">{{detail.output.file_name || '文件名未记录'}}</a>
       <span v-else class="output-detail__file-name">{{detail.output.file_name || '文件名未记录'}}</span>
      </div>
      <t-button v-if="!previewUrl" size="small" variant="text" :loading="previewLoading" @click="emit('retry-preview')">加载预览</t-button>
      <button v-else type="button" class="output-detail__copy-btn" aria-label="复制临时链接" :title="copiedLink ? '已复制' : '复制临时链接'" @click="copyPreview"><CheckIcon v-if="copiedLink" /><CopyIcon v-else /></button>
     </div>
     <div v-if="downloadState.label" class="output-detail__file-row">
      <div class="output-detail__file-info">
       <span class="output-detail__file-label">本机文件</span>
       <ResourceStatusBadge :tone="downloadState.tone" :label="downloadState.label" />
      </div>
      <t-space v-if="downloadState.key==='downloaded' && downloadState.localFile" size="small">
       <t-button size="small" variant="outline" @click="emit('open-file')">打开文件</t-button>
       <t-button size="small" variant="outline" @click="emit('open-folder')">打开目录</t-button>
      </t-space>
     </div>
     <div v-if="downloadState.task" class="download-line"><t-progress :percentage="progressOf(downloadState.task).percent || 0"/><t-button size="small" variant="text" @click="emit('cancel-download')">取消下载</t-button></div>
    </div>
    </ResourceSection></component>
    <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="候选封面"><div class="covers">
     <figure v-for="cover in detail.output.cover_candidates" :key="cover.file_id"><img :src="cover.resource_path" alt="候选封面"/><figcaption>{{cover.origin==='output_material_cover'?'素材封面':formatDurationMs(cover.frame_ms)}}</figcaption></figure>
    </div></ResourceSection></component>
  </div>
  <div>
   <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="基本信息"><ResourceDescriptions>
    <t-descriptions-item label="成片 ID"><ResourceId :value="detail.output.id"/></t-descriptions-item>
   <t-descriptions-item label="成片名称" :span="2"><span :title="!detail.output.name?'历史名称未记录':''">{{ outputTitle(detail.output) }}</span></t-descriptions-item>
   <t-descriptions-item label="负责人"><span :title="!detail.output.operator_name?'历史负责人无法可靠确定':''">{{ detail.output.operator_name || '—' }}</span></t-descriptions-item><t-descriptions-item label="适用平台">{{ platformText(detail.output.platforms || task.platforms || []) }}</t-descriptions-item><t-descriptions-item label="生成时间"><span>{{ formatDateTime(detail.output.created_at) }}</span></t-descriptions-item>
  </ResourceDescriptions></ResourceSection>
   </component>
   <component :is="summary ? 'div' : ResourceCard"><ResourceSection title="发布情况">
    <div v-if="platformRows.length" class="output-detail__platforms">
     <div v-for="row in platformRows" :key="row.platform" class="output-detail__platform-row">
      <span class="platform-label">{{platformText([row.platform])}}</span>
      <ResourceStatusBadge v-if="row.status" :tone="publicationTone(row.status)" :label="publicationLabel(row.status)" />
      <span v-else class="output-detail__muted">—</span>
     </div>
    </div>
    <p v-else class="output-detail__hint">暂无发布记录</p>
   </ResourceSection></component>
   <component :is="summary ? 'div' : ResourceCard">
  <ResourceSection title="制作来源"><ResourceDescriptions>
   <t-descriptions-item label="来源素材" :span="2"><ResourceNameLink behavior="preview" v-if="linkable && detail.trace?.material?.id" theme="primary" :title="detail.trace.material.title || `素材 ${detail.trace.material.id}`" @click="emit('open-material',detail.trace.material.id)">{{ detail.trace.material.title || `素材 ${detail.trace.material.id}` }}</ResourceNameLink><span v-else>{{ detail.trace?.material?.title || '—' }}</span></t-descriptions-item>
   <t-descriptions-item label="合成策略"><ResourceNameLink behavior="preview" v-if="linkable && detail.trace?.strategy?.id" theme="primary" @click="emit('open-strategy',detail.trace.strategy.id)">{{ detail.trace.strategy.name || detail.trace.strategy.id }}</ResourceNameLink><span v-else>{{ detail.trace?.strategy?.name || '—' }}</span></t-descriptions-item>
   <t-descriptions-item label="合成任务"><ResourceNameLink behavior="preview" v-if="linkable && task.id" theme="primary" @click="emit('open-task',task.id)">{{ task.display_name || `任务 ${task.id}` }}</ResourceNameLink><span v-else>{{ task.display_name || task.id || '—' }}</span></t-descriptions-item>
   <t-descriptions-item label="任务批次"><ResourceNameLink behavior="preview" v-if="linkable && task.batch_id" theme="primary" @click="emit('open-batch',task.batch_id)">{{ task.batch_name || `批次 ${task.batch_id}` }}</ResourceNameLink><span v-else>{{ task.batch_name || task.batch_id || '—' }}</span></t-descriptions-item>
   <t-descriptions-item label="成片设置"><span>{{ task.setting_name || detail.output.setting_name || '—' }}</span></t-descriptions-item>
   <t-descriptions-item label="模板版本"><span>{{ templateName ? `${templateName} v${task.template_version}` : '—' }}</span></t-descriptions-item>
  </ResourceDescriptions></ResourceSection><ResourceSection class="output-detail__config" title="创建时配置"><ResourceDescriptions v-if="fields.length"><t-descriptions-item v-for="field in fields" :key="field.key" :label="field.label">{{ field.text }}</t-descriptions-item></ResourceDescriptions><p v-else class="output-detail__hint">创建时参数未完整记录。</p></ResourceSection>
   </component>
  </div>
 </div>
</template>
<style scoped>
.output-detail { display:grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr); gap:16px; container-type:inline-size; }
.output-detail > div { display:flex; flex-direction:column; min-width:0; gap:16px; overflow-wrap:anywhere; }
.output-detail__video { width:100%; max-height:44vh; border-radius:var(--wt-radius-md); background:#0f172a; display:block; }
.output-detail__specs { display:flex; flex-wrap:wrap; gap:8px 18px; margin-top:12px; padding:10px 12px; border-radius:var(--wt-radius-sm); background:var(--wt-color-bg-subtle); font-size:13px; color:var(--wt-text-secondary); font-variant-numeric:tabular-nums; }
.output-detail__file-list { display:flex; flex-direction:column; margin-top:12px; }
.output-detail__file-row { display:flex; align-items:center; justify-content:space-between; gap:12px; padding:10px 0; border-bottom:1px solid var(--wt-color-border-subtle); }
.output-detail__file-row:last-child { border-bottom:0; padding-bottom:0; }
.output-detail__file-info { display:flex; align-items:center; gap:10px; min-width:0; flex:1; }
.output-detail__file-label { flex:none; width:64px; font-size:13px; color:var(--wt-text-tertiary); }
.output-detail__file-name { min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; font-size:13px; color:var(--wt-text-primary); }
.output-detail__file-link { min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; font-size:13px; color:var(--wt-primary); text-decoration:none; }
.output-detail__file-link:hover, .output-detail__file-link:focus-visible { color:var(--wt-primary-hover); text-decoration:underline; }
.output-detail__copy-btn { flex:none; display:inline-flex; align-items:center; justify-content:center; padding:4px; border:0; border-radius:4px; background:transparent; color:var(--wt-text-tertiary); cursor:pointer; }
.output-detail__copy-btn:hover { color:var(--wt-primary); background:var(--td-bg-color-container-hover); }
.output-detail__copy-btn:focus-visible { outline:2px solid var(--wt-primary); outline-offset:1px; }
.output-detail__hint { margin:8px 0 0; font-size:13px; color:var(--wt-text-tertiary); }
.output-detail__muted { color:var(--wt-text-tertiary); }
.covers { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:12px; }
.covers figure { margin:0; border:1px solid var(--wt-border); border-radius:var(--wt-radius-md); overflow:hidden; background:var(--wt-color-bg-subtle); }
.covers img { width:100%; aspect-ratio:16/9; object-fit:cover; display:block; }
.covers figcaption { padding:6px 10px; background:var(--wt-bg-card); border-top:1px solid var(--wt-color-border-subtle); font-size:12px; color:var(--wt-text-tertiary); font-variant-numeric:tabular-nums; }
.output-detail__platforms { display:grid; gap:8px; }
.output-detail__platform-row { display:flex; align-items:center; justify-content:space-between; gap:12px; padding:10px 14px; border-radius:var(--wt-radius-sm); background:var(--wt-color-bg-subtle); border:1px solid var(--wt-color-border-subtle); }
.platform-label { font-size:14px; color:var(--wt-text-primary); }
.output-detail__config { margin-top:24px; padding-top:20px; border-top:1px solid var(--wt-color-border-subtle); }
.output-detail__config :deep(.resource-descriptions) { --resource-description-label-width: 152px; }
.download-line { display:flex; align-items:center; gap:12px; padding-top:10px; }
.download-line :deep(.t-progress) { flex:1; min-width:0; }
.output-detail--summary { grid-template-columns:minmax(0,1fr); }
@media(max-width:960px){.output-detail {grid-template-columns:minmax(0,1fr);}}
</style>
