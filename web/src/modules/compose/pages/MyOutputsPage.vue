<script setup>
import {downloadPage,downloadOptions} from '../../transfer/downloadStatus.js'
import ResourceFilterBar from '../../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceDateRange from '../../../shared/ui/resource/ResourceDateRange.vue'
import '../production.css'
import ResourceDetailPage from '../../../shared/ui/resource/ResourceDetailPage.vue'
import ResourceSelectionToolbar from '../../../shared/ui/resource/ResourceSelectionToolbar.vue'
import { computed,onMounted,onUnmounted,ref } from 'vue'
import { useRoute,useRouter } from 'vue-router'
import { canRunLocalAgent } from '../../../utils.js'
import { outputUnavailable } from '../../publication/eligibility.js'
import BusinessSelect from '../../../shared/ui/fields/BusinessSelect.vue'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import { feedback } from '../../../shared/ui/feedback/index.js'
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue'
import ResourcePageHeader from '../../../shared/ui/resource/ResourcePageHeader.vue'
import { useAutoRefresh } from '../../../shared/utils/useAutoRefresh.js'
import { createComposeClient } from '../../../shared/api/compose.js'
import { createFileTransferClient } from '../../../shared/api/fileTransfer.js'
import { createSessionClient } from '../../../shared/api/session.js'
import { createdRangeParams } from '../createdRange.js'
import { missingOperatorOption,operatorIdFromOption } from '../operatorFilter.js'
import { OUTPUT_PLATFORMS } from '../strategySettings.js'
import { localDownloadReason } from '../../transfer/localDownloadEligibility.js'
import { canDownloadOutput,outputDownloadState } from '../outputManagement.js'
import { downloadedFileName } from '../../transfer/downloadFacts.js'
import { isDesktopRuntime,revealSavedFile,openSavedFile,savedFileStates } from '../../transfer/desktopBridge.js'
import { useDownloadCentre } from '../../transfer/downloadCentre.js'
import { createDownloadFailureMessage } from '../../transfer/downloadErrors.js'
import ComposeRelatedDetail from '../components/ComposeRelatedDetail.vue'
import ComposeOutputTable from '../components/ComposeOutputTable.vue'
import ComposeOutputDetail from '../components/ComposeOutputDetail.vue'
import ComposeTaskCreateDialog from '../components/ComposeTaskCreateDialog.vue'
const client=createComposeClient(),transferClient=createFileTransferClient(),sessionClient=createSessionClient(),downloadCentre=useDownloadCentre(),route=useRoute(),router=useRouter()
const related=ref({visible:false,kind:'task',id:null})
const rows=ref([]),total=ref(0),loading=ref(false),error=ref('')
const pagination=ref({current:1,pageSize:10}), batchID=ref(route.query.batch_id || '')
const filters=ref({search:'',team_id:'',category_id:'',operator:'',platform:'',download_status:'',created_range:[]})
const currentUser=ref(null),teams=ref([]),templates=ref([]),categories=ref([]),enabledCategories=ref([]),operatorOptions=ref([]),operatorsLoading=ref(false)
const selectedRowKeys=ref([]),knownRows=ref({}),batchDownloading=ref(false),batchResult=ref(''),downloadingID=ref(null)
const downloadTasks=ref([]),localFiles=ref({}),downloadKnown=ref(false),detailVisible=ref(false),detail=ref(null),previewUrl=ref(''),previewLoading=ref(false),detailLoading=ref(false)
let operatorRequest=0,loadSequence=0,downloadPoller=null,detailSequence=0
const createVisible=ref(false),createSource=ref(null)
const isAdmin=computed(()=>currentUser.value?.role==='admin'),isSenior=computed(()=>currentUser.value?.role==='senior_operator'),canFilterOperators=computed(()=>isAdmin.value||isSenior.value)
const operatorFilterOptions=computed(()=>operatorOptions.value.map(option=>({value:`op:${option.id}`,label:option.display_name})))
const categoryFilterOptions=computed(()=>{const own=new Set(currentUser.value?.category_ids||[]);return enabledCategories.value.filter(category=>isAdmin.value||isSenior.value||own.has(category.id)).map(row=>({value:row.id,label:row.name}))})
const selectedRows=computed(()=>selectedRowKeys.value.map(id=>knownRows.value[id]).filter(Boolean))
const canPublish=computed(()=>canRunLocalAgent(currentUser.value))
function publicationReason(targets){if(!canPublish.value)return '当前角色不承担发布执行';if(targets.length!==1)return '当前支持选择一条成片创建单任务';return outputUnavailable(targets[0],targets[0].category_id)}
const publishingReason=computed(()=>publicationReason(selectedRows.value))
async function goPublish(targets){const reason=publicationReason(targets);if(reason){feedback.toast.info(reason);return}await router.push({path:'/publish',query:{output_id:String(targets[0].id)}})}
function categoryName(id){return categories.value.find(row=>row.id===id)?.name||'—'}
function teamName(id){return teams.value.find(row=>row.id===id)?.name||'—'}
function downloadFor(row){const name=downloadedFileName(downloadTasks.value,row.id);return outputDownloadState(downloadTasks.value,row.id,name?localFiles.value[name]:null,isDesktopRuntime(),row.download_status)}
function downloadReason(row){return localDownloadReason(currentUser.value)||row?.actions?.download_reason||''}
function canDownload(row){return downloadKnown.value && !localDownloadReason(currentUser.value)&&canDownloadOutput(row,downloadFor(row))}
let factsRequest
async function refreshDownloadFacts() {
  if (factsRequest) return factsRequest
  factsRequest = readDownloadFacts().finally(() => { factsRequest = null })
  return factsRequest
}
async function readDownloadFacts() {
  try {
    const data = await transferClient.listTasks({limit:200})
    const tasks = (Array.isArray(data) ? data : data.items || []).filter(task => task.asset_type === 'composite_output')
    const names = [...new Set(tasks.map(task => downloadedFileName(tasks, task.asset_id)).filter(Boolean))]
    const files = await savedFileStates(names)
    downloadTasks.value = tasks
    localFiles.value = files
    downloadKnown.value = true
  } catch { downloadKnown.value = false }
}
async function loadOperators() {
 const request=++operatorRequest
 operatorOptions.value=[]
 operatorsLoading.value=false
 if(!canFilterOperators.value)return
 if(isAdmin.value&&!filters.value.team_id){filters.value.operator='';return}
 operatorsLoading.value=true
 try{
  const data=await client.listComposeOperators({team_id:isAdmin.value?Number(filters.value.team_id):undefined})
  if(request!==operatorRequest)return
  operatorOptions.value=data||[]
  if(missingOperatorOption(filters.value.operator,operatorFilterOptions.value))filters.value.operator=''
 }finally{if(request===operatorRequest)operatorsLoading.value=false}
}

function onTeamFilterChange(){filters.value.operator='';loadOperators().catch(()=>{})}
const requestedScope=ref(null)
async function load({resetPage=false,quiet=false,applyFilters=false}={}) {
 if (resetPage) pagination.value.current = 1
 if (!quiet) loading.value = true
 if(!quiet)error.value=''
 const sequence=++loadSequence
 try{
  const params={page:pagination.value.current,page_size:pagination.value.pageSize,search:filters.value.search.trim(),platform:filters.value.platform,download_status:filters.value.download_status,...createdRangeParams(filters.value.created_range)}
  if(batchID.value)params.batch_id=batchID.value
  if(filters.value.category_id)params.category_id=filters.value.category_id
  if(isAdmin.value&&filters.value.team_id)params.team_id=Number(filters.value.team_id)
  const namedOperator=operatorIdFromOption(filters.value.operator)
  if((isAdmin.value||isSenior.value)&&namedOperator)params.operator_id=namedOperator
  if(applyFilters||!requestedScope.value){requestedScope.value={...params};delete requestedScope.value.page;delete requestedScope.value.page_size}
  for(const key of Object.keys(params))if(!['page','page_size'].includes(key))delete params[key]
  Object.assign(params,requestedScope.value)
  const {download_status,...scope}=params
  await refreshDownloadFacts()
  if (sequence !== loadSequence) return
  if (download_status && !downloadKnown.value) throw new Error('无法读取下载状态，请重试')
  const tasks = downloadTasks.value, files = localFiles.value
  const data = await downloadPage(query => {
    if (sequence !== loadSequence) throw new Error('查询已更新')
    return client.listComposeOutputs(query)
  }, scope, download_status, row => outputDownloadState(tasks, row.id, files[downloadedFileName(tasks, row.id)], isDesktopRuntime(), row.download_status))
  if(sequence!==loadSequence)return
  rows.value=data.items||[];total.value=data.total||0
  for(const row of rows.value)knownRows.value[row.id]=row
 }catch(e){if(!quiet&&sequence===loadSequence)error.value=e?.message||'读取成片失败'}finally{if(!quiet&&sequence===loadSequence)loading.value=false}
}
function query(){selectedRowKeys.value=[];load({resetPage:true,applyFilters:true})}
function reset(){batchID.value='';filters.value={search:'',team_id:'',category_id:'',operator:'',platform:'',download_status:'',created_range:[]};query()}
function paginate(data){pagination.value.current=data.current;pagination.value.pageSize=data.pageSize;load()}
useAutoRefresh(() => load({ quiet: true }), { shouldSkip: () =>detailVisible.value||createVisible.value||related.value.visible||selectedRowKeys.value.length>0||batchDownloading.value||downloadingID.value!==null})
function openMaterial(id){related.value={visible:true,kind:'material',id:Number(id)}}
function openStrategy(id){related.value={visible:true,kind:'strategy',id:Number(id)}}
async function openDirectory(){
  try {await revealSavedFile(downloadFor(detail.value.output).fileName)} catch(error){feedback.toast.error(error.message || '打开目录失败')}
}
async function cancelDownload(){
  const task = downloadFor(detail.value.output).task
  if (!task) return
  try {await transferClient.cancelTask(task.id); await refreshDownloadFacts()} catch(error){feedback.toast.error(error.message || '取消下载失败')}
}
function openTask(id){related.value={visible:true,kind:'task',id:Number(id)}}
function openBatch(id){related.value={visible:true,kind:'batch',id:Number(id)}}
async function openDetail(row){const sequence=++detailSequence;detailVisible.value=true;detailLoading.value=true;detail.value=null;previewUrl.value='';try{const data=await client.getComposeOutput(row.id);if(sequence!==detailSequence)return;detail.value=data;await refreshDownloadFacts();await retryPreview()}catch(e){feedback.toast.error(e?.message||'打开成片失败');detailVisible.value=false}finally{if(sequence===detailSequence)detailLoading.value=false}}
async function retryPreview(){
 if(!detail.value?.output?.id||previewLoading.value)return
 const id=detail.value.output.id
 const sequence=detailSequence
 const previousStatus=detail.value.output.video?.status
 previewLoading.value=true
 try{
  try{
   const link=await client.getComposeOutputVideoUrl(id)
   if(sequence!==detailSequence)return
   previewUrl.value=link?.url||''
  }catch{
   if(sequence!==detailSequence)return
   previewUrl.value=''
  }
  if(Boolean(previewUrl.value)===(previousStatus==='ready'))return
  const updated=await client.getComposeOutput(id)
  if(sequence!==detailSequence)return
  detail.value=updated
  if(updated.output?.video?.status!==previousStatus)await load({quiet:true})
 }catch{
  // Keep the file access result if the updated metadata cannot be loaded.
 }finally{
  previewLoading.value=false
 }
}
async function openLocalFile(){const state=downloadFor(detail.value.output);if(state.key!=='downloaded'||!state.fileName)return;try{await openSavedFile(state.fileName)}catch(e){feedback.toast.error(e?.message||'打开本机文件失败');await refreshDownloadFacts()}}
async function download(row){if(downloadingID.value!==null||!canDownload(row))return;downloadingID.value=row.id;try{await client.createOutputDownload(row.id);feedback.toast.info('下载任务已提交，可在下载中心查看进度');downloadCentre.open();await refreshDownloadFacts()}catch(e){feedback.toast.error(createDownloadFailureMessage(e));await load({quiet:true})}finally{downloadingID.value=null}}
async function batchDownload(targets){if(batchDownloading.value)return;batchDownloading.value=true;let submitted=0,skipped=0;const failures=[];try{for(const row of targets){if(!canDownload(row)){skipped++;continue}try{await client.createOutputDownload(row.id);submitted++}catch(e){failures.push(`成片 ${row.id}：${createDownloadFailureMessage(e)}`)}}batchResult.value=`共 ${targets.length} 项：已提交 ${submitted} 个下载任务，跳过 ${skipped} 项，失败 ${failures.length} 项。${failures.join('；')}`;if(failures.length)await load({quiet:true});if(submitted)downloadCentre.open();await refreshDownloadFacts()}finally{batchDownloading.value=false}}
async function remake(row){try{const data=await client.getComposeOutput(row.id);if(!data.output?.actions?.remake){feedback.toast.error(data.output?.actions?.remake_reason||'暂不能再次制作');return}createSource.value=data;createVisible.value=true}catch(e){feedback.toast.error(e?.message||'读取原制作配置失败')}}
function onCreated(result){if(result.created?.length){feedback.toast.success(`已创建 ${result.created.length} 个新任务，原成片保留`);if(result.batch?.id)openBatch(result.batch.id)}}
onMounted(async()=>{try{const [me,teamRows,categoryRows,enabledRows]=await Promise.all([sessionClient.me(),client.listTeams(),client.listCategories({scope:'all'}),client.listCategories({scope:'all',enabled:true})]);currentUser.value=me;teams.value=teamRows||[];categories.value=categoryRows||[];enabledCategories.value=enabledRows||[];loadOperators().catch(()=>{})}catch(e){error.value=e?.message||'读取筛选项失败'}await load();downloadPoller=setInterval(()=>{if(downloadTasks.value.some(row=>['pending','running'].includes(row.status)))refreshDownloadFacts()},5000);const id=String(route.query.output_id||'');if(/^\d+$/.test(id))openDetail({ id: Number(id) })})
onUnmounted(()=>{loadSequence++;detailSequence++;if(downloadPoller)clearInterval(downloadPoller)})
</script>
<template>
 <t-loading :loading="loading" :show-overlay="true"><div class="wt-resource-page resource-visual-approved resource-list-page production-page my-outputs-page">
  <template v-if="!detailVisible && !createVisible">
  <ResourcePageHeader title="成片管理" />
  <FeedbackAlert v-if="error" theme="error" :message="error" closable @close="error=''" />
  <ResourceCard class="resource-list-panel my-outputs-card">
   <ResourceFilterBar>
    <label v-if="batchID" class="wt-filter-field"><span class="wt-filter-field__label">所属批次</span><t-input v-model="batchID" clearable readonly @clear="batchID='';query()" /></label>
    <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">综合搜索</span><t-input v-model="filters.search" clearable placeholder="名称、素材 ID、批次 ID" @enter="query" /></label>
    <label v-if="isAdmin" class="wt-filter-field"><span class="wt-filter-field__label">运营团队</span><BusinessSelect kind="team" filter v-model="filters.team_id" clearable @change="onTeamFilterChange"><t-option v-for="team in teams" :key="team.id" :value="team.id" :label="team.name" /></BusinessSelect></label>
    <label class="wt-filter-field"><span class="wt-filter-field__label">类目</span><BusinessSelect kind="category" filter v-model="filters.category_id" :options="categoryFilterOptions" clearable /></label>
    <label v-if="canFilterOperators" class="wt-filter-field"><span class="wt-filter-field__label">负责人</span><BusinessSelect kind="member" filter v-model="filters.operator" :options="operatorFilterOptions" :loading="operatorsLoading" :disabled="operatorsLoading||(isAdmin&&!filters.team_id)" clearable /></label>
<label class="wt-filter-field"><span class="wt-filter-field__label">适用平台</span><t-select v-model="filters.platform" :options="OUTPUT_PLATFORMS" placeholder="全部" clearable /></label>
<label class="wt-filter-field"><span class="wt-filter-field__label">下载状态</span><t-select v-model="filters.download_status" :options="downloadOptions" placeholder="全部" clearable /></label>
<label class="wt-filter-field compose-date-filter"><span class="wt-filter-field__label">生成时间</span><ResourceDateRange v-model="filters.created_range" value-type="YYYY-MM-DD" clearable /></label>









   <div class="wt-filter-actions"><t-button theme="primary" @click="query">查询</t-button><t-button variant="outline" class="wt-secondary-button" @click="reset">重置</t-button></div>
</ResourceFilterBar>
   <FeedbackAlert v-if="batchResult" theme="info" :message="batchResult" closable @close="batchResult=''" />
   <ResourceSelectionToolbar :count="selectedRowKeys.length" unit="个成片" @clear="selectedRowKeys=[]"><t-button variant="outline" :loading="batchDownloading" :disabled="!selectedRows.some(canDownload)" :title="localDownloadReason(currentUser)" @click="batchDownload(selectedRows)">下载（{{ selectedRowKeys.length }}）</t-button><span v-if="canPublish" :title="publishingReason"><t-button variant="outline" :disabled="!!publishingReason" @click="goPublish(selectedRows)">去发布</t-button></span></ResourceSelectionToolbar>
   <ComposeOutputTable :embedded="false" :admin="isAdmin" :team-name="teamName" @publish="goPublish([$event])" :rows="rows" v-model:selected-keys="selectedRowKeys" :video-state="downloadFor" :can-download="canDownload" :download-reason="downloadReason" :downloading-id="downloadingID" :category-name="categoryName" @detail="openDetail" @download="download" @remake="remake" @preview="related={visible:true,kind:'output',id:$event}" />
   <div class="pagination-bar"><t-pagination :show-jumper="false" :current="pagination.current" :page-size="pagination.pageSize" :total="total" :page-size-options="[10,20,50]" @change="paginate" /></div>
  </ResourceCard>
  </template>
  <ResourceDetailPage v-if="detailVisible && !createVisible" title="成片详情" @back="detailVisible=false">
    <t-loading :loading="detailLoading"><ComposeOutputDetail v-if="detail" :detail="detail" :preview-url="previewUrl" :preview-loading="previewLoading" :download-state="downloadFor(detail.output)" management linkable inline-video @retry-preview="retryPreview" @open-file="openLocalFile" @open-folder="openDirectory" @cancel-download="cancelDownload" @open-material="openMaterial" @open-strategy="openStrategy" @open-task="openTask" @open-batch="openBatch" /></t-loading>
    <template v-if="detail" #footer>
      <t-button v-if="canDownload(detail.output)" variant="outline" @click="download(detail.output)">{{downloadFor(detail.output).key==='failed'?'重新下载':'下载'}}</t-button>
      <t-button v-if="!isAdmin && detail.output.actions?.remake" variant="outline" @click="remake(detail.output)">再次制作</t-button>
      <t-button v-if="canPublish" theme="primary" @click="goPublish([detail.output])">去发布</t-button>
    </template>
  </ResourceDetailPage>
  <ComposeTaskCreateDialog v-model:visible="createVisible" :source-output="createSource" @created="onCreated" />
  <ComposeRelatedDetail v-model:visible="related.visible" :kind="related.kind" :entity-id="related.id" :can-retry="isAdmin||isSenior" output-dialog @open-detail="openDetail({ id: $event })" />
 </div></t-loading>
</template>
<style scoped>
.compose-date-filter :deep(.t-date-range-picker){width:100%;min-width:0;}.output-filter-hint{font-size:12px;line-height:1.6;color:var(--wt-text-tertiary);}.wt-advanced-filters>.output-filter-hint{flex-basis:100%;margin:0;}.output-related{display:flex;flex-direction:column;gap:4px;min-width:0;}.output-related > span:first-child{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:400;}.output-related span{font-size:12px;color:var(--wt-text-secondary);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;}
</style>
