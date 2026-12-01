const {test,before,after}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {chromium}=require('playwright');
const {attachStore,requestBody}=require('./previewFixture.cjs');
const base=process.env.EXAMPLE_URL||'http://127.0.0.1:8768';
let browser,seed,confirmPlan;
before(async()=>{
 ({seed}=await import('../model.js'));
 ({confirmPlan}=await import('../relationships.js'));
 browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_EXECUTABLE});
});
after(()=>browser?.close());
async function setup(t,locked=false){
 const context=await browser.newContext({viewport:{width:1500,height:1000}});
 t.after(()=>context.close());
 const page=await context.newPage(),errors=[];
 page.setDefaultTimeout(6000);
 page.on('pageerror',error=>errors.push(error.message));
 t.after(()=>assert.deepEqual(errors,[]));
 await page.clock.setFixedTime(new Date('2026-11-17T10:00:00+08:00'));
 const db=seed();db.plans=[];db.batches=[];db.tasks=[];
 const targets=[['B站','三角洲行动',12],['B站','火影忍者',6],['百家号','三角洲行动',8],['百家号','火影忍者',4]].map(([platform,category,count])=>({platform,category,count}));
 const assets=db.assets.filter(asset=>asset.ready!==false&&asset.fileAvailable!==false);
 const stock=assets.filter(asset=>['三角洲行动','火影忍者'].includes(asset.category));
 db.assets.push(...Array.from({length:8},(_,index)=>stock.map((asset,offset)=>({...asset,id:10000+index*stock.length+offset}))).flat());
 if(locked){
  const plan=confirmPlan(db,{id:'PL-FIXED',name:'资源已锁定的发布计划',confirmKey:'fixed',platformOrder:['B站','百家号'],targets,splits:['B站','百家号'].map(platform=>({name:platform+' · 既有安排',platform,targets:targets.filter(item=>item.platform===platform)}))});
  Object.assign(plan,{ownerId:'chen',createdBy:'chen',dateStart:'2026-11-17',dateEnd:'2026-11-18'});
  db.batches[0].draft={resourcesLocked:true};
 }
 const store=await attachStore(page,db);
 return {page,store,targets};
}
async function screenshot(page,name){
 if(!process.env.SCREENSHOT_DIR)return;
 fs.mkdirSync(process.env.SCREENSHOT_DIR,{recursive:true});
 await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,name+'.png'),animations:'disabled'});
}
const button=(page,name)=>page.getByRole('button',{name,exact:true});
const current=page=>page.locator('.batches-table tbody tr');
const names=page=>current(page).locator('[data-batch-name]').evaluateAll(inputs=>inputs.map(input=>input.value));
async function rejectSaveOnce(page,name){
 let rejected=false;
 await page.route('**/__example/publishing/snapshot',async route=>{
  const request=route.request();
  if(!rejected&&request.method()==='PUT'&&requestBody(request).data.plans.some(plan=>plan.name===name)){
   rejected=true;await route.fulfill({status:422,json:{error:'测试保存失败'}});
  }else await route.fallback();
 });
}
test('compare, discard, regenerate and adopt a split before creating a plan and returning from its batch',async t=>{
 const {page,store,targets}=await setup(t);
 await page.goto(base+'/example/operations/publishing/plans/new');
 await page.locator('.plan-basic-name input').fill('双平台内容投放');
 await page.getByPlaceholder('开始日期',{exact:true}).click();
 for(const date of ['17','18'])await page.locator('.t-date-picker__cell:visible').filter({hasText:new RegExp('^'+date+'$')}).first().click();
 for(const [index,values] of [[0,['B站','百家号']],[1,['三角洲行动','火影忍者']]]){
  for(const value of values){
   await page.locator('#plan-goal-scope .t-select').nth(index).click();
   await page.locator('.t-select-option:visible').filter({hasText:new RegExp('^'+value+'$')}).click();await page.keyboard.press('Escape');
  }
 }
 const target=page.locator('[data-editor="target"]');
 await target.fill('30');
 for(const {platform,category,count} of targets)await page.locator(`[data-matrix][data-platform="${platform}"][data-category="${category}"]`).fill(String(count));
 await button(page,'按目标生成一批').click();
 assert.deepEqual(await names(page),['B站 · 常规发布','百家号 · 常规发布']);
 const ai=button(page,'AI 推荐拆批'),preview=page.getByRole('region',{name:'AI 拆批建议'});
 await ai.click();
 assert.match(await preview.innerText(),/3 批 · 共 30 条/);
 assert.deepEqual(await preview.locator('tbody tr').allTextContents(),['01B站 · 首批B站639','02百家号 · 常规发布百家号8412','03B站 · 第2批B站639']);
 assert.equal(await current(page).count(),2);
 assert.ok(await preview.evaluate(el=>!!(el.compareDocumentPosition(document.querySelector('.batches-table'))&Node.DOCUMENT_POSITION_FOLLOWING)));
 await page.locator('#step-04').evaluate(section=>section.scrollIntoView({block:'center'}));await screenshot(page,'01-plan-split-compare');
 await button(page,'放弃建议').click();await preview.waitFor({state:'hidden'});
 assert.equal(await current(page).count(),2);
 await ai.click();
 await target.fill('29');await target.press('Tab');await preview.waitFor({state:'hidden'});
 await ai.click();await page.locator('dialog.plan-modal').getByText(/请先完成有效的目标矩阵分配/).waitFor();
 await page.keyboard.press('Escape');
 await target.fill('30');await target.press('Tab');
 const manual=page.locator('[data-batch-name="0"]');await manual.fill('B站 · 人工安排');await manual.press('Tab');
 await ai.click();await button(page,'采用建议').click();
 const dialog=page.getByRole('dialog',{name:'替换当前批次安排？'});
 await dialog.waitFor();await screenshot(page,'02-plan-split-confirm');
 await button(dialog,'返回').click();assert.ok(await preview.isVisible());assert.equal(await manual.inputValue(),'B站 · 人工安排');
 await button(page,'采用建议').click();await button(dialog,'确认替换').click();
 await preview.waitFor({state:'hidden'});assert.equal(await current(page).count(),3);
 assert.deepEqual(await names(page),['B站 · 首批','百家号 · 常规发布','B站 · 第2批']);
 await manual.fill('B站 · 首发');await manual.press('Tab');
 await screenshot(page,'03-plan-split-adopted');
 await rejectSaveOnce(page,'双平台内容投放');
 await button(page,'创建计划').click();await button(page,'确认创建').click();
 await page.getByRole('status').filter({hasText:'测试保存失败'}).waitFor();assert.equal((await store.get()).data.plans.length,0);
 assert.equal(await manual.inputValue(),'B站 · 首发');
 await button(page,'创建计划').click();await button(page,'确认创建').click();
 await page.getByRole('heading',{name:'发布计划详情'}).waitFor();
 await page.reload();await page.getByRole('heading',{name:'发布计划详情'}).waitFor();
 const detailURL=page.url(),rows=page.locator('#batch-area tbody tr');
 assert.equal(await rows.count(),3);assert.match(await rows.first().locator('.plan-detail-batch-name').innerText(),/^B站 · 首发/);
 await rows.first().getByRole('button',{name:'去配置',exact:true}).click();
 await page.getByRole('heading',{name:'编辑发布批次',exact:true}).waitFor();
 await button(page,'返回').click();
 const discard=button(page,'放弃修改'),detail=page.getByRole('heading',{name:'发布计划详情'});
 await discard.or(detail).first().waitFor();if(await discard.isVisible())await discard.click();
 await detail.waitFor();
 assert.equal(page.url(),detailURL);await screenshot(page,'04-plan-returned-from-batch');
 const {data}=await store.get();
 assert.equal(data.plans.length,1);assert.equal(data.tasks.length,0);assert.equal(data.plans[0].items.length,3);
 await page.goto(detailURL+'/edit');
 const planName=page.locator('.plan-basic-name input');await planName.fill('修改后的双平台计划');
 await rejectSaveOnce(page,'修改后的双平台计划');await button(page,'保存').click();
 await page.getByRole('status').filter({hasText:'测试保存失败'}).waitFor();
 assert.equal(await planName.inputValue(),'修改后的双平台计划');assert.equal((await store.get()).data.plans[0].name,'双平台内容投放');
 await button(page,'保存').click();await page.getByRole('heading',{name:'发布计划详情'}).waitFor();
 await page.reload();await page.getByText('修改后的双平台计划',{exact:true}).waitFor();
});
test('locked rows protect the arrangement while the remaining manual actions stay available',async t=>{
 const {page,store}=await setup(t,true),original=(await store.get()).data.batches;
 await page.goto(base+'/example/operations/publishing/plans/PL-FIXED/edit');
 await page.locator('#step-04').waitFor();
 assert.ok(await button(page,'AI 推荐拆批').isDisabled());
 assert.ok(await button(page,'按目标生成一批').isDisabled());
 assert.ok(await button(page,'新增批次').isEnabled());assert.ok(await current(page).first().getByText('已锁定',{exact:true}).isVisible());
 await page.locator('#step-04').scrollIntoViewIfNeeded();await screenshot(page,'05-plan-split-locked');
 await button(page,'新增批次').click();assert.equal(await current(page).count(),3);
 await button(page,'返回').click();await page.locator('[data-act="discard-edit"]').click();
 await page.getByRole('heading',{name:'发布计划详情'}).waitFor();assert.deepEqual((await store.get()).data.batches,original);
});
