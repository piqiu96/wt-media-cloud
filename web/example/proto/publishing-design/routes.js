import { sceneBooks, miningPages, miningPageForScene } from './scene-books.js';
export const operationsBase = '/example/operations';
export const navigationGroups = [
  {id:'discovery',label:'内容挖掘',icon:'browse',pages:miningPages},
  {id:'production',label:'内容生产',icon:'browse-gallery',pages:[['materials','素材库','image'],['mine','我的素材','folder'],['strategies','合成策略','settings'],['production-tasks','合成任务','video'],['outputs','成片管理','video']].map(([id,label,icon])=>({id,label,icon}))},
  {id:'publishing',label:'发布管理',icon:'send',pages:[['tasks','发布任务','send'],['batches','发布批次','list'],['plans','发布计划','calendar']].map(([id,label,icon])=>({id,label,icon}))},
  {id:'work-management',label:'作品管理',icon:'video',pages:[{id:'works',label:'作品列表',icon:'video'},{id:'replications',label:'复刻任务',icon:'list'}]},
  {id:'interaction',label:'互动管理',icon:'chat',pages:[{id:'interaction-tasks',label:'互动任务',icon:'send'},{id:'comments',label:'评论管理',icon:'list'}]},
  {id:'operation-tools',label:'运营工具',icon:'tools',pages:[['images','图片库','image'],['templates','封面模板','template']].map(([id,label,icon])=>({id,label,icon}))},
  {id:'operation-resources',label:'运营资源',icon:'folder',pages:sceneBooks.filter(book=>!book.scene)},
];
const paths={materials:'production/materials',mine:'production/mine',strategies:'production/strategies','production-tasks':'production/tasks',outputs:'production/outputs',tasks:'publishing/tasks',batches:'publishing/batches',plans:'publishing/plans',images:'tools/images',templates:'tools/templates',personal:'account/profile',settings:'desktop/settings',works:'works/list',replications:'works/replications','interaction-tasks':'interaction/tasks',comments:'interaction/comments'};
export const productionPages=['materials','mine','strategies','production-tasks','outputs'];
for (const book of sceneBooks) paths[book.id] = book.path;
const detailPages = new Set(['tasks', 'plans', 'batches', 'templates', 'replications', 'interaction-tasks']);
function operationPath(page='materials',{taskId,batchId,templateId,pending=false,planId,editor=false,replicationId,interactionTaskId}={}) {
  const path=operationsBase+'/'+(paths[page]||paths.materials);
  if(page==='replications' && replicationId) return path+'/'+encodeURIComponent(replicationId);
  if(page==='interaction-tasks' && interactionTaskId) return path+'/'+encodeURIComponent(interactionTaskId);
  if(page==='batches'&&batchId)return path+'/'+encodeURIComponent(batchId)+(pending?'?pending=1':'');
  if(page==='templates'&&templateId)return path+'/'+encodeURIComponent(templateId)+'/edit';
  return taskId&&page==='tasks'?path+'/'+encodeURIComponent(taskId):page==='plans'?(editor?(planId?path+'/'+encodeURIComponent(planId)+'/edit':path+'/new'):planId?path+'/'+encodeURIComponent(planId):path):path;
}
export function operationURL(page='materials', options={}) {
 const path=operationPath(page,options),params=new URLSearchParams(path.split('?')[1]||'');
 if(options.fromPlan)params.set('fromPlan',options.fromPlan);
 for(const key of ['fromBatch','fromReplicationId','workId','accountId','replyStatus']) {
   if(options[key])params.set(key,options[key]);
 }
 return path.split('?')[0]+(params.size?'?'+params:'');
}
function positiveId(value) {
  const number = /^\d+$/.test(value) ? Number(value) : 0;
  return Number.isSafeInteger(number) && number > 0 ? number : null;
}
function matchOperationPage(url, validateDetail = false) {
  const path=url.pathname.replace(/\/$/,'');
  return Object.keys(paths).find(key => {
    const base = operationURL(key);
    if (path === base) return true;
    if (!detailPages.has(key) || !path.startsWith(base + '/')) return false;
    if (!validateDetail) return true;
    const detail = path.slice(base.length + 1);
    if (key === 'plans') return /^[^/]+(?:\/edit)?$/.test(detail);
    if (key === 'templates') return /^\d+\/edit$/.test(detail);
    return /^[^/]+$/.test(detail);
  });
}
export function isOperationRoute(url) {
  return Boolean(matchOperationPage(url, true));
}
export function readOperationRoute(url) {
  const path=url.pathname.replace(/\/$/,'');
  const page=matchOperationPage(url)||'materials';
  const tail=path.slice(operationURL(page).length+1);
  const detailId=positiveId(tail);
  return {page,miningScene:url.searchParams.get('scene'),replicationId:page==='replications'?detailId:null,interactionTaskId:page==='interaction-tasks'?detailId:null,
    invalidDetail:['replications','interaction-tasks'].includes(page)&&!!tail&&!detailId,
    workId:url.searchParams.get('workId'),accountId:url.searchParams.get('accountId'),replyStatus:url.searchParams.get('replyStatus'),fromReplicationId:positiveId(url.searchParams.get('fromReplicationId')),batchId:page==='batches'&&tail?(Number(tail)||decodeURIComponent(tail)):null,templateId:page==='templates'?Number(tail.split('/')[0])||null:null,taskId:page==='tasks'&&/^\d+$/.test(tail)?Number(tail):null,planId:page==='plans'&&tail&&tail!=='new'?decodeURIComponent(tail.split('/')[0]):null,editor:page==='plans'&&(tail==='new'||tail.endsWith('/edit'))};
}
export function legacyOperationURL(url) {
  if (url.pathname.replace(/\/$/, '') === operationsBase + '/review/content-mining') {
    return operationURL(miningPageForScene(url.searchParams.get('scene')).id) + url.search + url.hash;
  }
  return null;
}
export function preservePlanReview(next, current = new URL(location.href)) {
 if(current.searchParams.get('review')!=='chg109')return;
 for(const key of ['review','role','samples']){
  const value=current.searchParams.get(key);
  if(value!==null)next.searchParams.set(key,value);
 }
}
export function updateOperationURL(page,options={},replace=false) {
  const current=new URL(location.href);
 if(page==='batches'&&options.batchId&&!options.fromPlan&&current.searchParams.get('fromPlan'))options={...options,fromPlan:current.searchParams.get('fromPlan')};
 const next = new URL(operationURL(page,options), current.origin);
 preservePlanReview(next,current);
 const review = current.searchParams.get('review');
 if ((review === 'chg107' && page === 'batches') || (review === 'chg108' && ['batches', 'tasks'].includes(page))) {
   next.searchParams.set('review', review);
   const role = current.searchParams.get('role');
   if (role) next.searchParams.set('role', role);
 }
 const destination = next.pathname + next.search;
  if(location.pathname+location.search+location.hash!==destination)history[replace?'replaceState':'pushState'](null,'',destination);
}
