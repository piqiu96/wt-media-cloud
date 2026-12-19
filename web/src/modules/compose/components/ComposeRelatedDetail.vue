<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { CopyIcon, CheckIcon } from 'tdesign-icons-vue-next'
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import { feedback } from '../../../shared/ui/feedback/index.js'
import { createComposeClient } from '../../../shared/api/compose.js'
import { createMaterialsClient } from '../../../shared/api/materials.js'
import { relatedTarget } from '../relatedTarget.js'
import ComposeTaskDetailContent from './ComposeTaskDetailContent.vue'
import ComposeBatchProgress from './ComposeBatchProgress.vue'
import ComposeStrategySummary from './ComposeStrategySummary.vue'
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue'
import ResourceId from '../../../shared/ui/resource/ResourceId.vue'
import MaterialCover from '../../materials/components/MaterialCover.vue'
import { metricLabel } from '../../materials/materialFilters.js'
import { platformLabel } from '../../../shared/utils/platforms.js'
import { aspectLabel } from '../../../shared/utils/mediaAspect.js'
import { formatDurationMs } from '../../../shared/utils/units.js'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { triggerLabel } from '../labels.js'
import { platformText } from '../strategySettings.js'
import { outputTitle, publicationLabel } from '../outputManagement.js'
const attempts=ref([])
// Each association owns its instance and draft-free state. Returning to an ancestor
// closes its descendants rather than changing an object hidden under another layer.
const props=defineProps({visible:Boolean,kind:String,entityId:[Number,String],canRetry:Boolean,outputDialog:Boolean,ancestors:{type:Array,default:()=>[]}})
const emit=defineEmits(['update:visible','back','open-detail'])
const router=useRouter()
const client=createComposeClient(),materials=createMaterialsClient()
const child=ref(null),row=ref(null),loading=ref(false),error=ref(''),templates=ref([]),teams=ref([]),categories=ref([]),videoUrl=ref(''),copiedVideo=ref(false)
const current=computed(()=>({kind:props.kind,id:props.entityId,key:`${props.kind}-${props.entityId}`}))
const path=computed(()=>[...props.ancestors,current.value])
const title=computed(()=>({task:'任务速览',batch:'批次摘要',material:'素材速览',strategy:'策略速览',output:'成片预览'})[props.kind]||'详情')
const dialogWidth=computed(()=>props.kind==='material'?580:props.kind==='batch'?560:props.kind==='output'?640:800)
const categoryName=id=>categories.value.find(item=>item.id===id)?.name||''
const outputPlatforms=computed(()=>row.value?.trace?.publishing?.platforms||[])
let sequence=0
function open(kind,id){const target=relatedTarget(path.value,kind,id);if(!target)return;if(target.back)back(target.back);else child.value=target}
function back(key){if(key===current.value.key)child.value=null;else emit('back',key)}
function close(){child.value=null;emit('update:visible',false)}
async function copyVideoLink(){
 if(!videoUrl.value)return
 try{await navigator.clipboard.writeText(videoUrl.value);copiedVideo.value=true;feedback.toast.success('临时链接已复制')}
 catch{feedback.toast.error('复制临时链接失败')}
}
function openFullOutputDetail(){
 const id=row.value?.output?.id||props.entityId
 close()
 if(props.outputDialog){emit('open-detail',Number(id));return}
 router?.push({path:'/finished-media',query:{output_id:String(id)}})
}
async function load(){
 const request=++sequence
 if(!props.visible)return
 loading.value=true;error.value='';row.value=null;videoUrl.value='';copiedVideo.value=false
 try{
  if(props.kind==='task'){
   const [task,logs,definitions]=await Promise.all([client.getComposeTask(props.entityId),client.listComposeTaskAttempts(props.entityId),client.listTemplates()]);if(request!==sequence)return
   row.value=task;attempts.value=Array.isArray(logs)?[...logs].reverse():[];templates.value=definitions
  }else if(props.kind==='batch'){
   const view=await client.getComposeTaskBatch(props.entityId);if(request===sequence)row.value=view
  }else if(props.kind==='strategy'){
   const [detail,definitions,teamRows,categoryRows]=await Promise.all([client.getStrategy(props.entityId),client.listTemplates(),client.listTeams(),client.listCategories()])
   if(request!==sequence)return
   row.value=detail;templates.value=definitions||[];teams.value=teamRows||[];categories.value=categoryRows||[]
  }else if(props.kind==='material'){
   const [detail,categoryRows]=await Promise.all([materials.get(props.entityId),client.listCategories()])
   if(request!==sequence)return
   row.value=detail;categories.value=categoryRows||[]
  }else if(props.kind==='output'){
   const detail=await client.getComposeOutput(props.entityId)
   if(request!==sequence)return
   row.value=detail
   const link=await client.getComposeOutputVideoUrl(props.entityId).catch(()=>null)
   if(request===sequence)videoUrl.value=link?.url||''
  }
 }catch(e){if(request===sequence)error.value=e?.message||'读取详情失败'}finally{if(request===sequence)loading.value=false}
}
onBeforeUnmount(()=>{++sequence})
watch(()=>[props.visible,props.kind,props.entityId],()=>{++sequence;child.value=null;if(props.visible)load()},{immediate:true})
</script>
<template>
 <ResourceOverlay kind="dialog" :visible="visible" :title="title" :width="dialogWidth" :footer="kind==='output' && !!row" @close="close">
  <FeedbackAlert v-if="error" theme="error" :message="error" /><t-button v-if="error" variant="text" @click="load">重试</t-button>
  <t-loading :loading="loading">
   <div v-if="kind==='material' && row" class="related-material">
    <div class="related-material__hero">
     <MaterialCover class="related-material__cover" :url="row.cover_url" />
     <div class="related-material__meta">
      <div class="related-material__title">{{ row.title || '未命名素材' }}</div>
      <div class="related-material__sub">
       <ResourceId :value="row.id" label="素材 ID" />
       <span v-if="row.platform">{{ platformLabel(row.platform) }}</span>
       <span v-if="row.author_name">{{ row.author_name }}</span>
       <span v-if="categoryName(row.category_id)">{{ categoryName(row.category_id) }}</span>
      </div>
      <div class="related-material__tags">
       <t-tag v-if="row.aspect" size="small" variant="light">{{ aspectLabel(row.aspect) }}</t-tag>
       <t-tag v-if="row.media_summary?.duration_ms" size="small" variant="light">{{ formatDurationMs(row.media_summary.duration_ms) }}</t-tag>
      </div>
     </div>
    </div>
    <div class="related-material__metrics">
     <div class="related-material__tile"><span>点赞</span><strong>{{ metricLabel(row, 'like_count') }}</strong></div>
     <div class="related-material__tile"><span>收藏</span><strong>{{ metricLabel(row, 'favorite_count') }}</strong></div>
     <div class="related-material__tile"><span>评论</span><strong>{{ metricLabel(row, 'comment_count') }}</strong></div>
    </div>
    <div v-if="row.source_url" class="related-material__actions">
     <a class="related-material__link" :href="row.source_url" target="_blank" rel="noopener noreferrer">打开原视频页面</a>
    </div>
   </div>
   <div v-if="kind==='batch' && row" class="related-batch">
    <ResourceDescriptions :columns="1">
     <t-descriptions-item label="批次名称">{{ row.batch.name }}</t-descriptions-item>
     <t-descriptions-item label="批次 ID"><ResourceId :value="row.batch.id" label="批次 ID" /></t-descriptions-item>
     <t-descriptions-item v-if="row.batch.strategy_name" label="合成策略">{{ row.batch.strategy_name }}</t-descriptions-item>
     <t-descriptions-item v-if="row.batch.trigger_type" label="触发方式">{{ triggerLabel(row.batch.trigger_type) }}</t-descriptions-item>
     <t-descriptions-item v-if="row.batch.operator_name" label="负责人">{{ row.batch.operator_name }}</t-descriptions-item>
     <t-descriptions-item v-if="row.batch.created_at" label="创建时间">{{ formatDateTime(row.batch.created_at) }}</t-descriptions-item>
    </ResourceDescriptions>
    <ComposeBatchProgress :counts="row.batch.counts"/>
   </div>
   <ComposeTaskDetailContent summary v-if="kind==='task' && row" :detail="row" :templates="templates" :attempts="attempts" @material="open('material',$event)" @strategy="open('strategy',$event)" @output="open('output',$event)" @batch="open('batch',$event)" />
   <ComposeStrategySummary summary v-if="kind==='strategy'&&row" :strategy="row" :templates="templates" :team="teams.find(item=>item.id===row.team_id)?.name" :category="categories.find(item=>item.id===row.category_id)?.name" />
   <div v-if="kind==='output' && row" class="related-output">
    <video v-if="videoUrl" class="related-output__video" :src="videoUrl" :poster="row.output?.cover_candidates?.[0]?.resource_path || undefined" controls preload="metadata" aria-label="成片预览" />
    <div v-else class="related-output__empty">成片视频暂无法在线预览 <t-link theme="primary" @click="load">重试</t-link></div>
    <div class="related-output__head">
     <div class="related-output__title">{{ outputTitle(row.output) }}</div>
     <div class="related-output__specs">
      <ResourceId :value="row.output?.id" label="成片 ID" />
      <span v-if="row.output?.aspect">{{ aspectLabel(row.output.aspect) }}</span>
      <span v-if="row.output?.media?.duration_ms">{{ formatDurationMs(row.output.media.duration_ms) }}</span>
      <span v-if="row.output?.media?.width && row.output?.media?.height">{{ row.output.media.width }}×{{ row.output.media.height }}</span>
     </div>
    </div>
    <div class="related-output__meta">
     <div class="related-output__tags">
      <t-tag v-for="item in outputPlatforms" :key="item.platform" size="small" variant="light">{{ platformText([item.platform]) }} {{ publicationLabel(item.status) }}</t-tag>
     </div>
     <div v-if="videoUrl" class="related-output__file">
      <a class="related-output__file-link" :href="videoUrl" target="_blank" rel="noopener noreferrer" :title="row.output?.file_name || '打开云端视频'">{{ row.output?.file_name || '打开云端视频' }}</a>
      <button type="button" class="related-output__copy" aria-label="复制临时链接" :title="copiedVideo ? '已复制' : '复制临时链接'" @click="copyVideoLink"><CheckIcon v-if="copiedVideo" /><CopyIcon v-else /></button>
     </div>
    </div>
   </div>
  </t-loading>
  <template v-if="kind==='output' && row" #footer>
   <t-button class="wt-secondary-button" variant="outline" @click="close">关闭</t-button>
   <t-button theme="primary" @click="openFullOutputDetail">查看详情</t-button>
  </template>
 </ResourceOverlay>
 <ComposeRelatedDetail v-if="child" :key="child.key" :visible="visible" :kind="child.kind" :entity-id="child.id" :ancestors="path" :can-retry="canRetry" @update:visible="child=null" @back="back" />
</template>
<style scoped>
.related-material { display:grid; gap:16px; }
.related-material__hero { display:flex; align-items:flex-start; gap:16px; min-width:0; }
.related-material__cover { width:112px; height:72px; flex:none; border-radius:var(--wt-radius-md); overflow:hidden; }
.related-material__meta { display:flex; flex-direction:column; gap:8px; min-width:0; flex:1; }
.related-material__title { font-size:15px; font-weight:500; line-height:22px; color:var(--wt-text-primary); overflow-wrap:anywhere; }
.related-material__sub { display:flex; flex-wrap:wrap; align-items:center; gap:6px 14px; font-size:12px; color:var(--wt-text-tertiary); }
.related-material__tags { display:flex; flex-wrap:wrap; gap:6px; }
.related-material__metrics { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:12px; }
.related-material__tile { display:grid; gap:4px; padding:12px 14px; border-radius:var(--wt-radius-md); background:var(--wt-color-bg-subtle); border:1px solid var(--wt-color-border-subtle); }
.related-material__tile span { font-size:12px; color:var(--wt-text-tertiary); }
.related-material__tile strong { font-size:18px; font-weight:500; line-height:1.2; color:var(--wt-text-primary); font-variant-numeric:tabular-nums; }
.related-material__actions { display:flex; justify-content:flex-end; padding-top:4px; }
.related-material__link { display:inline-flex; align-items:center; justify-content:center; height:32px; padding:0 14px; border-radius:var(--wt-radius-sm); background:var(--wt-primary); color:var(--wt-color-text-inverse); font-size:13px; text-decoration:none; }
.related-material__link:hover { background:var(--wt-primary-hover); }
.related-batch { display:grid; gap:16px; }
.related-output { display:grid; gap:14px; }
.related-output__video { width:100%; max-height:48vh; border-radius:var(--wt-radius-md); background:#0f172a; display:block; }
.related-output__empty { padding:36px 16px; text-align:center; border-radius:var(--wt-radius-md); background:var(--wt-color-bg-subtle); color:var(--wt-text-tertiary); font-size:13px; }
.related-output__head { display:flex; flex-wrap:wrap; align-items:baseline; justify-content:space-between; gap:8px 16px; }
.related-output__title { font-size:15px; font-weight:500; color:var(--wt-text-primary); min-width:0; }
.related-output__specs { display:inline-flex; align-items:center; gap:10px; font-size:12px; color:var(--wt-text-tertiary); font-variant-numeric:tabular-nums; }
.related-output__meta { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:8px 12px; padding-top:10px; border-top:1px solid var(--wt-color-border-subtle); }
.related-output__tags { display:inline-flex; flex-wrap:wrap; gap:6px; }
.related-output__file { display:inline-flex; align-items:center; gap:6px; min-width:0; max-width:100%; }
.related-output__file-link { min-width:0; max-width:260px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; font-size:12px; color:var(--wt-primary); text-decoration:none; }
.related-output__file-link:hover { text-decoration:underline; }
.related-output__copy { flex:none; display:inline-flex; align-items:center; justify-content:center; padding:4px; border:0; border-radius:4px; background:transparent; color:var(--wt-text-tertiary); cursor:pointer; }
.related-output__copy:hover { color:var(--wt-primary); background:var(--td-bg-color-container-hover); }
</style>
