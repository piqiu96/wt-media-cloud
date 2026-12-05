/* 离线演示，无请求与持久化；不作为真实执行证据。 */
'use strict';
const demoFlags={};
let sortState={key:'day',direction:'desc'};

const $ = (s, root = document) => root.querySelector(s);
const esc = v => String(v ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const titles = ['这套连招，让你轻松打出满分操作','新赛季上分指南：三个细节决定胜负','原神新角色实测｜零命也能打出高额伤害','王者荣耀：逆风局如何找到翻盘机会？','一分钟看懂新版本地图改动与资源分配','和平精英｜从落地到决赛圈的实战思路','操作不够，意识来凑：辅助位的全局思路','新手也能学会的镜头运用和游戏剪辑技巧'];
const cats = ['王者荣耀','王者荣耀','原神','王者荣耀','原神','和平精英','王者荣耀','和平精英'];
let contents = titles.map((title,i)=>({id:8201+i,title,category:cats[i],author:['阿然游戏说','小七上分记','提瓦特观察员','峡谷阿北','米游研究所','落地有声','小林讲意识','游戏剪辑室'][i],status:['pending','pending','material_created','pending','ignored','pending','material_created','pending'][i],source:i%3 ? 'strategy':'search',strategy:3101+['王者荣耀','原神','和平精英'].indexOf(cats[i]),likes:[12580,8260,25600,3900,1850,6700,9400,2100][i],favorite:[1880,960,3200,420,210,830,1260,340][i],day:5-i%4,createdAt:32+i,team:'游戏运营一组',taskId:i%3?9201+['王者荣耀','原神','和平精英'].indexOf(cats[i]):null,material:i===2?6103:i===6?6107:null}));
let strategies = Array.from({length:8},(_,i)=>({id:3101+i,name:['王者高赞内容发现','原神新版本观察','和平精英实战精选','王者英雄教学','原神角色攻略','和平精英装备分析','王者赛事热点','游戏剪辑灵感'][i],category:['王者荣耀','原神','和平精英'][i%3],keywords:['王者荣耀 上分','原神 新版本','和平精英 实战'][i%3],schedule:i%3===0?'每天 09:00':i%3===1?'每 60 分钟':'手动执行',enabled:i!==3&&i!==7,rules:i===7?[]:[{action:'match',logic:'all',conditions:[{field:'like_count',op:'gte',value:5000},{field:'favorite_count',op:'gte',value:500}]}]}));
const taskStates=['success','running','partial_success','failed','pending','success','success','success'];
let tasks=taskStates.map((status,i)=>({id:9201+i,name:`${i===6?'关键词发现':i===7?'ID / 链接发现':strategies[i].name} · 11-05`,strategy:i>=6?null:3101+i,sourceKind:i===6?'keyword':i===7?'id':'strategy',trigger:i>=6||strategies[i].schedule==='手动执行'?'手动触发':'定时触发',strategyName:i>=6?(i===6?'关键词发现':'ID / 链接发现'):strategies[i].name,category:strategies[i].category,snapshot:{keywords:strategies[i].keywords,schedule:i>=6?'手动执行':strategies[i].schedule,rules:i>=6?[]:JSON.parse(JSON.stringify(strategies[i].rules))},status,found:status==='failed'?0:status==='pending'?0:20,added:status==='failed'||status==='pending'?0:16,auto:status==='failed'||status==='pending'||i>=6?0:6,pending:status==='failed'||status==='pending'?0:i>=6?16:10,failed:status==='failed'?2:status==='partial_success'?1:0}));
const viewStates={};
const pages={pool:['内容池','发现有价值的内容，选取作品转入团队素材库。'],strategies:['挖掘策略','设置挖掘对象、执行时间和转素材规则。'],tasks:['挖掘任务','追踪每次执行的结果，定位并处理失败项。']};
const labels={pending:'待处理',material_created:'已转素材',ignored:'已忽略',success:'成功',running:'执行中',partial_success:'部分成功',failed:'失败'};
let page='pool', role='senior', scene='normal', filters={}, selection=new Set(), routeStrategy=null, pageSize=20,currentPage=1;
const manage=()=>role!=='operator';
const button=(text,action,cls='',extra='')=>`<button type="button" class="ex-button ${cls}" data-action="${action}" ${extra}>${text}</button>`;
const textButton=(text,action,extra='')=>`<button type="button" class="ex-text-button" data-action="${action}" ${extra}>${text}</button>`;
const status=(key,task=false)=>{const name=task&&key==='pending'?'待执行':labels[key]||key;const tone=({pending:'warning',material_created:'success',ignored:'',success:'success',running:'info',partial_success:'warning',failed:'danger'})[key]||'';return `<span class="tag ${tone}">${name}</span>`};
const iconPaths={
 content:'<path d="M4 5h16v14H4zM8 9h8M8 13h5"/>',accounts:'<circle cx="9" cy="8" r="3"/><path d="M3 20v-3a6 6 0 0 1 12 0v3m1-15a3 3 0 0 1 0 6m2 3a5 5 0 0 1 3 5"/>',strategy:'<path d="m12 3 8 4.5v9L12 21l-8-4.5v-9L12 3Zm0 0v18M4 7.5l8 5 8-5"/>',clock:'<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',production:'<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m10 9 5 3-5 3V9Z"/>',sidebar:'<path d="M4 5h16v14H4zM9 5v14m4-8 3 3-3 3"/>',image:'<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="8" cy="9" r="1.5"/><path d="m3 17 5-4 4 3 4-6 5 5"/>',search:'<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 5 5"/>',columns:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M10 4v16m5-16v16"/>',arrow:'<path d="M5 12h14m-5-5 5 5-5 5"/>',external:'<path d="M14 3h7v7m0-7L10 14m0-10H4v16h16v-6"/>',up:'<path d="m6 14 6-6 6 6"/>',down:'<path d="m6 10 6 6 6-6"/>',trash:'<path d="M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7"/>',check:'<path d="m5 12 4 4L19 6"/>',info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v6m0-10v.1"/>',refresh:'<path d="M20 9a8 8 0 1 0 0 6m0-12v6h-6"/>'
};
function icon(name,size=18){return `<svg class="ui-icon" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${iconPaths[name]||iconPaths.content}</svg>`}
document.querySelectorAll('[data-icon]').forEach(el=>el.innerHTML=icon(el.dataset.icon));
function cover(i){const labels=['赛季前瞻','对局复盘','角色解析','实战技巧'];return `<span class="cover poster poster-${i%4}" role="img" aria-label="虚构内容示意封面"><span class="poster-line"></span><span class="poster-kicker">${['GAMEPLAY','NEW SEASON','CHARACTER','TACTICS'][i%4]}</span><strong>${labels[i%4].slice(0,2)}<br>${labels[i%4].slice(2)}</strong><em>00:${String(32+i*3).padStart(2,'0')}</em></span>`}
const poolFieldOptions=[['category','类目'],['metrics','互动表现'],['source','来源'],['status','处理状态'],['published','发布时间'],['author','作者（独立列）'],['platform','平台（独立列）'],['sourceType','来源方式（独立列）'],['created','入库时间']];
let displayFields=new Set(['category','metrics','source','status','published']);
function drawColumnSettings(){const el=$('#column-settings');el.innerHTML=`<div class="column-menu-title">展示列${textButton('恢复默认','reset-columns')}</div><p class="ex-help">内容、ID 和操作始终显示</p>${poolFieldOptions.map(([key,label])=>`<label><input type="checkbox" class="ex-check" data-column="${key}" ${displayFields.has(key)?'checked':''}>${label}</label>`).join('')}`}
function field(label,name,body,cls=''){return `<div class="ex-field ${cls}"><label for="${name}">${label}</label>${body}</div>`}
function input(label,name,placeholder='',value='',cls=''){return field(label,name,`<input id="${name}" name="${name}" placeholder="${placeholder}" value="${esc(value)}">`,cls)}
function select(label,name,options,value='',all=true){return field(label,name,`<select id="${name}" name="${name}" ${name==='strategy-category'||name==='import-category'?'required':''}>${all?`<option value="">${name==='strategy-category'||name==='import-category'?'请选择类目':'全部'}</option>`:''}${options.map(o=>{const [v,t]=Array.isArray(o)?o:[o,o];return `<option value="${v}" ${value===v?'selected':''}>${t}</option>`}).join('')}</select>`)}
function saveView(){viewStates[page]={filters:JSON.parse(JSON.stringify(filters)),selection:[...selection],routeStrategy,currentPage}}
function setPage(){
 const hash=location.hash.slice(1);
 if (hash === 'discover-keyword' || hash === 'discover-id') { discover(hash.slice(9),'none'); return; }
 if (discoveryView) {
   closeDiscoveryPage();
   if (hash === 'pool' && page === 'pool') {
     $('[data-action="discover-keyword"]')?.focus({preventScroll:true});
     return;
   }
 }
 saveView();page=pages[hash]?hash:'pool';const v=viewStates[page];filters=v?.filters||{};selection=new Set(v?.selection||[]);routeStrategy=v?.routeStrategy||null;currentPage=v?.currentPage||1;render()}
function render(){
 document.dispatchEvent(new Event('mining-list-change'));
 $('#title').textContent=$('#crumb').textContent=pages[page][0];$('#description').textContent=pages[page][1];
 document.querySelectorAll('[data-page]').forEach(a=>a.setAttribute('aria-current',a.dataset.page===page?'page':'false'));
 $('#identity').textContent=({senior:'高级运营 · 林然',operator:'普通运营 · 林然',admin:'管理员 · 林然'})[role];
 $('#page-actions').innerHTML=page==='pool'?button('发现内容','discover-keyword','primary'):page==='strategies'&&manage()?button('新增策略','create','primary'):'';
 $('#notice').innerHTML=scene==='error'?`<div class="ex-notice danger">列表加载失败，请检查后重试。${textButton('重新加载','reload')}</div>`:routeStrategy?`<div class="ex-notice info">当前查看策略 ${routeStrategy} 的执行记录。${textButton('清除来源筛选','clear-route')}</div>`:'';
 const base=input('综合搜索','search',page==='pool'?'标题 / 作者 / 内容 ID':page==='strategies'?'策略 ID / 策略名称':'任务 ID / 名称 / 来源策略',filters.search||'','ex-filter-search')+(role==='admin'?select('运营团队','team',['游戏运营一组','游戏运营二组'],filters.team):'')+categoryPicker()+(page==='pool'?select('处理状态','status',[['pending','待处理'],['material_created','已转素材'],['ignored','已忽略']],filters.status):page==='strategies'?select('状态','status',[['enabled','启用'],['disabled','停用']],filters.status):select('执行状态','status',[['pending','待执行'],['running','执行中'],['success','成功'],['failed','失败'],['partial_success','部分成功']],filters.status));
 $('#filters').innerHTML=base+'<div class="ex-actions"><button class="ex-button primary" type="submit">查询</button><button class="ex-button" type="reset">重置</button></div>'+`<details class="ex-filter-advanced"><summary>高级筛选<span class="ex-filter-applied">${advancedCount()?`（已生效 ${advancedCount()} 项）`:''}</span></summary><div class="ex-filter-extra">${page==='pool'?select('平台','platform',['抖音'],filters.platform)+select('来源方式','source',[['search','关键词发现'],['link','ID/链接发现'],['strategy','挖掘策略']],filters.source):''}${page==='pool'?field('发布时间','from',`<div class="date-range"><input type="date" id="from" name="from" value="${filters.from||''}" aria-label="发布时间起始"><span>至</span><input type="date" name="to" value="${filters.to||''}" aria-label="发布时间结束"></div>`,'ex-filter-range'):''}</div></details><p id="filter-error" class="field-error" hidden></p>`;
 if(page!=='pool')$('.ex-filter-advanced')?.remove();drawTable(); enhance(document);drawColumnSettings();
}
function advancedCount(){return ['platform','source'].filter(k=>filters[k]?.length).length+(filters.from||filters.to?1:0)}
function filtered(){return (scene==='empty'||scene==='error'?[]:page==='pool'?contents:page==='strategies'?strategies:tasks).filter(r=>{
 const st=page==='strategies'?(r.enabled?'enabled':'disabled'):r.status;
 const keyword=filters.search?.trim().toLowerCase();const category=r.category||strategies.find(s=>s.id===r.strategy)?.category;
 return (!keyword||`${r.id} ${r.title||r.name} ${r.author||''} ${page==='tasks'?strategies.find(s=>s.id===r.strategy)?.name||'':''}`.toLowerCase().includes(keyword))&&(!filters.status||filters.status===st)&&(!filters.team||(r.team||'游戏运营一组')===filters.team)&&(role==='admin'||(r.team||'游戏运营一组')==='游戏运营一组')&&(!filters.category?.length||filters.category.includes(category))&&(!filters.source||filters.source===r.source)&&(!filters.from||`2026-11-0${r.day||5}`>=filters.from)&&(!filters.to||`2026-11-0${r.day||5}`<=filters.to)&&(!routeStrategy||r.strategy===routeStrategy);
 }).sort((a,b)=>{const key=sortState.key;const av=key==='day'?a.day:key==='created'?a.createdAt:a[key],bv=key==='day'?b.day:key==='created'?b.createdAt:b[key];return (av>bv?1:av<bv?-1:0)*(sortState.direction==='asc'?1:-1)})}
const strategyMenuLayer=document.createElement('div');
$('#layers').append(strategyMenuLayer);
function drawTable(){
 const all=filtered(),rows=all.slice((currentPage-1)*pageSize,currentPage*pageSize);
 const applicable=state=>contents.filter(c=>selection.has(c.id)&&c.status===state).length;
 $('#selection').innerHTML=page==='pool'&&selection.size?`<div class="ex-selection"><strong>已选 ${selection.size} 项</strong>${button(`转素材 ${applicable('pending')}`,'batch-material','primary',applicable('pending')?'':'disabled')}${textButton(`忽略 ${applicable('pending')}`,'batch-ignore',applicable('pending')?'':'disabled')}${textButton(`恢复 ${applicable('ignored')}`,'batch-restore',applicable('ignored')?'':'disabled')}${textButton('取消选择','unselect')}</div>`:'';
 const poolColumns=[['check','<input type="checkbox" id="select-all" class="ex-check" aria-label="选择当前页全部内容">',40],['id','ID',64],['content','内容',300],['category','类目',90],['metrics','互动表现',190],['author','作者',120],['platform','平台',70],['sourceType','来源方式',110],['source','来源',156],['status','处理状态',104],['published','发布时间',128],['created','入库时间',128],['actions','操作',164]].filter(([key])=>['check','id','content','actions'].includes(key)||displayFields.has(key));
 const columns=page==='pool'?poolColumns:page==='strategies'?[['id','ID',68],['name','策略名称',186],['category','所属类目',96],['keywords','挖掘条件',148],['schedule','执行周期',124],['rules','转素材规则',196],['enabled','状态',80],['last','最近执行',124],['actions','操作',256]]:[['id','ID',68],['name','任务名称',208],['category','类目',96],['origin','任务来源',164],['trigger','触发方式',96],['stats','发现结果',240],['status','执行状态',106],['time','执行时间',124],['actions','操作',164]];
 const date=(day,time)=>`<span class="date-main">2026-11-${String(day).padStart(2,'0')}</span><small>${time}</small>`;
 const poolCell=(key,r)=>{
  switch(key){
   case 'check':return `<input type="checkbox" class="ex-check" data-check="${r.id}" aria-label="选择内容 ${r.id}" ${selection.has(r.id)?'checked':''}>`;
   case 'id':return `<span class="mono">${r.id}</span>`;
   case 'content':return `<div class="content-cell">${r.noCover?`<span class="cover no-cover">${icon('image',20)}<span>暂无封面</span></span>`:cover(r.id%8)}<div class="content-copy">${textButton(esc(r.title),'detail',`data-id="${r.id}" title="${esc(r.title)}"`)}<div class="content-meta">${!displayFields.has('platform')?'<span>抖音</span>':''}${!displayFields.has('author')?`<span>${esc(r.author)}</span>`:''}</div></div></div>`;
   case 'category':return r.category;
   case 'metrics':return `<div class="metrics-grid"><span><b>${(r.likes*8).toLocaleString()}</b><small>浏览</small></span><span><b>${r.likes.toLocaleString()}</b><small>点赞</small></span><span><b>${r.favorite.toLocaleString()}</b><small>收藏</small></span></div>`;
   case 'author':return esc(r.author);
   case 'platform':return '抖音';
   case 'sourceType':return r.source==='strategy'?'策略挖掘':r.source==='link'?'ID / 链接发现':'关键词发现';
   case 'source':return r.source==='strategy'?`<div class="relation-cell">${textButton(esc(strategies.find(s=>s.id===r.strategy)?.name||'来源策略不可用'),'source',`data-id="${r.id}"`)}${!displayFields.has('sourceType')?'<small>策略挖掘</small>':''}</div>`:`<span>${r.source==='link'?'ID / 链接发现':'关键词发现'}</span>${!displayFields.has('sourceType')?'<small>人工入池</small>':''}`;
   case 'status':return `${status(r.status)}${r.lastError?'<small class="row-error">转素材失败</small>':''}`;
   case 'published':return date(r.day,'08:32:16');
   case 'created':return date(5,`09:04:${String(r.createdAt??32).padStart(2,'0')}`);
   case 'actions':return `<div class="ex-row-actions row-actions">${r.status==='pending'?textButton('转素材','material',`data-id="${r.id}" data-primary`)+textButton('忽略','ignore',`data-id="${r.id}"`):r.status==='ignored'?textButton('恢复','restore',`data-id="${r.id}" data-primary`):''}${textButton('详情','detail',`data-id="${r.id}"`)}</div>`;
  }
 };
 const shortRules=s=>!s.rules.length?'<span>只入池</span><small>不自动转素材</small>':`<span class="rule-brief" title="${esc(ruleSummary(s.rules))}">${esc(s.rules[0].conditions.map(c=>`${({like_count:'点赞',favorite_count:'收藏',published_at:'发布'})[c.field]} ${({gte:'≥',lte:'≤',eq:'=',lt:'早于',recent_days:'近',recent_hours:'近'})[c.op]} ${Number.isFinite(Number(c.value))?Number(c.value).toLocaleString():c.value}`).join(s.rules[0].logic==='all'?' 且 ':' 或 '))}</span><small>${s.rules.length} 组规则 · ${s.rules[0].action==='filter'?'优先过滤':'命中转素材'}</small>`;
 const strategyCells=r=>[`<span class="mono">${r.id}</span>`,`<div class="entity-name">${textButton(esc(r.name),'strategy-detail',`data-id="${r.id}"`)}<small>${r.goal?'目标挖掘':'关键词策略'} · 抖音</small></div>`,r.category,`<span class="text-clamp">${esc(r.goal || r.keywords)}</span>`,r.schedule,shortRules(r),`<span class="config-status ${r.enabled?'is-enabled':''}">${r.enabled?'启用':'停用'}</span>`,tasks.some(task=>task.strategy===r.id&&task.status!=='pending')?date(5,'09:00:00'):'—',`<div class="ex-row-actions row-actions">${manage()?textButton('执行','run',`data-id="${r.id}" data-primary ${!r.enabled||tasks.some(t=>t.strategy===r.id&&['pending','running'].includes(t.status))?'disabled title="策略已停用或已有在途任务"':''}`):''}${textButton('详情','strategy-detail',`data-id="${r.id}"`)}${textButton('任务','strategy-tasks',`data-id="${r.id}"`)}${manage()?textButton('编辑','edit',`data-id="${r.id}"`)+strategyMenu(r):''}</div>`];
 const taskCells=r=>[`<span class="mono">${r.id}</span>`,`<div class="entity-name">${textButton(esc(r.name),'task-detail',`data-id="${r.id}"`)}<small>${r.parent?`重试自任务 ${r.parent}`:r.sourceKind==='strategy'?'策略挖掘':'人工发现'}</small></div>`,r.category||strategies.find(s=>s.id===r.strategy)?.category||'—',r.strategy?`<div class="relation-cell">${textButton(esc(strategies.find(s=>s.id===r.strategy)?.name||r.strategyName||'来源策略'),'strategy-detail',`data-id="${r.strategy}"`)}</div>`:r.strategyName||'人工发现',r.parent?'失败项重试':r.trigger||'手动触发',`<div class="task-list-stats">${[['发现',r.found],['新增',r.added],['自动素材',r.auto],['待审核',r.pending],['失败',r.failed]].map(([label,value])=>`<span class="${label==='失败'&&value?'has-error':''}"><b>${r.status==='pending'?'—':value}</b><small>${label}</small></span>`).join('')}</div>`,status(r.status,true),date(5,'09:00:00'),`<div class="ex-row-actions row-actions">${manage()&&r.failed?textButton('重试失败项','retry',`data-id="${r.id}" data-primary`):''}${textButton('详情','task-detail',`data-id="${r.id}"`)}</div>`];
 const heading=([key,label])=>{
  const sortKey=page==='pool'?({id:'id',published:'day',created:'created'})[key]:null;
  return `<th scope="col" ${sortKey?`aria-sort="${sortState.key===sortKey?(sortState.direction==='asc'?'ascending':'descending'):'none'}"`:''}>${sortKey?`<button class="ex-text-button ex-sort-button ${sortState.key===sortKey?'is-active':''} ${sortState.direction==='asc'?'is-ascending':''}" data-action="sort" data-key="${sortKey}" aria-label="按${label}排序">${label}<svg class="ex-sort-icon" viewBox="0 0 20 20" aria-hidden="true"><path d="M10 3v14m-4-4 4 4 4-4"/></svg></button>`:key==='actions'&&page==='pool'?`<div class="operation-heading">操作<button class="icon-button" data-action="columns" popovertarget="column-settings" title="设置展示列" aria-label="设置展示列">${icon('columns',16)}</button></div>`:label}</th>`;
 };
 const empty=`<tr><td colspan="${columns.length}" class="empty-cell"><div class="empty-area"><span class="empty-symbol">${icon(scene==='error'?'info':scene==='empty'?'content':'search',28)}</span><h3>${scene==='error'?'暂时无法读取列表':scene==='empty'?'内容池里还没有内容':'没有找到匹配内容'}</h3><p>${scene==='error'?'筛选条件已保留，可以重新读取。':scene==='empty'?'从关键词或作品链接开始发现内容。':'试试减少条件，或使用其他关键词。'}</p>${button(scene==='error'?'重新加载':scene==='empty'?'发现内容':'重置筛选',scene==='error'?'reload':scene==='empty'?'discover-keyword':'reset','primary')}</div></td></tr>`;
 const minWidth=columns.reduce((n,c)=>n+c[2],0);
 $('#table').innerHTML=`<table class="ex-table ${page}-table ${!rows.length?'is-empty':''}" style="--table-min:${minWidth}px"><colgroup>${columns.map(c=>`<col style="width:${c[2]}px">`).join('')}</colgroup><thead><tr>${columns.map(heading).join('')}</tr></thead><tbody>${rows.length?rows.map(r=>`<tr ${selection.has(r.id)&&page==='pool'?'class="is-selected"':''}>${(page==='pool'?columns.map(([key])=>poolCell(key,r)):page==='strategies'?strategyCells(r):taskCells(r)).map(cell=>`<td>${cell}</td>`).join('')}</tr>`).join(''):empty}</tbody></table>`;
 $('#table').querySelectorAll('[data-primary]').forEach(b=>b.classList.add('ex-row-primary'));
 $('#table').querySelectorAll('.content-copy>button').forEach(b=>b.classList.add('content-title'));
 $('#pagination').innerHTML=`<span>共 ${all.length} 条</span><div class="ex-actions"><select id="page-size" aria-label="每页条数">${[20,50,100].map(n=>`<option value="${n}" ${n===pageSize?'selected':''}>${n} 条 / 页</option>`).join('')}</select>${button('‹','prev','','aria-label="上一页" '+(currentPage===1?'disabled':''))}<span class="ex-page-number">${currentPage}</span>${button('›','next','','aria-label="下一页" '+(currentPage*pageSize>=all.length?'disabled':''))}</div>`;
 const check=$('#select-all');if(check){check.checked=rows.length>0&&rows.every(r=>selection.has(r.id));check.indeterminate=!check.checked&&rows.some(r=>selection.has(r.id))}enhance($('#pagination'));enhance($('#table'));requestAnimationFrame(()=>$('#table').classList.toggle('has-overflow',$('#table').scrollWidth>$('#table').clientWidth+1));
 strategyMenuLayer.replaceChildren(...document.querySelectorAll('#table [data-action-menu][data-enhanced] [data-menu-popup]'));
}
function enhance(root){window.WTControls?.enhance(root)}
function modal(title,body,footer='',kind='drawer'){
 const d=document.createElement('dialog');d.className='ex-overlay '+(kind==='drawer'?'ex-drawer':kind==='wide'?'wide':kind==='small'?'':'medium');d.setAttribute('aria-label',title);
 d.innerHTML=`<header class="ex-overlay-header"><h2>${title}</h2><button class="ex-close" data-action="close" aria-label="关闭">×</button></header><div class="ex-overlay-body">${body}</div>${footer?`<footer class="ex-overlay-footer">${footer}</footer>`:''}`;
 $('#layers').append(d);d.addEventListener('close',()=>{d.remove();syncLayers()});d.showModal();d.addEventListener('cancel',e=>{if(d.onRequestClose){e.preventDefault();d.onRequestClose();return}if(d.dataset.processing==='true'||d.dataset.dirty==='true'){e.preventDefault();if(d.dataset.dirty==='true')close(d)}});syncLayers();enhance(d);return d;
}
function syncLayers(){const all=[...document.querySelectorAll('dialog[open]')];all.forEach((d,i)=>d.classList.toggle('ex-underlay',i<all.length-1))}
function close(d){if(!d)return;if(d.onRequestClose){d.onRequestClose();return}if(d.dataset.dirty==='true'){confirm('放弃未保存的修改？','关闭后本次修改不会保存。',()=>{d.dataset.dirty='false';d.close()});return}d.close()}
function message(msg,error=false){const top=[...document.querySelectorAll('dialog[open]')].at(-1);const target=top?document.createElement('div'):$('#toast');target.textContent=msg;target.hidden=false;target.dataset.error=String(error);if(top){target.className='ex-notice '+(error?'danger':'success');target.setAttribute('role','status');$('.ex-overlay-body',top).prepend(target)}else{clearTimeout(message.timer);message.timer=setTimeout(()=>target.hidden=true,4500)}}
function details(items){return `<div class="ex-description-container"><dl class="ex-description-list" data-density="dense">${items.map(([k,v])=>`<div class="ex-desc-item"><dt>${k}</dt><dd>${v}</dd></div>`).join('')}</dl></div>`}
const section=(title,body)=>`<section class="detail-block"><h3 class="ex-section-title detail">${title}</h3>${body}</section>`;
function sourceDetail(id){const r=contents.find(c=>c.id===id);const s=strategies.find(s=>s.id===r.strategy),t=tasks.find(t=>t.id===r.taskId);modal('来源详情',section('来源策略',details([['策略 ID',s.id],['策略名称',esc(s.name)],['策略类型','关键词'],['执行周期',s.schedule],['挖掘关键词',esc(s.keywords)]]))+section('当次任务',details([['任务 ID',t?.id||'—'],['触发方式',t?.trigger||'定时触发'],['任务状态',status(t?.status||'pending',true)],['创建时间','2026-11-05 09:00:00'],['完成时间',t&&['pending','running'].includes(t.status)?'—':'2026-11-05 09:04:32']]))+'<p class="ex-help">策略配置与执行快照分别保留，后续编辑不会改写历史任务。</p>',textButton('前往策略页面','goto-strategy',`data-id="${s.id}"`)+button('前往任务页面','strategy-tasks','primary',`data-id="${s.id}"`))}
function strategyDetail(id){const s=strategies.find(s=>s.id===id);if(!s){modal('来源策略不可用','<p>当前策略已删除或无法读取。历史任务与当次快照仍保留。</p>',button('关闭','close'),'small');return}modal('策略详情',section(esc(s.name),details([['策略 ID',s.id],['所属类目',s.category],['运营团队','游戏运营一组'],['平台','抖音'],['状态',s.enabled?'启用':'停用'],['执行周期',s.schedule],[s.goal?'挖掘目标':'关键词',esc(s.goal || s.keywords)],['时区','Asia/Shanghai']]))+section('转素材规则',`<p>${esc(ruleSummary(s.rules))}</p><p class="ex-help">从上往下判断，第一条命中的规则决定是否转素材；未命中留在内容池。</p>`)+section('最近执行',textButton('查看执行记录','strategy-tasks',`data-id="${id}"`)),manage()?button('编辑策略','edit','primary',`data-id="${id}"`):'')}
function taskDetail(id){const t=tasks.find(t=>t.id===id),s=strategies.find(s=>s.id===t.strategy);const d=modal('挖掘任务详情',`<div class="summary-line"><div><h3>${esc(t.name)}</h3><span class="mono">任务 ID ${id}</span></div>${status(t.status,true)}</div><div class="task-counts">${[['发现',t.found],['新增',t.added],['自动素材',t.auto],['待审核',t.pending],['失败（关键词）',t.failed]].map(([k,v])=>`<div><span>${k}</span><strong>${v}</strong></div>`).join('')}</div>${t.failed?`<div class="ex-notice danger">${t.failed} 个关键词查询失败：供应方请求超时。已成功入池结果保留，可仅重试失败项。</div>`:''}${section('任务与执行快照',details([['任务来源',t.strategy?textButton(esc(s?.name||t.strategyName||'来源策略'),'strategy-detail',`data-id="${t.strategy}"`):esc(t.strategyName)],['运营团队','游戏运营一组'],['所属类目',t.category||s?.category||'—'],['触发方式',t.parent?'失败项重试':t.trigger||'定时触发'],['父任务',t.parent||'—'],['扫描 / 重复',t.found?`${t.found} / ${t.found-t.added}`:'—'],['计划时间','2026-11-05 09:00:00'],['当次关键词',esc(t.snapshot?.keywords||'快照缺失')],['当次执行周期',t.snapshot?.schedule||'快照缺失'],['当次转素材规则',t.snapshot?.rules?esc(ruleSummary(t.snapshot.rules)):'快照缺失']]))}${section('执行记录',`<table class="mini-table"><thead><tr><th>时间</th><th>阶段</th><th>结果</th></tr></thead><tbody><tr><td>09:00:00</td><td>创建任务</td><td>当次配置快照已保存</td></tr>${!['pending'].includes(t.status)?`<tr><td>09:00:02</td><td>关键词发现</td><td>${t.failed?'部分查询超时':'读取候选结果'}</td></tr>`:''}${t.status==='success'||t.status==='partial_success'?`<tr><td>09:04:32</td><td>内容入池</td><td>新增 ${t.added} 条，自动素材 ${t.auto} 条，待审核 ${t.pending} 条</td></tr>`:''}</tbody></table>`)}<p class="ex-help">发现、新增、自动素材与待审核存在包含关系，不相加为总量；关键词失败与作品数量分开计数。此处均为演示数据。</p>`,manage()&&t.failed?button('重试失败项','retry','primary',`data-id="${id}"`):'');d.dataset.taskId=id}
const importedCandidates=new Set();
const candidateTitles=['王者新赛季：对抗路出装的三种选择','排位复盘：如何掌握中立资源节奏','团战站位的五个常见误区'];
let editRules=[];
function editor(id){if(!manage())return;const s=strategies.find(s=>s.id===id);editRules=JSON.parse(JSON.stringify(s?.rules||[]));
 const legacy = s?.keywords && !s.goal;
 const heading = (number, title, extra='') => `<div class="strategy-section-head"><h3><span>${number}</span>${title}</h3>${extra}</div>`;
 const mode = s?.schedule.startsWith('每天')?'daily':s?.schedule.startsWith('每 ')?'interval':'manual';
 const goal = s?.goal || strategyGoalTemplate();
 const body = `<form id="strategy-form" class="ex-form-container">
 <section class="ex-section">${heading('01','基本信息')}<div class="ex-form-grid">
 ${input('策略名称','strategy-name','例如：三角洲行动 · 小队撤离复盘',s?.name||'','required')}
 ${field('运营团队','strategy-team','<input id="strategy-team" value="游戏运营一组" readonly>')}
 ${select('所属类目','strategy-category',strategyCategories,s?.category||'',true)}
 ${select('平台','strategy-platform',['抖音'],'抖音',false)}</div>
 <fieldset class="strategy-options"><legend>策略类型</legend><label><input type="radio" checked name="strategy-type">关键词</label><label><input type="radio" disabled name="strategy-type">作者（维护中）</label></fieldset></section>
 <section class="ex-section">${heading('02','挖掘目标','<div class="strategy-context" aria-label="挖掘范围"></div>')}
 ${legacy ? input('挖掘关键词','strategy-keywords','多个关键词用逗号分隔',s.keywords)+'<button type="button" id="use-strategy-goal" class="ex-text-button">改用目标挖掘</button>' : ''}
 ${field('目标描述','strategy-goal',`<textarea id="strategy-goal" rows="4" maxlength="2000" required aria-describedby="strategy-goal-help strategy-goal-count strategy-goal-error">${esc(goal)}</textarea>
 <div class="strategy-goal-foot"><span id="strategy-goal-help">运行时根据目标拆解搜索词，并按目标数量采集。</span><button type="button" id="restore-strategy-goal" class="ex-text-button">恢复默认</button><span id="strategy-goal-count"></span></div>
 <span id="strategy-goal-error" class="field-error" role="alert" hidden></span>`,'required')}</section>
 <section class="ex-section">${heading('03','执行计划')}
 <div class="strategy-execution"><fieldset class="strategy-options required"><legend>执行方式</legend><label><input type="radio" name="schedule-trigger" value="manual" ${mode==='manual'?'checked':''}>手动执行</label><label><input type="radio" name="schedule-trigger" value="scheduled" ${mode!=='manual'?'checked':''}>定时执行</label></fieldset>
 ${select('策略状态','strategy-enabled',[['disabled','停用'],['enabled','启用']],s?.enabled?'enabled':'disabled',false)}</div>
 <div class="ex-form-grid" id="schedule-settings" ${mode==='manual'?'hidden':''}>${select('执行周期','schedule-mode',[['daily','每天固定时间'],['interval','按分钟间隔']],mode==='interval'?'interval':'daily',false)}<div id="schedule-value"></div></div></section>
 <section class="ex-section">${heading('04','转素材规则')}<div id="rules"></div><div class="strategy-rule-foot"><span class="ex-help" id="strategy-rule-help"></span>${button('添加优先级','add-rule')}</div><p id="strategy-error" class="field-error" role="alert"></p></section>
 </form>`;
 const d=modal(s?'编辑挖掘策略':'新增挖掘策略',body,button('取消','close')+button('保存','save-strategy','primary'));
 d.classList.add('complex','strategy-editor');
 $('#strategy-form',d).addEventListener('submit',event=>{event.preventDefault();saveStrategy(d)});
 d.addEventListener('change',event=>{
   if(event.target.name==='schedule-trigger'){
     $('#schedule-settings',d).hidden=event.target.value==='manual';
     drawSchedule(d);
   }
 });
 d.dataset.editId=id||'';$('#strategy-name',d).required=true;$('#strategy-category',d).required=true;drawSchedule(d);if(s?.schedule.startsWith('每天'))$('#schedule-time',d).value=s.schedule.slice(3);if(s?.schedule.startsWith('每 '))$('#schedule-minutes',d).value=s.schedule.split(' ')[1];drawRules(d)
}
function strategyGoalTemplate(){return `${discoveryPrompt}\n目标数量　新增入池 30 条`}
function scheduleMode(d){return $('#schedule-settings',d).hidden?'manual':$('#schedule-mode',d).value}
function drawSchedule(d){const mode=scheduleMode(d);$('#schedule-value',d).innerHTML=mode==='daily'?field('执行时间','schedule-time','<input type="time" id="schedule-time" value="09:00" required>'):mode==='interval'?field('间隔分钟','schedule-minutes','<input type="number" id="schedule-minutes" min="1" step="1" value="60" required>'):''}
function drawRules(d){
 $('#strategy-rule-help',d).textContent=editRules.length?'按顺序判断，首条命中规则决定是否转素材。':'未配置规则时，发现的内容仅加入内容池。';
 $('#rules',d).innerHTML=editRules.map((r,i)=>`<div class="rule-card"><div class="rule-head"><strong><span class="rule-index">${i+1}</span>优先级 ${i+1}</strong><div class="ex-actions"><button type="button" class="icon-button" data-action="rule-up" data-index="${i}" aria-label="上移优先级 ${i+1}" title="上移" ${i===0?'disabled':''}>${icon('up',16)}</button><button type="button" class="icon-button" data-action="rule-down" data-index="${i}" aria-label="下移优先级 ${i+1}" title="下移" ${i===editRules.length-1?'disabled':''}>${icon('down',16)}</button><button type="button" class="icon-button" data-action="rule-delete" data-index="${i}" aria-label="删除优先级 ${i+1}" title="删除规则">${icon('trash',16)}</button></div></div><div class="ex-form-grid">${select('规则类型',`action-${i}`,[['match','命中 → 自动转素材'],['filter','过滤 → 留在内容池']],r.action,false)}${select('判断方式',`logic-${i}`,[['all','全部满足'],['any','任一满足']],r.logic,false)}</div>${r.conditions.map((c,j)=>`<div class="rule-condition" data-rule="${i}" data-condition="${j}">${select('字段',`field-${i}-${j}`,[['published_at','发布时间'],['like_count','点赞量'],['favorite_count','收藏量']],c.field,false)}${select('运算符',`op-${i}-${j}`,c.field==='published_at'?[['recent_days','近 N 天'],['recent_hours','近 N 小时'],['gte','不早于'],['lt','早于']]:[['gte','大于等于'],['lte','小于等于'],['eq','等于']],c.op,false)}${field('条件值',`value-${i}-${j}`,`<input id="value-${i}-${j}" type="${c.field==='published_at'&&['gte','lt'].includes(c.op)?'datetime-local':'number'}" value="${esc(c.value)}" min="${c.field==='published_at'?1:0}" step="1" required aria-label="优先级 ${i+1} 条件 ${j+1} 的值">`)}<button type="button" class="icon-button" data-action="condition-delete" data-index="${i}" data-condition="${j}" aria-label="删除优先级 ${i+1} 的条件 ${j+1}" title="删除条件" ${r.conditions.length===1?'disabled':''}>${icon('trash',16)}</button></div>`).join('')}${textButton('＋ 添加条件','condition-add',`data-index="${i}"`)}</div>`).join('');
 $('#rules',d).querySelectorAll('.rule-condition').forEach(row=>{if(Number(row.dataset.condition)>0)row.querySelectorAll('.ex-field>label').forEach(label=>label.classList.add('visually-hidden'))});enhance($('#rules',d));
}
function syncRules(d){editRules.forEach((r,i)=>{r.action=$(`#action-${i}`,d).value;r.logic=$(`#logic-${i}`,d).value;r.conditions.forEach((c,j)=>{c.field=$(`#field-${i}-${j}`,d).value;c.op=$(`#op-${i}-${j}`,d).value;c.value=$(`#value-${i}-${j}`,d).value})})}
function saveStrategy(d){
 const form=$('#strategy-form',d);
 if(!form.reportValidity())return;
 const fail=msg=>{const error=$('#strategy-error',d);error.textContent=msg;error.scrollIntoView({block:'nearest'})};
 syncRules(d);
 if(editRules.length&&!editRules.some(rule=>rule.action==='match'))return fail('非空规则组至少需要一条“命中”规则。');
 for(const rule of editRules)for(const condition of rule.conditions){
   if(condition.field==='published_at'&&['recent_days','recent_hours'].includes(condition.op)&&(Number(condition.value)>(condition.op==='recent_days'?365:8760)||Number(condition.value)<1||!Number.isInteger(Number(condition.value))))return fail('相对发布时间须为整数：1–365 天或 1–8760 小时。');
 }
 const mode=scheduleMode(d),goal=$('#strategy-goal',d);
 const payload={
   name:$('#strategy-name',d).value.trim(),goal:goal.disabled?'':goal.value,
   keywords:goal.disabled?$('#strategy-keywords',d).value.trim():'',
   category:$('#strategy-category',d).value,platform:$('#strategy-platform',d).value,
   enabled:$('#strategy-enabled',d).value==='enabled',
   schedule:mode==='daily'?`每天 ${$('#schedule-time',d).value}`:mode==='interval'?`每 ${$('#schedule-minutes',d).value} 分钟`:'手动执行',
   rules:structuredClone(editRules)
 };
 if(!payload.name)return fail('请输入策略名称。');
 const existing=strategies.find(strategy=>strategy.id===Number(d.dataset.editId));
 if(existing)Object.assign(existing,payload);
 else strategies.unshift({id:Math.max(3100,...strategies.map(strategy=>strategy.id),...tasks.map(task=>task.strategy||0))+1,...payload});
 d.dataset.dirty='false';close(d);drawTable();message('策略已保存');
}
function batch(action,ids){const list=contents.filter(c=>ids.includes(c.id));const required=action==='restore'?'ignored':'pending';const eligible=list.filter(c=>c.status===required);let complete=false;const d=modal(action==='material'?'批量转素材':action==='ignore'?'批量忽略':'批量恢复',`<div class="summary-line"><div><strong>${list.length}</strong> 项待核对</div><span class="tag info">等待确认</span></div><p class="rules-help">符合条件 ${eligible.length} 项；其余 ${list.length-eligible.length} 项将跳过。逐项独立处理，成功项保留。</p><div id="batch-result"><table class="mini-table"><thead><tr><th>内容 ID</th><th>内容</th><th>处理结果</th></tr></thead><tbody>${list.map(c=>`<tr data-batch-id="${c.id}"><td>${c.id}</td><td>${esc(c.title)}</td><td>${c.status===required?'等待处理':'状态不适用，将跳过'}</td></tr>`).join('')}</tbody></table></div>`,button('取消','close')+button('开始本地演示','batch-start','primary'),'wide');d.batch={action,list,eligible};d.addEventListener('cancel',e=>{if(d.onRequestClose){e.preventDefault();d.onRequestClose();return}if(d.dataset.processing==='true')e.preventDefault()});d.finish=partial=>{const failed=partial?eligible.at(-1):null;eligible.forEach(c=>{if(c!==failed)applyContent(c,action)});const success=eligible.length-(failed?1:0);$('#batch-result',d).innerHTML=`<div class="ex-notice ${failed?'warning':'success'}">演示结果：成功 ${success} 项 · 失败 ${failed?1:0} 项 · 跳过 ${list.length-eligible.length} 项${action==='material'?`。素材去向：游戏运营一组 ${success} 条。`:''}</div><table class="mini-table"><thead><tr><th>ID</th><th>内容</th><th>结果</th></tr></thead><tbody>${list.map(c=>`<tr><td>${c.id}</td><td>${esc(c.title)}</td><td>${c===failed?'演示：转素材失败，可重试':eligible.includes(c)?'成功':'已跳过'}</td></tr>`).join('')}</tbody></table>`;d.dataset.processing='false';$('.ex-close',d).disabled=false;$('.ex-overlay-footer',d).innerHTML=(failed?button('仅重试失败项','batch-retry','primary'):'')+button('完成','close');d.failed=failed;complete=true;selection.clear();drawTable()};d.addEventListener('close',()=>{if(complete)drawTable()})}
function applyContent(r,action){delete r.lastError;if(action==='material'){r.status='material_created';r.material=6000+r.id}else r.status=action==='ignore'?'ignored':'pending'}
function confirm(title,body,fn){const d=modal(title,`<p>${body}</p>`,button('取消','close')+button('确认','confirm','primary'),'small');d.confirm=fn}
function goTasks(id){saveView();document.querySelectorAll('dialog').forEach(d=>close(d));page='tasks';history.replaceState(null,'','#tasks');filters={};selection.clear();routeStrategy=id;currentPage=1;render()}
document.addEventListener('click',e=>{const b=e.target.closest('[data-action]');if(!b||b.disabled)return;const a=b.dataset.action,id=Number(b.dataset.id),d=b.closest('dialog');const r=contents.find(c=>c.id===id);switch(a){
 case 'collapse-nav':document.body.classList.toggle('nav-expanded');break;
 case 'columns':{const menu=$('#column-settings'),rect=b.getBoundingClientRect();menu.style.top=rect.bottom+8+'px';menu.style.left=Math.max(12,Math.min(rect.right-240,innerWidth-252))+'px';break}
 case 'reset-columns':displayFields=new Set(['category','metrics','source','status','published']);drawColumnSettings();drawTable();$('#column-settings').hidePopover();$('[data-action="columns"]')?.focus();break;
 case 'sort':sortState={key:b.dataset.key,direction:sortState.key===b.dataset.key&&sortState.direction==='desc'?'asc':'desc'};drawTable();break;
 case 'close':if(d?.dataset.processing!=='true')close(d);break;
 case 'reload':scene='normal';$('#scene').value=scene;render();break;
 case 'reset':filters={};scene='normal';$('#scene').value=scene;selection.clear();render();break;
 case 'unselect':selection.clear();drawTable();break;
 case 'prev':currentPage--;drawTable();break;case 'next':currentPage++;drawTable();break;
 case 'clear-route':routeStrategy=null;render();break;
 case 'discover-keyword':discover('keyword');break;
 case 'detail':contentDetail(id);break;case 'source':sourceDetail(id);break;
 case 'material':case 'ignore':case 'restore':if(r){if(a==='material'&&demoFlags.actionFailure){r.lastError='素材创建失败，请稍后重试';drawTable();message(r.lastError,true);return}applyContent(r,a);if(d)close(d);drawTable();message(a==='material'?`演示：素材 ${r.material}「${r.title}」已加入${r.team||'游戏运营一组'}。`:a==='ignore'?'已忽略该内容（演示）。':'已恢复为待处理（演示）。')}break;
 case 'material-info':modal('关联素材',details([['素材 ID',r.material],['素材名称',esc(r.title)],['所属团队','游戏运营一组'],['来源内容',r.id]])+'<p class="rules-help">素材后续的准备、制作与使用在内容生产模块完成。</p>','','small');break;
 case 'batch-material':case 'batch-ignore':case 'batch-restore':batch(a.slice(6),[...selection]);break;
 case 'batch-start':d.dataset.processing='true';$('.ex-close',d).disabled=true;$('.ex-overlay-footer',d).innerHTML='<span class="ex-help">处理中不能关闭。请用演示控制手动给出结果。</span>';$('.ex-overlay-body',d).insertAdjacentHTML('beforeend',`<div class="batch-controls">仅用于评审的演示控制${button('演示全部成功','batch-success')}${button('演示部分失败','batch-partial','',d.batch.action==='material'&&d.batch.eligible.length>1?'':'disabled')}</div>`);break;
 case 'batch-success':case 'batch-partial':d.finish(a==='batch-partial');break;
 case 'batch-retry':{const failed=d.failed;close(d);batch('material',[failed.id]);break}
 case 'strategy-detail':strategyDetail(id);break;case 'strategy-tasks':goTasks(id);break;
 case 'goto-strategy':saveView();document.querySelectorAll('dialog').forEach(x=>close(x));page='strategies';history.replaceState(null,'','#strategies');filters={search:String(id)};render();break;
 case 'task-detail':taskDetail(id);break;case 'create':editor();break;case 'edit':editor(id);break;
 case 'save-strategy':saveStrategy(d);break;
 case 'add-rule':syncRules(d);editRules.push({action:'match',logic:'all',conditions:[{field:'like_count',op:'gte',value:5000}]});drawRules(d);break;
 case 'rule-up':case 'rule-down':case 'rule-delete':case 'condition-add':case 'condition-delete':{syncRules(d);const i=Number(b.dataset.index),j=Number(b.dataset.condition);if(a==='rule-delete')editRules.splice(i,1);else if(a==='condition-add')editRules[i].conditions.push({field:'like_count',op:'gte',value:5000});else if(a==='condition-delete')editRules[i].conditions.splice(j,1);else{const n=i+(a==='rule-up'?-1:1);[editRules[i],editRules[n]]=[editRules[n],editRules[i]]}drawRules(d);break}
 case 'toggle':{const s=strategies.find(s=>s.id===id);confirm(s.enabled?'停用策略':'启用策略',s.enabled?'停用后不再创建周期任务，在途任务仍按原快照完成。':'启用后等待下一个计划窗口，不会立即执行。',()=>{s.enabled=!s.enabled;drawTable();message('策略状态已在本地更新（演示）。')});break}
 case 'run':confirm('执行挖掘策略','按当前配置创建一次挖掘任务？',()=>{
   const strategy=strategies.find(item=>item.id===id);
   if(!manage()||!strategy?.enabled)return;
   if(tasks.some(task=>task.strategy===id&&['pending','running'].includes(task.status)))return message('该策略已有待执行或执行中任务。');
   const {name,category,goal,keywords,schedule,rules}=strategy;
   tasks.unshift({id:Math.max(...tasks.map(task=>task.id))+1,name:`${name} · 手动执行`,strategy:id,strategyName:name,sourceKind:'strategy',trigger:'手动触发',category,
     snapshot:{category,platform:strategy.platform||'抖音',goal,keywords,schedule,rules:structuredClone(rules)},status:'pending',found:0,added:0,auto:0,pending:0,failed:0});
   drawTable();message('已创建待执行演示任务，尚未执行。');
 });break;
 case 'retry':{if(!manage())return;if(demoFlags.retryFailure){message('任务未受理，请稍后重试。原任务与失败项保持不变。',true);return}const t=tasks.find(t=>t.id===id);confirm('仅重试失败项',`原任务 ${id} 的状态与统计保持不变。新任务仅包含失败关键词，不重复处理成功结果。`,()=>{if(tasks.some(n=>n.strategy===t.strategy&&['pending','running'].includes(n.status)))return message('该策略已有在途任务，请等待结束后再重试。');tasks.unshift({id:Math.max(...tasks.map(t=>t.id))+1,name:'失败项重试 · 演示任务',strategy:t.strategy,parent:id,snapshot:{...t.snapshot},status:'pending',found:0,added:0,auto:0,pending:0,failed:0});drawTable();message('已创建关联原任务的待执行演示任务。')});break}
 case 'confirm':{const fn=d.confirm;close(d);fn();break}
 }});
document.addEventListener('change',e=>{const el=e.target,d=el.closest('dialog');if(el.matches('[data-column]')){el.checked?displayFields.add(el.dataset.column):displayFields.delete(el.dataset.column);drawTable()}else if(el.id==='role'){role=el.value;selection.clear();render()}else if(el.id==='scene'){scene=el.value;render()}else if(el.matches('[data-check]')){el.checked?selection.add(Number(el.dataset.check)):selection.delete(Number(el.dataset.check));drawTable()}else if(el.id==='select-all'){filtered().slice((currentPage-1)*pageSize,currentPage*pageSize).forEach(r=>el.checked?selection.add(r.id):selection.delete(r.id));drawTable()}else if(el.id==='page-size'){pageSize=Number(el.value);currentPage=1;drawTable()}else if(el.id==='schedule-mode')drawSchedule(d);else if(el.id.startsWith('field-')||el.id.startsWith('op-')){syncRules(d);const bits=el.id.split('-'),c=editRules[Number(bits[1])].conditions[Number(bits[2])];if(bits[0]==='field'){c.op=c.field==='published_at'?'recent_days':'gte';c.value=1}else if(c.field==='published_at'&&['gte','lt'].includes(c.op))c.value='2026-11-01T00:00';drawRules(d)}});
$('#filters').addEventListener('submit',e=>{e.preventDefault();const data=new FormData(e.target),from=data.get('from'),to=data.get('to');if(from&&to&&from>to){$('#filter-error').hidden=false;$('#filter-error').textContent='发布时间的结束日期不能早于开始日期。';return}filters=Object.fromEntries(data);filters.category=data.getAll('category');selection.clear();currentPage=1;const expanded=$('.ex-filter-advanced',e.target)?.open;render();const advanced=$('#filters .ex-filter-advanced');if(advanced)advanced.open=expanded});
$('#filters').addEventListener('reset',()=>{queueMicrotask(()=>{filters={};selection.clear();currentPage=1;render()})});
window.addEventListener('hashchange',setPage);

function ruleSummary(rules){if(!rules.length)return '不自动转素材';return rules.map((r,i)=>`${i+1}. ${r.action==='filter'?'过滤':'命中'}：`+r.conditions.map(c=>c.op==='recent_days'?`发布时间 近 ${c.value} 天`:c.op==='recent_hours'?`发布时间 近 ${c.value} 小时`:`${({like_count:'点赞',favorite_count:'收藏',published_at:'发布时间'})[c.field]} ${({gte:'≥',lte:'≤',eq:'=',lt:'<',recent_days:'近 N 天',recent_hours:'近 N 小时'})[c.op]} ${c.value}`).join(r.logic==='all'?' 且 ':' 或 ')).join('；')}

window.addEventListener('resize',()=>$('#table').classList.toggle('has-overflow',$('#table').scrollWidth>$('#table').clientWidth+1));
