/* 独立场景装配：示例状态仅留在内存，切换场景恢复初始样本。 */
contents.push(...contents.slice(0,2).map((c,i)=>({...c,id:8301+i,team:'游戏运营二组',status:'pending',material:null})));
Object.assign(strategies.find(strategy=>strategy.id===3107),{
 name:'三角洲行动 · 小队撤离复盘',category:'三角洲行动',platform:'抖音',keywords:'',
 goal:'想找　从交火到撤离的完整实战片段\n优先　小队协作、路线清晰，能看出关键决策\n排除　纯击杀混剪、搬运合集\n目标数量　新增入池 30 条'
});
const miningInitial=JSON.parse(JSON.stringify({contents,strategies,tasks}));
let miningSceneId='P01';
function clearLayers(){document.querySelectorAll('dialog').forEach(d=>{d.close();d.remove()});window.PrototypeControls?.dismiss()}
function resetMining(){closeDiscoveryPage();clearLayers();contents=JSON.parse(JSON.stringify(miningInitial.contents));strategies=JSON.parse(JSON.stringify(miningInitial.strategies));tasks=JSON.parse(JSON.stringify(miningInitial.tasks));Object.keys(demoFlags).forEach(k=>delete demoFlags[k]);Object.keys(viewStates).forEach(k=>delete viewStates[k]);selection.clear();sortState={key:'day',direction:'desc'};filters={};displayFields=new Set(['category','metrics','source','status','published']);role='senior';scene='normal';routeStrategy=null;pageSize=20;currentPage=1;importedCandidates.clear();contents[4].noCover=true;}
function setReviewPage(target){page=target;history.replaceState(null,'',`?scene=${miningSceneId}#${target}`);render();$('.ex-sidebar-foot').innerHTML=role==='admin'?'跨团队管理<br><small>管理员工作空间</small>':'<span class="team-dot"></span>游戏运营一组<br><small>内容运营工作空间</small>';}
function discoverySample() {
 const view = discover('keyword','replace');
 const category = $('#import-category',view);
 category.value = '王者荣耀';
 category.dispatchEvent(new Event('change',{bubbles:true}));
 $('[data-action="edit-goal"]',view).click();
 $('#discovery-prompt',view).value = '寻找王者荣耀排位中的逆风翻盘和团战配合片段，优先保留完整对局过程，排除英雄混剪。';
 $('[data-action="edit-goal"]',view).click();
 $('#discover-query',view).value = '王者荣耀 上分, 王者荣耀 逆风翻盘';
 $('[data-action="add-word"]',view).click();
 $('[data-action="search-word"]',view).click();
 $('[data-action="recommend"]',view).click();
 return view;
}
function selectScene(id){if(!window.MINING_SCENARIOS.some(s=>s.id===id))return;miningSceneId=id;resetMining();const target=id.startsWith('S')?'strategies':id.startsWith('T')?'tasks':'pool';setReviewPage(target);
 switch(id){
 case 'P02':filters={category:['王者荣耀'],source:'strategy'};render();$('#filters .ex-filter-advanced').open=true;break;
 case 'P03':selection=new Set([8201,8203,8205]);drawTable();break;
 case 'P04':discover('id','replace');break;
 case 'P05':discover('keyword','replace');break;
 case 'P06':{
   const view=discoverySample();
   $('[data-action="recommend"]',view).click();
   view.querySelectorAll('[data-pick]')[0].click();
   view.querySelectorAll('[data-pick]')[2].click();break;
 }
 case 'P07':{
   demoFlags.queryPartial=true;
   const view=discover('id','replace');
   $('#id-discover-query',view).value=`${linkSampleBase}\n${directSampleURL}`;
   $('[data-action="direct-search"]',view).click();break;
 }
 case 'P08':{
   const view=discoverySample();
   view.querySelectorAll('[data-pick]')[0].click();
   view.querySelectorAll('[data-pick]')[1].click();
   $('[data-action="import-selected"]',view).click();break;
 }
 case 'P09':contentDetail(8203);break;
 case 'P10':{
   const view=discoverySample();
   $('[data-suggestion]',view).click();$('[data-action="accept-words"]',view).click();
   $('#refinement',view).value='双排配合';$('[data-action="recommend"]',view).click();break;
 }
 case 'P11':{
   const view=discoverySample();
   $('[data-pick]',view).click();
   view.querySelectorAll('[data-action="search-word"]')[1].click();
   $('[data-pick]',view).click();break;
 }
 case 'P12':demoFlags.actionFailure=true;contents[0].lastError='素材创建失败，请稍后重试';contentDetail(8201);break;
 case 'P13':sourceDetail(8203);break;
 case 'P14':batch('material',[8201,8202,8203]);controlledBatch().finish(true);break;
 case 'P15':contents[1].lastError='素材创建失败，请稍后重试';render();break;
 case 'P16':scene='empty';render();break;
 case 'S02':filters={category:['原神']};render();break;
 case 'S03':editor();break;
 case 'S04':editor(3101);break;
 case 'S05':editor(3108);break;
 case 'S06':strategies[0].rules=[{action:'filter',logic:'all',conditions:[{field:'published_at',op:'lt',value:'2026-11-01T00:00'}]},{action:'match',logic:'any',conditions:[{field:'like_count',op:'gte',value:5000},{field:'favorite_count',op:'gte',value:500}]}];editor(3101);break;
 case 'S07':{demoFlags.saveFailure=true;editor(3101);const d=[...document.querySelectorAll('dialog[open]')].at(-1);$('#strategy-name',d).value+=' · 调整';d.dataset.dirty='true';$('#strategy-error',d).textContent='策略尚未保存，请稍后重试。填写的资料与规则已保留。';break}
 case 'S08':strategyDetail(3102);break;
 case 'S09':strategyDetail(3107);break;
 case 'S10':document.querySelector('[data-menu-trigger]')?.click();break;
 case 'T02':taskDetail(9202);break;
 case 'T03':Object.assign(tasks[5],{found:20,added:0,auto:0,pending:0,failed:0});taskDetail(9206);break;
 case 'T04':taskDetail(9203);break;
 case 'T05':taskDetail(9204);break;
 case 'T06':strategies[0].keywords='王者荣耀 新版本 热点';strategies[0].schedule='每 120 分钟';taskDetail(9201,'snapshot');break;
 case 'T07':demoFlags.snapshotMissing=true;taskDetail(9201,'snapshot');break;
 case 'T08':role='operator';render();break;
 case 'G02':role='admin';filters={team:'游戏运营二组'};render();break;
 case 'G03':contents[0].title='王者荣耀新赛季上分完整复盘：从开局资源判断到逆风团战选择，三个关键细节帮助你稳定建立优势';contents[0].noCover=true;render();break;
 case 'G04':render();$('#notice').innerHTML='<div class="ex-notice warning">自动更新暂未完成，当前仍显示上次读取的数据。已保留筛选与页码。</div>';break;
 }
 if(['S04','S05','S06'].includes(id)){const d=[...document.querySelectorAll('dialog[open]')].at(-1),body=$('.ex-overlay-body',d),target=d.querySelectorAll('.ex-section')[id==='S04'?2:3];if(target)body.scrollTop+=target.getBoundingClientRect().top-body.getBoundingClientRect().top-18;}
 const roleSelect=$('#role');roleSelect.value=role;$('#scene').value=scene;
 // Keep page height separate from overlay scroll height.
 requestAnimationFrame(()=>parent.postMessage({kind:'mining-height',height:document.querySelector('.ex-shell').scrollHeight},'*'));
}
function sceneControl(action){
 if(action==='action-success'){demoFlags.actionFailure=false;message('演示控制：下一次转素材将返回成功结果');return}
 if(action==='save-failure'||action==='save-success'){demoFlags.saveFailure=action==='save-failure';if(!demoFlags.saveFailure){const error=$('#strategy-error');if(error)error.textContent=''}return}
 if(action==='retry-failure'||action==='retry-success'){demoFlags.retryFailure=action==='retry-failure';return}
 if(action==='snapshot-retry'){$('[data-action="snapshot-retry"]')?.click();return}
 if(action==='query-retry'){$('[data-action="query-retry"]')?.click();return}
 if(action.startsWith('schedule-')){
   const d=document.querySelector('.strategy-editor[open]'),mode=action.slice(9);
   if(!d)return;
   $(`[name="schedule-trigger"][value="${mode==='manual'?'manual':'scheduled'}"]`,d).click();
   if(mode!=='manual'){$('#schedule-mode',d).value=mode;$('#schedule-mode',d).dispatchEvent(new Event('change',{bubbles:true}))}
   return;
 }
 if(action.startsWith('role-')){clearLayers();role=action.slice(5);filters={};selection.clear();render();return}
 if(action==='batch-processing'){clearLayers();contents[0].status='pending';contents[1].status='pending';batch('material',[8201,8202,8203]);beginBatch(controlledBatch());return}
 if(action==='batch-success'||action==='batch-partial'){const d=controlledBatch();if(d)d.finish(action==='batch-partial');return}
 if(action==='empty'||action==='no-match'||action==='load-error'){clearLayers();scene=action==='empty'?'empty':action==='load-error'?'error':'normal';filters=action==='no-match'?{search:'不存在的内容'}:{};render();return}
 if(action==='task-pending'||action==='task-running'){clearLayers();const t=tasks[1];t.status=action==='task-pending'?'pending':'running';taskDetail(t.id);return}
 if(action==='task-failed'||action==='task-partial'){clearLayers();taskDetail(action==='task-failed'?9204:9203);return}
 if(action==='import-failure'){
   const view=discoveryView?.root;
   if(!view)return;
   const available=[...view.querySelectorAll('[data-pick]')].slice(0,2);
   if(!available.length)return;
   $('[data-action="clear-selection"]',view).click();
   available.forEach(input=>input.click());
   demoFlags.importFailure=true;$('[data-action="import-selected"]',view).click();return;
 }
 if(action==='refresh-success'){$('#notice').innerHTML='';message('列表已恢复读取，筛选与页码保持不变');return}
}
window.addEventListener('message',e=>{if(e.source!==parent||e.data?.kind!=='mining-review')return;if(e.data.action==='scene')selectScene(e.data.id);if(e.data.action==='control')sceneControl(e.data.control)});
const listScenes = {pool:'P01',strategies:'S01',tasks:'T01'};
window.addEventListener('message',event=>{
 const command=event.data;
 if(event.origin!==location.origin || event.source!==parent || command?.kind!=='mining-review' || command.action!=='list')return;
 const target=Object.keys(listScenes).find(key=>listScenes[key]===command.id);
 if(!target)return;
 const busy=document.querySelector('dialog[open][data-processing="true"]');
 const dirty=document.querySelector('dialog[open][data-dirty="true"]');
 if(busy || (dirty && !window.confirm('放弃未保存的修改并切换页面？'))){
   parent.postMessage({kind:'mining-list',scene:command.previous},location.origin);
   return;
 }
 clearLayers();
 history.replaceState(null,'',`?scene=${command.id}#${target}`);
 setPage();
 miningSceneId=command.id;
 parent.postMessage({kind:'mining-list',scene:command.id},location.origin);
});
document.addEventListener('mining-list-change',()=>{
 const section=miningSceneId.startsWith('S')?'strategies':miningSceneId.startsWith('T')?'tasks':'pool';
 if(section===page)return;
 miningSceneId=listScenes[page];
 parent.postMessage({kind:'mining-list',scene:miningSceneId},location.origin);
});
const initialHash=location.hash;
selectScene(new URLSearchParams(location.search).get('scene')||'P01');
if(initialHash && initialHash!==location.hash){history.replaceState(null,'',initialHash);setPage()}
parent.postMessage({kind:'mining-ready'},'*');
