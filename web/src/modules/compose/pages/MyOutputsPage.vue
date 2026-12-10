<script setup>
import ResourceFilterBar from '../../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceDateRange from '../../../shared/ui/resource/ResourceDateRange.vue'
import '../production.css'
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue'
import ResourceRowActions from '../../../shared/ui/resource/ResourceRowActions.vue'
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
import { opColumnWidth } from '../../../shared/ui/resource/opColumnWidth.js'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { publicObjectReadUrl } from '../../../shared/utils/objectReadUrl.js'
import { useAutoRefresh } from '../../../shared/utils/useAutoRefresh.js'
import { createComposeClient } from '../../../shared/api/compose.js'
import { createMaterialsClient } from '../../../shared/api/materials.js'
import { createFileTransferClient } from '../../../shared/api/fileTransfer.js'
import { createSessionClient } from '../../../shared/api/session.js'
import { createdRangeParams } from '../createdRange.js'
import { missingOperatorOption,operatorIdFromOption } from '../operatorFilter.js'
import { OUTPUT_PLATFORMS } from '../strategySettings.js'
import { localDownloadReason } from '../../transfer/localDownloadEligibility.js'
import { canDownloadOutput,outputDownloadState,outputVideoState } from '../outputManagement.js'
import { downloadedFileName } from '../../transfer/downloadFacts.js'
import { isDesktopRuntime,openSavedFile,savedFileStates } from '../../transfer/desktopBridge.js'
import { useDownloadCentre } from '../../transfer/downloadCentre.js'
import { createDownloadFailureMessage } from '../../transfer/downloadErrors.js'
import ComposeRelatedDetail from '../components/ComposeRelatedDetail.vue'
import ComposeOutputTable from '../components/ComposeOutputTable.vue'
import ComposeOutputMaterialDetail from '../components/ComposeOutputMaterialDetail.vue'
import ComposeOutputDetail from '../components/ComposeOutputDetail.vue'
import ComposeTaskCreateDialog from '../components/ComposeTaskCreateDialog.vue'
import ComposeStrategySummary from '../components/ComposeStrategySummary.vue'
import MaterialDetailDrawer from '../../materials/MaterialDetailDrawer.vue'
const client=createComposeClient(),materialsClient=createMaterialsClient(),transferClient=createFileTransferClient(),sessionClient=createSessionClient(),downloadCentre=useDownloadCentre(),route=useRoute(),router=useRouter()
const related=ref({visible:false,kind:'task',id:null})
const activeView=ref('batches'),rows=ref([]),total=ref(0),loading=ref(false),error=ref('')
const pages=ref({batches:{current:1,pageSize:20},outputs:{current:1,pageSize:20}}),pagination=computed(()=>pages.value[activeView.value])
const appliedScope=ref({})
const filters=ref({search:'',team_id:'',category_id:'',operator:'',platform:'',video_status:'',created_range:[]})
const currentUser=ref(null),teams=ref([]),templates=ref([]),categories=ref([]),enabledCategories=ref([]),operatorOptions=ref([]),operatorsLoading=ref(false)
const selectedRowKeys=ref([]),knownRows=ref({}),batchDownloading=ref(false),batchResult=ref(''),downloadingID=ref(null)
const downloadTasks=ref([]),localFiles=ref({}),downloadKnown=ref(false),detailVisible=ref(false),detail=ref(null),previewUrl=ref(''),previewLoading=ref(false),detailLoading=ref(false)
const materialGroup=ref(null),materialGroupVisible=ref(false),materialDrawer=ref({visible:false,row:null,loading:false}),strategyDrawer=ref({visible:false,row:null,loading:false}),createVisible=ref(false),createSource=ref(null)
let operatorRequest=0,loadSequence=0,downloadPoller=null,detailSequence=0
const isAdmin=computed(()=>currentUser.value?.role==='admin'),isSenior=computed(()=>currentUser.value?.role==='senior_operator'),canFilterOperators=computed(()=>isAdmin.value||isSenior.value)
const operatorFilterOptions=computed(()=>operatorOptions.value.map(option=>({value:`op:${option.id}`,label:option.display_name})))
const categoryFilterOptions=computed(()=>{const own=new Set(currentUser.value?.category_ids||[]);return enabledCategories.value.filter(category=>isAdmin.value||isSenior.value||own.has(category.id)).map(row=>({value:row.id,label:row.name}))})
const selectedRows=computed(()=>selectedRowKeys.value.map(id=>knownRows.value[id]).filter(Boolean))
const canPublish=computed(()=>canRunLocalAgent(currentUser.value))
function publicationReason(targets){if(!canPublish.value)return '当前角色不承担发布执行';if(targets.length!==1)return '当前支持选择一条成片创建单任务';return outputUnavailable(targets[0],targets[0].category_id)}
const publishingReason=computed(()=>publicationReason(selectedRows.value))
async function goPublish(targets){const reason=publicationReason(targets);if(reason){feedback.toast.info(reason);return}await router.push({path:'/publish',query:{output_id:String(targets[0].id)}})}
const videoOptions=[{value:'ready',label:'可用'},{value:'failed',label:'失败'},{value:'unknown',label:'未核验'}]
const columns = computed(() => [
 {colKey:'material_id',title:'素材 ID',width:90},
 {colKey:'material',title:'素材 / 作者',width:310},
 {colKey:'category',title:'类目',width:110},
 {colKey:'strategies',title:'使用策略',width:200},
 {colKey:'output_count',title:'实际成片',width:100},
 {colKey:'latest_created_at',title:'最近生成时间',width:155},
 {colKey:'op',title:'操作',width:opColumnWidth(['详情'],{variant:'text'}),fixed:'right'},
])
const tableScroll = computed(()=>({x:`${columns.value.reduce((sum,col)=>sum+(col.width||0),0)}px`}))
function categoryName(id){return categories.value.find(row=>row.id===id)?.name||'—'}
function teamName(id){return teams.value.find(row=>row.id===id)?.name||'—'}
function downloadFor(row){if(!downloadKnown.value)return{key:'unknown'};const name=downloadedFileName(downloadTasks.value,row.id);return outputDownloadState(downloadTasks.value,row.id,name?localFiles.value[name]:null,isDesktopRuntime())}
function videoFor(row){return outputVideoState(row,downloadFor(row))}
function downloadReason(row){return localDownloadReason(currentUser.value)||row?.actions?.download_reason||''}
function canDownload(row){return !localDownloadReason(currentUser.value)&&canDownloadOutput(row,downloadFor(row))}
async function refreshDownloadFacts(){try{const data=await transferClient.listTasks();const tasks=(Array.isArray(data)?data:data.items||[]).filter(task=>task.asset_type==='composite_output');const names=[...new Set(tasks.map(task=>downloadedFileName(tasks,task.asset_id)).filter(Boolean))];const files=await savedFileStates(names);downloadTasks.value=tasks;localFiles.value=files;downloadKnown.value=true}catch{downloadKnown.value=false}}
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
  const params={page:pagination.value.current,page_size:pagination.value.pageSize,search:filters.value.search.trim(),platform:filters.value.platform,video_status:filters.value.video_status,...createdRangeParams(filters.value.created_range)}
  if(filters.value.category_id)params.category_id=filters.value.category_id
  if(isAdmin.value&&filters.value.team_id)params.team_id=Number(filters.value.team_id)
  const namedOperator=operatorIdFromOption(filters.value.operator)
  if((isAdmin.value||isSenior.value)&&namedOperator)params.operator_id=namedOperator
  if(applyFilters||!requestedScope.value){requestedScope.value={...params};delete requestedScope.value.page;delete requestedScope.value.page_size}
  for(const key of Object.keys(params))if(!['page','page_size'].includes(key))delete params[key]
  Object.assign(params,requestedScope.value)
  const data=await(activeView.value==='batches'?client.listComposeOutputMaterials(params):client.listComposeOutputs(params))
  if(sequence!==loadSequence)return
  appliedScope.value={...params};delete appliedScope.value.page;delete appliedScope.value.page_size
  rows.value=data.items||[];total.value=data.total||0
  if(activeView.value==='outputs')for(const row of rows.value)knownRows.value[row.id]=row
 }catch(e){if(!quiet&&sequence===loadSequence)error.value=e?.message||'读取成片失败'}finally{if(!quiet&&sequence===loadSequence)loading.value=false}
}
function query(){selectedRowKeys.value=[];load({resetPage:true,applyFilters:true})}
function reset(){filters.value={search:'',team_id:'',category_id:'',operator:'',platform:'',video_status:'',created_range:[]};query()}
function switchView(value){activeView.value=value;load()}
function paginate(data){pagination.value.current=data.current;pagination.value.pageSize=data.pageSize;load()}
useAutoRefresh(() => load({ quiet: true }), { shouldSkip: () =>detailVisible.value||materialGroupVisible.value||materialDrawer.value.visible||strategyDrawer.value.visible||createVisible.value||related.value.visible||selectedRowKeys.value.length>0||batchDownloading.value||downloadingID.value!==null})
function openMaterialGroup(row){materialGroup.value=row;materialGroupVisible.value=true}
async function openMaterial(id){materialDrawer.value={visible:true,row:null,loading:true};try{materialDrawer.value.row=await materialsClient.get(id)}catch(e){feedback.toast.error(e?.message||'读取素材失败');materialDrawer.value.visible=false}finally{materialDrawer.value.loading=false}}
async function openStrategy(id){strategyDrawer.value={visible:true,row:null,loading:true};try{[strategyDrawer.value.row,templates.value]=await Promise.all([client.getStrategy(id),client.listTemplates()])}catch(e){feedback.toast.error(e?.message||'读取策略失败');strategyDrawer.value.visible=false}finally{strategyDrawer.value.loading=false}}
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
   previewUrl.value=publicObjectReadUrl(link?.url)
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
onMounted(async()=>{try{const [me,teamRows,categoryRows,enabledRows]=await Promise.all([sessionClient.me(),client.listTeams(),client.listCategories({scope:'all'}),client.listCategories({scope:'all',enabled:true})]);currentUser.value=me;teams.value=teamRows||[];categories.value=categoryRows||[];enabledCategories.value=enabledRows||[];loadOperators().catch(()=>{})}catch(e){error.value=e?.message||'读取筛选项失败'}await Promise.all([load(),refreshDownloadFacts()]);downloadPoller=setInterval(()=>{if(downloadTasks.value.some(row=>['pending','running'].includes(row.status)))refreshDownloadFacts()},5000);const id=String(route.query.output_id||'');if(/^\d+$/.test(id))openDetail({ id: Number(id) })})
onUnmounted(()=>{loadSequence++;detailSequence++;if(downloadPoller)clearInterval(downloadPoller)})
</script>
<template>
 <t-loading :loading="loading" :show-overlay="true"><div class="wt-resource-page resource-visual-approved resource-list-page production-page my-outputs-page">
  <ResourcePageHeader title="成片管理" description="按素材查看产出，或选择成片下载。" />
  <FeedbackAlert v-if="error" theme="error" :message="error" closable @close="error=''" />
  <ResourceCard class="resource-list-panel my-outputs-card">
   <t-tabs :value="activeView" @change="switchView"><t-tab-panel value="batches" label="成片批次" /><t-tab-panel value="outputs" label="成片列表" /></t-tabs>
   <ResourceFilterBar>
    <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">综合搜索</span><t-input v-model="filters.search" clearable placeholder="名称、素材 ID、批次 ID" @enter="query" /></label>
    <label v-if="isAdmin" class="wt-filter-field"><span class="wt-filter-field__label">运营团队</span><BusinessSelect kind="team" filter v-model="filters.team_id" clearable @change="onTeamFilterChange"><t-option v-for="team in teams" :key="team.id" :value="team.id" :label="team.name" /></BusinessSelect></label>
    <label class="wt-filter-field"><span class="wt-filter-field__label">类目</span><BusinessSelect kind="category" filter v-model="filters.category_id" :options="categoryFilterOptions" clearable /></label>
    <label v-if="canFilterOperators" class="wt-filter-field"><span class="wt-filter-field__label">负责人</span><BusinessSelect kind="member" filter v-model="filters.operator" :options="operatorFilterOptions" :loading="operatorsLoading" :disabled="operatorsLoading||(isAdmin&&!filters.team_id)" clearable /></label>
<label class="wt-filter-field"><span class="wt-filter-field__label">适用平台</span><t-select v-model="filters.platform" :options="OUTPUT_PLATFORMS" placeholder="全部" clearable /></label>
<label class="wt-filter-field"><span class="wt-filter-field__label">视频状态</span><t-select v-model="filters.video_status" :options="videoOptions" placeholder="全部" clearable /></label>
<label class="wt-filter-field compose-date-filter"><span class="wt-filter-field__label">生成时间</span><ResourceDateRange v-model="filters.created_range" value-type="YYYY-MM-DD" clearable /></label>









   <div class="wt-filter-actions"><t-button theme="primary" @click="query">查询</t-button><t-button variant="outline" class="wt-secondary-button" @click="reset">重置</t-button></div>
</ResourceFilterBar>
   <FeedbackAlert v-if="batchResult" theme="info" :message="batchResult" closable @close="batchResult=''" />
   <ResourceSelectionToolbar v-if="activeView==='outputs'" :count="selectedRowKeys.length" unit="个成片" @clear="selectedRowKeys=[]"><t-button variant="outline" :loading="batchDownloading" :disabled="!selectedRows.some(canDownload)" :title="localDownloadReason(currentUser)" @click="batchDownload(selectedRows)">下载（{{ selectedRowKeys.length }}）</t-button><span v-if="canPublish" :title="publishingReason"><t-button variant="outline" :disabled="!!publishingReason" @click="goPublish(selectedRows)">去发布</t-button></span></ResourceSelectionToolbar>
   <template v-if="activeView==='batches'"><div class="table-scroll-wrap resource-data-table"><t-table class="wt-resource-table" :data="rows" :columns="columns" row-key="material_id" :scroll="tableScroll" size="small" hover empty="暂无成片"><template #material="{row}"><div class="output-related"><strong :title="row.material_title">{{ row.material_title||'—' }}</strong><span>{{ row.author_name||'—' }}</span></div></template><template #category="{row}">{{ categoryName(row.category_id) }}</template><template #strategies="{row}"><div class="output-related"><span v-for="strategy in (row.strategies||[]).slice(0,2)" :key="strategy.id" :title="strategy.name">{{ strategy.name||'—' }}</span><t-tooltip v-if="row.strategies?.length>2" :content="row.strategies.map(item=>item.name).join('、')"><span>共 {{ row.strategies.length }} 个策略</span></t-tooltip></div></template><template #latest_created_at="{row}">{{ formatDateTime(row.latest_created_at) }}</template><template #op="{row}"><ResourceRowActions><t-button size="small" variant="text" @click="openMaterialGroup(row)">详情</t-button></ResourceRowActions></template></t-table></div></template>
   <ComposeOutputTable :embedded="false" v-else :rows="rows" v-model:selected-keys="selectedRowKeys" :video-state="videoFor" :can-download="canDownload" :download-reason="downloadReason" :downloading-id="downloadingID" :category-name="categoryName" @detail="openDetail" @download="download" @remake="remake" @material="openMaterial" />
   <div class="pagination-bar"><t-pagination :show-jumper="false" :current="pagination.current" :page-size="pagination.pageSize" :total="total" :page-size-options="[10,20,50]" @change="paginate" /></div>
  </ResourceCard>
  <ComposeOutputMaterialDetail v-model:visible="materialGroupVisible" :material="materialGroup" :scope="appliedScope" :video-state="row=>outputVideoState(row)" :can-download="canDownload" :download-reason="downloadReason" :category-name="categoryName" :downloading-id="downloadingID" :busy="batchDownloading" :can-publish="canPublish" :publication-reason="publicationReason" :result="batchResult" @detail="openDetail" @download="download" @downloads="batchDownload" @publish="goPublish" @remake="remake" @batch="openBatch" />
  <ResourceOverlay v-model:visible="detailVisible" kind="drawer" title="成片详情" :width="800" :footer="false"><t-loading :loading="detailLoading"><ComposeOutputDetail v-if="detail" :detail="detail" :preview-url="previewUrl" :preview-loading="previewLoading" :download-state="downloadFor(detail.output)" management linkable @retry-preview="retryPreview" @open-file="openLocalFile" @open-material="openMaterial" @open-strategy="openStrategy" @open-task="openTask" @open-batch="openBatch" /></t-loading></ResourceOverlay>
  <ComposeTaskCreateDialog v-model:visible="createVisible" :source-output="createSource" @created="onCreated" />
  <ComposeRelatedDetail v-model:visible="related.visible" :kind="related.kind" :entity-id="related.id" :can-retry="isAdmin||isSenior" />
  <MaterialDetailDrawer :visible="materialDrawer.visible" :material="materialDrawer.row" :loading="materialDrawer.loading" :categories="categories" mode="readonly" :show-page-link="false" @update:visible="materialDrawer.visible=$event" />
  <ResourceOverlay :visible="strategyDrawer.visible" title="策略详情" kind="drawer" :width="960" :footer="false"  @update:visible="strategyDrawer.visible=$event"><t-loading :loading="strategyDrawer.loading"><ComposeStrategySummary v-if="strategyDrawer.row" :strategy="strategyDrawer.row" :templates="templates" :team="teamName(strategyDrawer.row.team_id)" :category="categoryName(strategyDrawer.row.category_id)" /></t-loading></ResourceOverlay>
 </div></t-loading>
</template>
<style scoped>
.compose-date-filter :deep(.t-date-range-picker){width:100%;min-width:0;}.output-filter-hint{font-size:12px;line-height:1.6;color:var(--wt-text-tertiary);}.wt-advanced-filters>.output-filter-hint{flex-basis:100%;margin:0;}.output-related{display:flex;flex-direction:column;gap:4px;min-width:0;}.output-related strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:400;}.output-related span{font-size:12px;color:var(--wt-text-secondary);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;}
</style>
