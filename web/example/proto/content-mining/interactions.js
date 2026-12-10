/* 与评审画面相关的本地交互；只写内存，不连接正式服务。 */
const strategyCategories = ['王者荣耀','原神','和平精英','三角洲行动'];
function categoryPicker(){const values=filters.category||[];return field('所属类目','category-picker',`<details class="category-picker"><summary id="category-picker">${values.length?`已选 ${values.length} 个类目`:'全部类目'}</summary><div class="category-options"><input placeholder="搜索类目" aria-label="搜索类目" data-category-search>${strategyCategories.map(c=>`<label><input class="ex-check" type="checkbox" name="category" value="${c}" ${values.includes(c)?'checked':''}>${c}</label>`).join('')}<p class="ex-help">清空选择即查看团队全部类目</p></div></details>`)}
function strategyMenu(r){return `<div class="ex-action-menu" data-action-menu><button class="ex-text-button ex-menu-trigger" data-menu-trigger type="button" aria-label="策略 ${r.id} 更多操作">更多 ⌄</button><div class="ex-menu-popup" data-menu-popup popover="manual">${textButton(r.enabled?'停用':'启用','toggle',`data-id="${r.id}"`)}${textButton('复制','copy-strategy',`data-id="${r.id}"`)}${textButton('删除','delete-strategy',`data-id="${r.id}"`)}</div></div>`}
// Decorate the existing editor instead of defining a second rule model.
const originalEditor=editor;
editor=function(id){
 if(!manage())return;
 originalEditor(id);const d=[...document.querySelectorAll('dialog[open]')].at(-1);
 const name=$('#strategy-name',d),category=$('#strategy-category',d), platform=$('#strategy-platform',d);
 const goal=$('#strategy-goal',d), goalField=goal.closest('.ex-field');
 const error=$('#strategy-goal-error',d), restore=$('#restore-strategy-goal',d);
 for(const control of [category,platform])control.closest('.ex-field').classList.add('required');
 for(const [control,text] of [[name,'请填写策略名称。'],[category,'请选择所属类目。']]){
   const message=document.createElement('span');
   message.id=control.id+'-error';message.className='field-error';message.hidden=true;message.textContent=text;
   control.closest('.ex-field').append(message);
   const visibleControl=$(`#${control.id}-trigger`,d)||control;
   visibleControl.setAttribute('aria-describedby',message.id);
   control.addEventListener('invalid',()=>{message.hidden=false;visibleControl.setAttribute('aria-invalid','true')});
   const validate=()=>{control.setCustomValidity(control.value.trim()?'':text);if(control.validity.valid){message.hidden=true;visibleControl.removeAttribute('aria-invalid')}};
   control.addEventListener('input',validate);control.addEventListener('change',validate);validate();
 }
 const updateContext=()=>{$('.strategy-context',d).innerHTML=[platform.value,category.value].filter(Boolean).map(value=>`<span>${esc(value)}</span>`).join('')};
 const updateGoal=()=>{
   const problem=!goal.value.trim()?'请填写目标描述。':goal.value.length>2000?'目标描述最多可填写 2000 字。':'';
   goal.setCustomValidity(problem);
   error.textContent=problem;
   if(!problem)error.hidden=true;
   $('#strategy-goal-count',d).textContent=`${goal.value.length}/2000`;
   restore.hidden=goal.value===strategyGoalTemplate();
 };
 for(const control of [category,platform])control.addEventListener('change',updateContext);
 goal.addEventListener('input',updateGoal);
 goal.addEventListener('invalid',()=>{error.hidden=false;goal.setAttribute('aria-invalid','true')});
 goal.addEventListener('input',()=>{if(goal.validity.valid)goal.removeAttribute('aria-invalid')});
 restore.addEventListener('click',()=>{goal.value=strategyGoalTemplate();goal.dispatchEvent(new Event('input',{bubbles:true}));goal.focus()});
 updateContext();updateGoal();
 const keyword=$('#strategy-keywords',d);
 if (keyword) {
 keyword.hidden=true;keyword.insertAdjacentHTML('afterend','<div class="keyword-control"><div class="keyword-tags" aria-label="已输入关键词"></div><input id="keyword-entry" placeholder="输入关键词，按 Enter 添加" autocomplete="off"></div>');const entry=$('#keyword-entry',d);keyword.closest('.ex-field').querySelector('label').htmlFor='keyword-entry';
 const refresh=()=>{const words=keyword.value.split(/[,，\n]/).map(x=>x.trim()).filter(Boolean);$('.keyword-tags',d).innerHTML=words.map(w=>`<span class="keyword-chip">${esc(w)}<button type="button" aria-label="移除关键词 ${esc(w)}" data-keyword-remove="${esc(w)}">×</button></span>`).join('')};
 const commit=()=>{const words=entry.value.split(/[,，\n]/).map(x=>x.trim()).filter(Boolean);if(!words.length)return;const all=keyword.value.split(/[,，\n]/).map(x=>x.trim()).filter(Boolean);keyword.value=[...new Set([...all,...words])].join(', ');entry.value='';refresh();d.dataset.dirty='true'};
 entry.addEventListener('keydown',e=>{if(['Enter',',','，'].includes(e.key)){e.preventDefault();commit()}});entry.addEventListener('blur',commit);entry.addEventListener('paste',()=>queueMicrotask(()=>{if(/[,，\n]/.test(entry.value))commit()}));
 refresh();d.keywordRefresh=refresh;d.keywordCommit=commit;
 goal.disabled=true;goalField.hidden=true;
 $('#use-strategy-goal',d).addEventListener('click',event=>{
   commit();
   goal.value=strategyGoalTemplate().replace(/^想找[^\n]*/,()=>`想找　${keyword.value}`);
   keyword.closest('.ex-field').hidden=true;event.currentTarget.hidden=true;
   goal.disabled=false;goalField.hidden=false;updateGoal();goal.focus();d.dataset.dirty='true';
 });
 }
 d.addEventListener('input',()=>d.dataset.dirty='true');d.addEventListener('change',()=>d.dataset.dirty='true');
};
const originalSaveStrategy=saveStrategy;
saveStrategy=function(d){d.keywordCommit?.();if($('#strategy-goal',d).disabled && !$('#strategy-keywords',d).value.trim()){$('#strategy-error',d).textContent='请至少添加一个关键词。';$('#keyword-entry',d).focus();return}const form=$('#strategy-form',d);if(!form.reportValidity())return;if(demoFlags.saveFailure){$('#strategy-error',d).textContent='策略尚未保存，请稍后重试。填写的资料与规则已保留。';$('#strategy-error',d).scrollIntoView({block:'nearest'});return}originalSaveStrategy(d)};
function contentDetail(id){
 const r=contents.find(c=>c.id===id);if(!r)return;
 const body=`${r.lastError?`<div class="ex-notice danger">上次转素材未完成：${esc(r.lastError)}。当前仍为待处理，可以重试。</div>`:''}<div class="detail-lead">${r.noCover?`<span class="cover no-cover">${icon('image',24)}</span>`:cover(r.id%8)}<div><h3>${esc(r.title)}</h3><div class="detail-title-row">${status(r.status)}<span class="detail-subtitle">抖音 · ${esc(r.author)} · ${r.category}</span></div></div></div>${section('内容信息',details([['内容 ID',r.id],['所属类目',r.category],['运营团队',esc(r.team||'游戏运营一组')],['平台','抖音'],['浏览量',(r.likes*8).toLocaleString()],['点赞 / 收藏',`${r.likes.toLocaleString()} / ${r.favorite.toLocaleString()}`],['发布时间',`2026-11-0${r.day} 08:32:16`],['入库时间',`2026-11-05 09:04:${String(r.createdAt??32).padStart(2,'0')}`]]))}${section('来源追溯',details([['来源方式',r.source==='strategy'?'策略挖掘':r.source==='link'?'ID / 链接发现':'关键词发现'],['来源',r.source==='strategy'?textButton(esc(strategies.find(s=>s.id===r.strategy)?.name||'来源策略不可用'),'source',`data-id="${id}"`):'人工发现'],['关联任务',r.taskId?textButton(`任务 ${r.taskId}`,'task-detail',`data-id="${r.taskId}"`):'—']]))}${r.material?section('关联素材',`<div class="material-link"><span class="material-symbol">${icon('production',20)}</span><div><strong>${esc(r.title)}</strong><small>素材 ${r.material} · ${esc(r.team||'游戏运营一组')}</small></div>${textButton('查看素材','material-info',`data-id="${id}"`)}</div>`):''}${section('处理记录',details([['最近处理',r.material?'已生成关联素材':r.lastError?'转素材失败，待继续':r.status==='ignored'?'已忽略':'尚未处理'],['处理人',r.material||r.status==='ignored'?'林然':'—'],['最近修改','2026-11-05 09:04:32'],['审核备注',esc(r.auditNote||'—')]]))}`;
 const footer=`<span class="ex-help">${textButton('打开原作品 ↗','open-original',`data-id="${id}"`)}</span>`+(r.status==='pending'?button('忽略','ignore','',`data-id="${id}"`)+button('转素材','material','primary',`data-id="${id}"`):r.status==='ignored'?button('恢复为待处理','restore','primary',`data-id="${id}"`):button('查看关联素材','material-info','primary',`data-id="${id}"`));
 const d=modal('内容详情',body,footer);d.dataset.contentId=id;
}
sourceDetail=function(id){const r=contents.find(c=>c.id===id),s=strategies.find(s=>s.id===r.strategy),t=tasks.find(t=>t.id===r.taskId);const current=s||{id:r.strategy,name:'已删除或暂不可用',enabled:null,schedule:'—'};const sourceDialog=modal('来源详情',section('来源策略',details([['策略 ID',current.id],['当前名称',esc(current.name)],['当前状态',current.enabled===null?'不可用':current.enabled?'启用':'停用'],['当前执行周期',current.schedule]]))+section('当次执行快照',demoFlags.snapshotMissing?`<div class="ex-notice danger">当次任务快照暂未读取到，已保留策略事实。${textButton('重试读取','snapshot-retry')}</div>`:details([['任务 ID',t?.id||'—'],['触发方式',t?.trigger||'—'],['当次状态',t?status(t.status,true):'未知'],[t?.snapshot?.goal?'当次挖掘目标':'当次关键词',esc(t?.snapshot?.goal || t?.snapshot?.keywords||'快照缺失')],['当次执行周期',t?.snapshot?.schedule||'快照缺失'],['计划时间','2026-11-05 09:00']])),'<span class="ex-help">历史快照不随当前策略编辑而改变</span>'+textButton('前往策略页面','goto-strategy',`data-id="${current.id}"`)+button('前往任务页面','strategy-tasks','primary',`data-id="${current.id}"`));sourceDialog.dataset.sourceId=id};
let taskPanelSequence=0;
function taskTab(d,key){
 d.querySelectorAll('[data-task-tab]').forEach(b=>{const active=b.dataset.taskTab===key;b.setAttribute('aria-selected',String(active));b.tabIndex=active?0:-1});
 d.querySelectorAll('[data-task-section]').forEach(el=>el.hidden=el.dataset.taskSection!==key);d.dataset.activeTab=key;
}
taskDetail=function(id,initialTab='results'){
 const t=tasks.find(t=>t.id===id);if(!t)return;const strategy=strategies.find(s=>s.id===t.strategy);const category=t.snapshot?.category||t.category||strategy?.category||'—';
 const resultRows=['pending','failed'].includes(t.status)?[]:contents.filter(c=>c.taskId===t.id).slice(0,2);
 const snapshot=demoFlags.snapshotMissing?`<div class="ex-notice danger">${icon('info',16)}<span>当次快照暂未读取到，已保留任务状态、业务结果与来源事实。${textButton('重试读取','snapshot-retry')}</span></div>`:details([['来源策略',t.strategy?textButton(esc(strategy?.name||t.strategyName||'来源策略'),'strategy-detail',`data-id="${t.strategy}"`):esc(t.strategyName||'人工发现')],['所属类目',category],['当次平台',t.snapshot?.platform||'抖音'],[t.snapshot?.goal?'当次挖掘目标':'当次关键词',`<span class="strategy-goal-value">${esc(t.snapshot?.goal || t.snapshot?.keywords||'快照缺失')}</span>`],['执行周期',t.snapshot?.schedule||'快照缺失'],['转素材规则',t.snapshot?.rules?esc(ruleSummary(t.snapshot.rules)):'快照缺失'],['计划时间',t.sourceKind==='strategy'&&t.trigger==='手动触发'?'手动触发': '2026-11-05 09:00:00']]);
 const resultTable=resultRows.length?`<p class="ex-help">展示本次发现内容的代表样本，完整数量见上方统计。</p><div class="candidate-scroll"><table class="mini-table"><thead><tr><th style="width:55%">内容</th><th>处理结果</th><th>操作</th></tr></thead><tbody>${resultRows.map(r=>`<tr><td><span class="text-clamp">${esc(r.title)}</span><small class="ex-help">${esc(r.author)}</small></td><td>${t.added===0?'<span class="tag">重复，已存在</span>':status(r.status)}</td><td>${textButton(r.material?'查看素材':'查看内容',r.material?'material-info':'result-content',`data-id="${r.id}"`)}</td></tr>`).join('')}</tbody></table></div>`:`<div class="empty-area"><div class="empty-symbol">${icon(t.status==='pending'?'clock':'content',28)}</div><h3>${t.status==='pending'?'等待执行后生成结果':t.status==='failed'?'暂无成功发现结果':'暂无可展示的内容明细'}</h3><p>${t.status==='pending'?'任务已经受理，尚未开始发现内容。':t.status==='failed'?'可查看异常记录定位失败目标。':'本次执行数量见上方统计。'}</p></div>`;
 const steps=[['09:00:00','创建任务','当次配置快照已保存']];if(t.status!=='pending')steps.push(['09:00:02','关键词发现',t.failed?'存在关键词请求超时':'读取候选内容']);if(['success','partial_success'].includes(t.status))steps.push(['09:04:32','内容入池',`新增 ${t.added} 条，自动素材 ${t.auto} 条，待审核 ${t.pending} 条`]);
 const conclusion=({pending:'任务已受理，等待执行。',running:'正在发现候选内容，以下为当前已读回的结果。',success:t.added?'本次执行完成，内容已按当次配置处理。':'本次执行完成，发现内容均已存在，没有新增来源。',failed:'本次发现失败，可查看异常原因并重试失败项。',partial_success:'已成功入池的结果保留，可继续处理失败项。'})[t.status];
 const body=`${t.parent?`<div class="ex-notice info">仅重试父任务 ${t.parent} 的失败目标，原任务记录保留。</div>`:''}<div class="summary-line"><div><h3>${esc(t.name)}</h3><span class="mono">任务 ID ${t.id}</span></div>${status(t.status,true)}</div><p class="task-conclusion">${conclusion}</p><div class="task-source-row"><span>来源：${t.strategy?textButton(esc(strategy?.name||t.strategyName||'来源策略'),'strategy-detail',`data-id="${t.strategy}"`):esc(t.strategyName||'人工发现')}</span><span>${t.parent?'失败项重试':t.trigger||'手动触发'}</span><span>${category} · 游戏运营一组</span></div><div class="task-counts">${[['发现',t.found],['新增',t.added],['自动素材',t.auto],['待审核',t.pending],['失败（关键词）',t.failed]].map(([label,value])=>`<div><span>${label}</span><strong>${t.status==='pending'?'—':value}</strong></div>`).join('')}</div>${t.failed?`<div class="ex-notice ${t.status==='partial_success'?'warning':'danger'}">${icon('info',16)}<span>${t.failed} 个关键词请求超时。已完成结果保留，仅重试失败项。</span></div>`:''}<div class="task-tabs" role="tablist" aria-label="任务详情分区">${[['results','发现内容'],['process','执行过程'],['snapshot','执行快照'],['errors',`异常记录${t.failed?` ${t.failed}`:''}`]].map(([key,label])=>`<button role="tab" data-task-tab="${key}" aria-selected="false">${label}</button>`).join('')}</div><section class="task-section task-results" data-task-section="results">${resultTable}</section><section class="task-section" data-task-section="process" hidden><div class="timeline">${steps.map(([time,title,description])=>`<div class="timeline-item"><time>${time}</time><i></i><div><strong>${title}</strong><p>${description}</p></div></div>`).join('')}</div></section><section class="task-section" data-task-section="snapshot" hidden>${snapshot}<p class="ex-help" style="margin-top:20px">当次配置固定保存，当前策略的后续编辑不会改写历史记录。</p></section><section class="task-section" data-task-section="errors" hidden>${t.failed?`<div class="exception-record"><h3>关键词发现 · 供应方请求超时</h3>${details([['失败目标',esc(t.snapshot?.keywords||'暂未读取到')],['失败原因','供应方请求超时'],['影响范围',`${t.failed} 个关键词`],['处理建议','重试失败项，已成功结果不重复处理']])}</div>`:'<p class="ex-help">本次任务没有异常记录。</p>'}</section>`;
 const footer=t.child?`<span class="ex-help">失败项已创建关联新任务</span>${button(`查看新任务 ${t.child}`,'task-detail','primary',`data-id="${t.child}"`)}`:manage()&&t.failed?`<span class="ex-help">仅处理失败目标，原记录保持不变</span>${button('重试失败项','retry','primary',`data-id="${t.id}"`)}`:'';
 const d=modal('挖掘任务详情',body,footer);d.classList.add('task-detail');d.dataset.taskId=id;
 const prefix='task-panel-'+(++taskPanelSequence);
 d.querySelectorAll('[data-task-tab]').forEach(b=>{b.id=prefix+'-tab-'+b.dataset.taskTab;b.setAttribute('aria-controls',prefix+'-'+b.dataset.taskTab)});
 d.querySelectorAll('[data-task-section]').forEach(el=>{el.id=prefix+'-'+el.dataset.taskSection;el.setAttribute('role','tabpanel');el.setAttribute('aria-labelledby',prefix+'-tab-'+el.dataset.taskSection);el.tabIndex=0});
 taskTab(d,initialTab);
};
// The batch result owns one state at a time; item reasons survive returning to the list.
batch=function(action,ids){const list=contents.filter(c=>ids.includes(c.id));const required=action==='restore'?'ignored':'pending';const eligible=list.filter(c=>c.status===required);if(!eligible.length){message('当前选择中没有适用的内容',true);return}const d=modal(action==='material'?'批量转素材':action==='ignore'?'批量忽略':'批量恢复','',button('取消','close')+button(`开始处理 ${eligible.length} 项`,'batch-start','primary'),'wide');d.batch={action,list,eligible};d.dataset.batchStage='ready';d.items=list.map(c=>({content:c,state:c.status===required?'unprocessed':'skipped',reason:c.status===required?'等待处理':'当前状态不适用，已跳过'}));d.finish=partial=>{const failed=partial?eligible.at(-1):null;d.items.forEach(item=>{if(item.state==='skipped')return;if(item.content===failed){item.state='failed';item.reason='素材创建失败，请稍后重试';item.content.lastError=item.reason}else{applyContent(item.content,action);item.state='success';item.reason=action==='material'?`素材 ${item.content.material} 已加入 ${item.content.team||'游戏运营一组'}`:'已完成本次处理'}});d.dataset.processing='false';d.dataset.batchStage='result';$('.ex-close',d).disabled=false;d.failed=failed;selection.clear();renderBatch(d);drawTable()};renderBatch(d)};
function renderBatch(d){const data=d.batch,stage=d.dataset.batchStage;const tally=state=>d.items.filter(i=>i.state===state).length;const numbers=[['总数',data.list.length],['成功',tally('success')],['失败',tally('failed')],['跳过',tally('skipped')],['处理中',stage==='processing'?data.eligible.length:0],['未处理',stage==='processing'?0:tally('unprocessed')],['待确认',0]];const title=stage==='ready'?'核对本次处理内容':stage==='processing'?'正在转素材':tally('failed')?'本轮处理部分完成':'本轮处理已完成';const groups={};d.items.filter(i=>i.state==='success'&&data.action==='material').forEach(i=>{const t=i.content.team||'游戏运营一组';groups[t]=(groups[t]||0)+1});$('.ex-overlay-body',d).innerHTML=`<div class="result-head"><div class="result-symbol ${stage!=='result'?'is-neutral':tally('failed')?'warning':''}">${stage==='processing'?'…':stage==='ready'?'→':tally('failed')?'!':'✓'}</div><h3>${title}</h3><p>${stage==='ready'?`${data.eligible.length} 项可处理，${tally('skipped')} 项将跳过；逐项独立提交。`:stage==='processing'?'已完成项保留，处理中请勿关闭。':'已完成结果保留，失败项可以单独继续。'}</p></div><div class="result-metrics batch-metrics">${numbers.map(([k,v])=>`<div><strong>${v}</strong><span>${k}</span></div>`).join('')}</div>${Object.keys(groups).length?`<div class="destination">素材去向：${Object.entries(groups).map(([t,n])=>`${esc(t)} ${n} 条`).join(' · ')}</div>`:''}<div class="candidate-scroll"><table class="mini-table"><thead><tr><th style="width:80px">内容 ID</th><th>内容</th><th style="width:90px">结果</th><th>处理说明</th></tr></thead><tbody>${d.items.map(i=>`<tr><td class="mono">${i.content.id}</td><td>${esc(i.content.title)}</td><td><span class="tag ${i.state==='failed'?'danger':i.state==='success'?'success':''}">${({unprocessed:stage==='processing'?'处理中':'未处理',skipped:'已跳过',success:'成功',failed:'失败'})[i.state]}</span></td><td>${stage==='processing'&&i.state==='unprocessed'?'正在提交，请等待结果':esc(i.reason)}</td></tr>`).join('')}</tbody></table></div>`;$('.ex-overlay-footer',d).innerHTML=stage==='ready'?button('取消','close')+button(`开始处理 ${data.eligible.length} 项`,'batch-start','primary'):stage==='processing'?'<span class="ex-help">本地评审：使用外部“演示结果”按钮手动推进，不自动返回假成功。</span>':(d.failed?button('仅重试失败项','batch-retry','primary'):'')+button('完成','close')}
function controlledBatch(){const d=[...document.querySelectorAll('dialog[open]')].reverse().find(d=>d.batch);return d}
function beginBatch(d){d.dataset.processing='true';d.dataset.batchStage='processing';$('.ex-close',d).disabled=true;renderBatch(d);parent.postMessage({kind:'mining-batch-processing'},'*')}
function positionMenu(el){const r=el.getBoundingClientRect();const popup=el.nextElementSibling;if(!popup)return;popup.style.top=r.bottom+6+'px'}
document.addEventListener('input',e=>{if(e.target.matches('[data-category-search]')){const q=e.target.value.trim();e.target.parentElement.querySelectorAll('label').forEach(l=>l.hidden=!l.textContent.includes(q))}});
document.addEventListener('change',e=>{if(e.target.name==='category'){const picker=e.target.closest('details');const n=picker.querySelectorAll('input[type=checkbox]:checked').length;$('summary',picker).textContent=n?`已选 ${n} 个类目`:'全部类目'}});
// Capture replaces only these prototype-specific actions, leaving the base business demonstrations shared.
document.addEventListener('click',e=>{const chip=e.target.closest('[data-keyword-remove]');if(chip){const d=chip.closest('dialog'),input=$('#strategy-keywords',d);input.value=input.value.split(/[,，\n]/).map(w=>w.trim()).filter(w=>w&&w!==chip.dataset.keywordRemove).join(', ');d.keywordRefresh();d.dataset.dirty='true';e.stopImmediatePropagation();return}const b=e.target.closest('[data-action]');if(!b||b.disabled)return;const a=b.dataset.action,d=b.closest('dialog'),id=Number(b.dataset.id);if(d&&/^(add-rule|rule-|condition-)/.test(a))d.dataset.dirty='true';
 if(a==='open-original'){modal('查看原作品','<p>此评审样本未配置真实作品链接。</p><p class="rules-help">正式产品保留打开原作品的入口，由内容来源链接跳转。</p>',button('返回','close'),'small');e.stopImmediatePropagation();return}
 if(a==='copy-strategy'||a==='delete-strategy')window.PrototypeControls?.dismiss();
 if(a==='edit'&&d?.getAttribute('aria-label')==='策略详情'){
   d.close();editor(id);
   const returnScene=miningSceneId,editorDialog=document.querySelector('.strategy-editor[open]');
   editorDialog?.addEventListener('close',()=>{if(returnScene===miningSceneId)strategyDetail(id)},{once:true});
   e.stopImmediatePropagation();return;
 }
 if(a==='batch-start'){beginBatch(d);e.stopImmediatePropagation();return}
 if(a==='batch-success'||a==='batch-partial'){d.finish(a==='batch-partial');e.stopImmediatePropagation();return}
 if(a==='copy-strategy'){editor(id);const form=[...document.querySelectorAll('dialog[open]')].at(-1);form.dataset.editId='';form.dataset.dirty='true';$('h2',form).textContent='复制挖掘策略';$('#strategy-name',form).value+=' 副本';e.stopImmediatePropagation();return}
 if(a==='delete-strategy'){const s=strategies.find(s=>s.id===id);confirm('删除策略',`确认删除策略「${esc(s.name)}」？删除后不可恢复。`,()=>{strategies=strategies.filter(s=>s.id!==id);drawTable();message('策略已删除')});const c=[...document.querySelectorAll('dialog[open]')].at(-1);$('[data-action="confirm"]',c).classList.add('danger');e.stopImmediatePropagation();return}
 if(a==='snapshot-retry'){demoFlags.snapshotMissing=false;const contentId=d.dataset.sourceId,taskId=d.dataset.taskId;d.close();if(taskId)taskDetail(Number(taskId),d.dataset.activeTab||'results');else sourceDetail(Number(contentId||8203));e.stopImmediatePropagation();return}
 if(a==='retry'&&!demoFlags.retryFailure){const task=tasks.find(t=>t.id===id);setTimeout(()=>{const confirmLayer=[...document.querySelectorAll('dialog[open]')].at(-1);if(!confirmLayer?.confirm)return;const old=confirmLayer.confirm;confirmLayer.confirm=()=>{old();const child=tasks.find(t=>t.parent===task.id);if(child){task.child=child.id;document.querySelectorAll('dialog[open]').forEach(x=>x.close());taskDetail(child.id)}}},0)}
},true);

const originalStrategyDetail=strategyDetail;
strategyDetail=function(id){originalStrategyDetail(id);const active=tasks.find(t=>t.strategy===id&&['pending','running'].includes(t.status));if(!active)return;const d=[...document.querySelectorAll('dialog[open]')].at(-1);$('.ex-overlay-body',d).insertAdjacentHTML('afterbegin',`<div class="ex-notice info">当前有任务 ${active.id} ${active.status==='pending'?'待执行':'执行中'}，暂不可重复手动执行。${textButton('查看在途任务','task-detail',`data-id="${active.id}"`)}</div>`)};

// Category multi-selection uses native checkbox focus order and explicit dismissal.
document.addEventListener('pointerdown',e=>{document.querySelectorAll('.category-picker[open]').forEach(d=>{if(!d.contains(e.target))d.open=false})});
document.addEventListener('keydown',e=>{if(e.key==='Escape'){const d=e.target.closest('.category-picker[open]');if(d){e.preventDefault();d.open=false;$('summary',d).focus()}}});

document.addEventListener('click',e=>{const b=e.target.closest('[data-action="result-content"]');if(b){contentDetail(Number(b.dataset.id));e.stopImmediatePropagation()}},true);

document.addEventListener('click',e=>{const tab=e.target.closest('[data-task-tab]');if(tab)taskTab(tab.closest('dialog'),tab.dataset.taskTab)});

document.addEventListener('keydown',e=>{const tab=e.target.closest('[data-task-tab]');if(!tab||!['ArrowLeft','ArrowRight','Home','End'].includes(e.key))return;e.preventDefault();const d=tab.closest('dialog'),tabs=[...d.querySelectorAll('[data-task-tab]')],index=tabs.indexOf(tab);const next=tabs[e.key==='Home'?0:e.key==='End'?tabs.length-1:(index+(e.key==='ArrowRight'?1:-1)+tabs.length)%tabs.length];taskTab(d,next.dataset.taskTab);next.focus()});
