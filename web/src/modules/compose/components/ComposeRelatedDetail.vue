<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import { createComposeClient } from '../../../shared/api/compose.js'
import { createMaterialsClient } from '../../../shared/api/materials.js'
import { relatedTarget } from '../relatedTarget.js'
import ComposeTaskDetailContent from './ComposeTaskDetailContent.vue'
import ComposeBatchProgress from './ComposeBatchProgress.vue'
import ComposeStrategySummary from './ComposeStrategySummary.vue'
import ComposeOutputDetail from './ComposeOutputDetail.vue'
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue'
const attempts=ref([])
// Each association owns its instance and draft-free state. Returning to an ancestor
// closes its descendants rather than changing an object hidden under another layer.
const props=defineProps({visible:Boolean,kind:String,entityId:[Number,String],canRetry:Boolean,outputDialog:Boolean,ancestors:{type:Array,default:()=>[]}})
const emit=defineEmits(['update:visible','back'])
const client=createComposeClient(),materials=createMaterialsClient()
const child=ref(null),row=ref(null),loading=ref(false),error=ref(''),templates=ref([]),teams=ref([]),categories=ref([]),videoUrl=ref('')
const current=computed(()=>({kind:props.kind,id:props.entityId,key:`${props.kind}-${props.entityId}`}))
const path=computed(()=>[...props.ancestors,current.value])
const title=computed(()=>({task:'任务速览',batch:'批次摘要',material:'素材速览',strategy:'策略速览',output:'成片速览'})[props.kind]||'详情')
let sequence=0
function open(kind,id){const target=relatedTarget(path.value,kind,id);if(!target)return;if(target.back)back(target.back);else child.value=target}
function back(key){if(key===current.value.key)child.value=null;else emit('back',key)}
function close(){child.value=null;emit('update:visible',false)}
async function load(){
 const request=++sequence
 if(!props.visible)return
 loading.value=true;error.value='';row.value=null;videoUrl.value=''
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
 <ResourceOverlay kind="dialog" :visible="visible" :title="title" :width="kind==='batch'?560:800" :footer="false" @close="close">
  <ResourceDescriptions v-if="kind==='material' && row"><t-descriptions-item label="素材 ID">{{row.id}}</t-descriptions-item><t-descriptions-item label="素材名称">{{row.title}}</t-descriptions-item><t-descriptions-item label="作者">{{row.author_name}}</t-descriptions-item></ResourceDescriptions>
  <template v-if="kind==='batch' && row"><p>{{row.batch.name}}</p><ComposeBatchProgress :counts="row.batch.counts"/></template>
  <ComposeTaskDetailContent summary v-if="kind==='task' && row" :detail="row" :templates="templates" :attempts="attempts" @material="open('material',$event)" @strategy="open('strategy',$event)" @output="open('output',$event)" @batch="open('batch',$event)" />
  <FeedbackAlert v-if="error" theme="error" :message="error" /><t-button v-if="error" variant="text" @click="load">重试</t-button>
  <t-loading :loading="loading">
   <ComposeStrategySummary summary v-if="kind==='strategy'&&row" :strategy="row" :templates="templates" :team="teams.find(item=>item.id===row.team_id)?.name" :category="categories.find(item=>item.id===row.category_id)?.name" />
   <ComposeOutputDetail summary v-if="kind==='output'&&row" :detail="row" :preview-url="videoUrl" :preview-loading="loading" :inline-video="outputDialog" management linkable @retry-preview="load" @open-material="open('material',$event)" @open-strategy="open('strategy',$event)" @open-task="open('task',$event)" @open-batch="open('batch',$event)" />
  </t-loading>
 </ResourceOverlay>
 <ComposeRelatedDetail v-if="child" :key="child.key" :visible="visible" :kind="child.kind" :entity-id="child.id" :ancestors="path" :can-retry="canRetry" @update:visible="child=null" @back="back" />
</template>
