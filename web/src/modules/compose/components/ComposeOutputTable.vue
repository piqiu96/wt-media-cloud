<script setup>
import ResourceId from '../../../shared/ui/resource/ResourceId.vue'
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue'
import {aspectLabel} from '../../../shared/utils/mediaAspect.js'
import {formatDurationMs} from '../../../shared/utils/units.js'
import { computed,onMounted,onUnmounted,ref } from 'vue'
import ResourceRowActions from '../../../shared/ui/resource/ResourceRowActions.vue'
import ResourceStatusBadge from '../../../shared/ui/resource/ResourceStatusBadge.vue'
import { opColumnWidth } from '../../../shared/ui/resource/opColumnWidth.js'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { platformText } from '../strategySettings.js'
import { outputTitle, publicationLabel } from '../outputManagement.js'
const props=defineProps({ embedded: { type: Boolean, default: true },rows:{type:Array,default:()=>[]},selectedKeys:{type:Array,default:()=>[]},admin:Boolean,teamName:Function,videoState:{type:Function,required:true},canDownload:{type:Function,required:true},downloadReason:{type:Function,default:()=>''},downloadingId:Number,categoryName:{type:Function,default:()=> '—'}})
// Extra viewport space belongs to the name column; checkbox and actions keep their measured widths.
const tableRoot=ref(null),availableWidth=ref(0)
let resizeObserver
onMounted(()=>{const element=tableRoot.value;if(!element)return;availableWidth.value=element.clientWidth;if(typeof ResizeObserver!=='undefined'){resizeObserver=new ResizeObserver(()=>{availableWidth.value=element.clientWidth});resizeObserver.observe(element)}})
onUnmounted(()=>resizeObserver?.disconnect())
const emit=defineEmits(['update:selectedKeys','detail','download','remake','publish','preview'])
const columns = computed(() => [
  { colKey:'row-select',type:'multiple', fixed: 'left',width:44,checkProps:({row})=>({disabled:props.admin&&!props.canDownload(row),title:props.downloadReason(row)}) },
  { colKey:'id',title:'成片 ID',width:104 },
  { colKey:'output',title:'成片',width:320 },
  { colKey:'publication',title:'发布情况',width:184 },
  { colKey:'video',title:'下载状态',width:124 },
  { colKey:'category',title:'类目',width:108 },
  ...(props.admin?[{colKey:'team',title:'团队',width:120}]:[]),
  { colKey:'operator',title:'负责人',width:112 },
  { colKey:'created_at',title:'生成时间',width:144 },
  { colKey:'op',title:'操作',width:opColumnWidth(props.admin?['详情','重新下载']:['去发布','详情','重新下载','再次制作'],{loading:true,variant:'text',primary:!props.admin}),fixed:'right' },
].map((col,index,all)=>col.colKey==='output'?{...col,width:Math.max(col.width,availableWidth.value-all.reduce((sum,item)=>sum+(item.colKey==='output'?0:item.width),0))}:col))
const tableScroll = computed(()=>({x:`${columns.value.reduce((sum,col)=>sum+(col.width||0),0)}px`}))
</script>
<template>
 <div ref="tableRoot" class="table-scroll-wrap resource-data-table" :class="{ 'resource-embedded-table is-summary': embedded }"><t-table class="wt-resource-table" :data="rows" :columns="columns" row-key="id" :selected-row-keys="selectedKeys" reserve-selected-row-on-paginate :scroll="tableScroll" hover size="small" empty="暂无成片" @select-change="emit('update:selectedKeys',$event)">
  <template #id="{row}"><ResourceId :value="row.id" /></template>
  <template #output="{row}"><div class="output-table__related">
    <img v-if="row.thumbnail" class="output-table__thumb" :src="row.thumbnail.thumbnail_url || row.thumbnail.resource_path" width="72" height="42" alt="" @click="emit('preview',row.id)" />
    <div class="output-table__meta">
      <ResourceNameLink behavior="preview" :title="outputTitle(row)" @click="emit('preview',row.id)">{{outputTitle(row)}}</ResourceNameLink>
      <div class="output-table__specs">
        <span v-if="row.aspect">{{aspectLabel(row.aspect)}}</span>
        <span v-if="row.media?.duration_ms">{{formatDurationMs(row.media?.duration_ms)}}</span>
        <span v-if="row.media?.width && row.media?.height">{{row.media?.width}}×{{row.media?.height}}</span>
      </div>
    </div>
  </div></template>
  <template #category="{row}">{{ categoryName(row.category_id) }}</template>
  <template #operator="{row}"><span class="output-table__operator" :title="row.operator_name || '历史负责人无法可靠确定'">{{ row.operator_name || '—' }}</span></template>
  <template #publication="{row}"><div class="output-table__tags"><t-tag v-for="platform in row.platforms" :key="platform" variant="light">{{platformText([platform])}} {{publicationLabel(row.platform_statuses?.[platform])}}</t-tag></div></template>
  <template #team="{row}">{{teamName(row.team_id)}}</template>
  <template #created_at="{row}"><time>{{formatDateTime(row.created_at)}}</time></template>
  <template #video="{row}"><span :title="videoState(row).reason"><ResourceStatusBadge :label="videoState(row).label" :tone="videoState(row).tone" /></span></template>
  <template #op="{row}"><ResourceRowActions>
    <t-button v-if="!admin" class="is-primary" size="small" variant="text" @click="emit('publish',row)">去发布</t-button>
    <t-button size="small" variant="text" @click="emit('detail',row)">详情</t-button>
    <t-button v-if="['failed','not_downloaded'].includes(videoState(row).key)" :disabled="!canDownload(row)" :title="downloadReason(row)" size="small" variant="text" :loading="downloadingId===row.id" @click="emit('download',row)">{{videoState(row).key==='failed'?'重新下载':'下载'}}</t-button>
    <t-button v-if="!admin && row.actions?.remake" size="small" variant="text" @click="emit('remake',row)">再次制作</t-button>
  </ResourceRowActions></template>
 </t-table></div>
</template>
<style scoped>
.output-table__operator {display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;}
.output-table__related {display:flex;align-items:center;gap:12px;min-width:0;}
.output-table__thumb {width:72px;height:42px;flex:none;border-radius:6px;object-fit:cover;border:1px solid var(--wt-border);background:var(--wt-color-bg-subtle);cursor:pointer;}
.output-table__meta {display:flex;flex-direction:column;align-items:flex-start;gap:4px;min-width:0;flex:1;}
.output-table__specs {display:inline-flex;align-items:center;gap:8px;font-size:12px;line-height:18px;color:var(--wt-text-tertiary);font-variant-numeric:tabular-nums;}
.output-table__tags {display:inline-flex;flex-wrap:wrap;gap:6px;}
</style>
