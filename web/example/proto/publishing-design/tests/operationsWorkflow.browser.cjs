const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const { chromium } = require('playwright');
const { attachStore, requestBody, openMenuPage } = require('./previewFixture.cjs');
const { pathToFileURL } = require('node:url');
const path = require('node:path');
const base = process.env.EXAMPLE_URL || 'http://127.0.0.1:8768';
let browser;
before(async () => { browser = await chromium.launch({ headless: true, executablePath: process.env.CHROMIUM_EXECUTABLE }); });
after(async () => browser?.close());

async function setup(t, route, viewport = { width: 1280, height: 900 }) {
  const context = await browser.newContext({ viewport });
  t.after(() => context.close());
  const page = await context.newPage(), errors = [];
  page.setDefaultTimeout(12000);
  page.on('pageerror', error => errors.push(error.message));
  t.after(() => assert.deepEqual(errors, []));
  const { seed } = await import(pathToFileURL(path.join(__dirname, '../model.js')));
  page.store = await attachStore(page, seed());
  await page.goto(base + route);
  await page.locator('.operations-nav').waitFor({ state: 'attached' });
  return page;
}

const click = (page, name) => page.getByRole('button', { name, exact: true }).click();

test('顶部内容挖掘菜单恢复三个页面，兼容场景链接并保留列表筛选', async t => {
  const page = await setup(t, '/example/operations/review/content-mining?scene=S01');
  const nav = page.getByRole('navigation', { name: '功能菜单' });
  const group = nav.locator('.t-menu > .t-submenu').first();
  const toggle = group.getByRole('button', { name: '内容挖掘', exact: true });
  await toggle.press('Enter');
  await group.getByRole('link', { name: '内容池' }).waitFor({ state: 'hidden' });
  await toggle.press('Space');
  await group.getByRole('link', { name: '内容池' }).waitFor();
  assert.deepEqual(await group.getByRole('link').allTextContents(), ['内容池', '挖掘策略', '挖掘任务']);
  const book = page.frameLocator('.scene-book-frame');
  const product = book.frameLocator('#product-frame');
  await product.getByRole('heading', { name: '挖掘策略', exact: true }).waitFor();
  const input = product.locator('#filters [name="search"]');
  await input.fill('测试筛选');
  await click(product, '查询');
  for (const [label,path] of [['挖掘任务','tasks'], ['内容池','pool'], ['挖掘策略','strategies']]) {
    await group.getByRole('link', {name:label}).press('Enter');
    await product.getByRole('heading', {name:label,exact:true}).waitFor();
    assert.equal(new URL(page.url()).pathname, '/example/operations/mining/'+path);
  }
  assert.equal(await input.inputValue(), '测试筛选');
  await page.goBack();
  await product.getByRole('heading', {name:'内容池',exact:true}).waitFor();
  await page.reload();
  await product.getByRole('button', {name:'发现内容',exact:true}).waitFor();
});

test('嵌入的内容挖掘和运营资源使用可用画布，推荐词可加入搜索', async t => {
  const page = await setup(t, '/example/operations/review/content-mining?scene=P05');
  const book = page.frameLocator('.scene-book-frame');
  const product = book.frameLocator('#product-frame');
  await product.locator('.discovery-page').waitFor();
  for (const width of [1440, 1024, 680]) {
    await page.setViewportSize({ width, height: 900 });
    await product.locator('.ex-main').evaluate(element => new Promise(resolve => requestAnimationFrame(() => {
      resolve(element.clientWidth);
    })));
    const ratio = await product.locator('.ex-main').evaluate(element =>
      element.getBoundingClientRect().width / document.documentElement.clientWidth);
    assert.ok(ratio > 0.95, `内容挖掘宽度比例 ${ratio}，视口 ${width}`);
  }
  await click(product, '生成');
  await product.locator('[data-suggestion]').first().check();
  await click(product, '加入搜索词');
  await product.locator('[data-action="search-word"]').first().click();
  await product.locator('[data-pick]').first().waitFor();
  await page.setViewportSize({ width: 1400, height: 900 });
  for (const name of ['社媒账号', '浏览器窗口', '代理管理']) {
    await openMenuPage(page, name);
    await book.locator('#stage .app').waitFor();
    const ratio = await book.locator('#stage').evaluate(stage =>
      stage.getBoundingClientRect().width / document.querySelector('#stage-wrap').clientWidth);
    assert.ok(ratio > 0.98 && ratio < 1.02, `${name}画布宽度比例 ${ratio}`);
  }
});

test('三个运营资源入口使用独立场景目录和统一评审栏', async t => {
  const page = await setup(t, '/example/proto/browser-proxy/index.html?scene=p-web');
  const frame = page.frameLocator('.scene-book-frame');
  const bar = frame.locator('.resource-review');
  const trigger = bar.locator('summary');
  await bar.getByText('代理管理', { exact: true }).first().waitFor();
  assert.equal(new URL(page.url()).pathname, '/example/operations/resources/proxies');
  assert.match(await trigger.textContent(), /代理管理 · 网页版/);
  for (const [name, first, second, excluded] of [
    ['浏览器窗口', '[data-go="w-list"]', '[data-go="w-web"]', '[data-go="p-list"]'],
    ['代理管理', '[data-go="p-list"]', '[data-go="p-web"]', '[data-go="w-list"]'],
    ['社媒账号', '[data-scene="list"]', '[data-scene="cloud"]', ''],
  ]) {
    await openMenuPage(page, name);
    await bar.locator('.review-brand b').getByText(name, {exact:true}).waitFor();
    await bar.locator(`#catalog ${first}.active`).waitFor({state:'attached'});
    const previous = await trigger.textContent();
    await trigger.click();
    if (excluded) assert.equal(await bar.locator(excluded).isVisible(), false);
    await bar.locator(`#catalog ${second}`).click();
    await bar.locator(`#catalog ${second}.active`).waitFor({state:'attached'});
    assert.notEqual(await trigger.textContent(), previous);
    assert.equal(await bar.locator('details').getAttribute('open'), null);
    await page.setViewportSize({width: 680, height: 900});
    await trigger.click();
    const fits = await bar.locator('.resource-catalog').evaluate(panel => {
      const bounds = panel.getBoundingClientRect();
      return bounds.left >= 0 && bounds.right <= innerWidth;
    });
    assert.ok(fits, `${name}场景目录应在画布内`);
    await page.keyboard.press('Escape');
    assert.equal(await bar.locator('details').getAttribute('open'), null);
    await page.setViewportSize({width: 1280, height: 900});
  }
});
const heading = (page, name) => page.getByRole('heading', { name, exact: true }).waitFor();

test('外部作品 → 补素材 → 降量发布 → 单条公开触发互动 → 现有发布批次与回链', async t => {
  const page = await setup(t, '/example/operations/works/list');
  await heading(page, '作品列表');
  await page.evaluate(() => { window.sameShell = true; });
  await click(page, '添加外部作品');
  let dialog = page.getByRole('dialog');
  await dialog.locator('label').filter({ hasText: '作品链接' }).locator('input').fill('https://www.bilibili.com/video/BVnew20261125');
  await dialog.locator('label').filter({ hasText: '作品标题' }).locator('input').fill('外链复刻浏览器测试');
  await click(page, '添加作品');
  const work = page.getByRole('dialog', { name: '作品详情' });
  await work.getByText('待确认发布时间', { exact: true }).waitFor();
  await work.getByText('尚无采集记录。').waitFor();
  await page.keyboard.press('Escape');
  await page.getByRole('row').filter({ hasText: '外链复刻浏览器测试' }).getByRole('button', { name: '爆款复刻' }).click();
  dialog = page.getByRole('dialog', { name: '发起爆款复刻' });
  assert.equal(await dialog.getByRole('checkbox', { name: '发布前预览成片' }).isChecked(), false);
  await dialog.getByText('发布前预览成片', { exact: true }).click();
  await dialog.getByPlaceholder('选择合成策略').click();
  await page.locator('.t-popup:visible').getByText('教程通用引导 · 剪辑教程', { exact: true }).click();
  await click(page, '创建复刻任务');
  await dialog.getByText('请选择 5 个不同的发布账号，每条成片分配一个。').waitFor();
  const publisherNames = ['游戏主播小美 · 复刻演示', ...[2, 3, 4, 5].map(number => `游戏主播小美 · 复刻发布演示 ${number}`)];
  await dialog.getByPlaceholder('按成片顺序选择不同的发布账号').click();
  for (const name of publisherNames) await page.locator('.t-popup:visible').getByText(name, { exact: true }).click();
  await dialog.getByRole('heading', { name: '发布安排' }).click();
  await page.locator('.t-popup:visible').getByText(publisherNames[0], { exact: true }).waitFor({ state: 'hidden' });
  await dialog.getByText('已选 5 / 5 个。每条成片分配一个账号。', { exact: true }).waitFor();
  await dialog.getByText('每条作品核实公开后发起互动').click();
  await dialog.getByPlaceholder('选择互动账号').click();
  await page.locator('.t-popup:visible').getByText('游戏主播小美', { exact: true }).click();
  await dialog.getByRole('heading', { name: '发布后互动' }).click();
  await click(page, '创建复刻任务');
  await heading(page, '抓取与合成');
  const replicationURL = page.url();
  assert.match(replicationURL, /\/works\/replications\/\d+$/);
  await click(page, '演示抓取失败');
  await click(page, '人工补素材');
  await page.getByRole('dialog', { name: '人工补素材' }).locator('input[type=file]').setInputFiles({ name: '替代素材.mp4', mimeType: 'video/mp4', buffer: Buffer.from('demo') });
  await click(page, '确认素材并继续');
  await click(page, '演示一条合成失败');
  await page.getByText('已合成 4 条', { exact: true }).waitFor();
  await click(page, '确认降量发布');
  await click(page, '确认使用 4 条');
  await page.getByText('确认发布 4 条', { exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: /查看发布批次/ }).count(), 0);
  await page.getByRole('button', { name: /预览成片：复刻成片 1/ }).click();
  const preview = page.getByRole('dialog', { name: '复刻成片预览' });
  await preview.getByText('此演示成片可核对封面和成片信息，暂无可播放的视频。').waitFor();
  await click(page, '关闭预览');
  await click(page, '确认成片并交给发布批次');
  await page.getByText('已就绪 0 / 4 条', { exact: true }).waitFor();
  const pending = (await page.store.get()).data;
  const replication = pending.operations.replications[0];
  const batch = pending.batches.find(row => row.id === replication.batchId);
  assert.equal(pending.tasks.filter(row => row.batchId === batch.id).length, 0);
  assert.equal(new Set(batch.candidates.map(row => row.accountId)).size, 4);
  await click(page, '核对发布内容');
  await heading(page, '核对复刻发布内容');
  const workspace = page.locator('.batch-content-workspace');
  await workspace.getByText('未选择创作声明').first().waitFor();
  for (const [index, name] of publisherNames.slice(0, 4).entries()) {
    const row = workspace.getByRole('row').filter({ has: page.getByText(name, { exact: true }) });
    await row.getByRole('button', { name: '编辑', exact: true }).click();
    const editor = page.getByRole('dialog', { name: '编辑发布内容' });
    if (index === 0) {
      await editor.getByRole('textbox', { name: '作品描述' }).fill('复刻后确认的新标题');
      await editor.locator('[aria-label="封面图片"] input').click();
      await page.locator('.t-popup:visible').getByText('三角洲实战精彩片段', { exact: true }).click();
    }
    await editor.locator('[aria-label="创作声明"] input').click();
    await page.locator('.t-popup:visible').getByText('无需声明', { exact: true }).click();
    await editor.getByRole('button', { name: '保存并确认', exact: true }).click();
    await editor.waitFor({ state: 'hidden' });
  }
  await click(page, '下一步');
  await page.getByText('已就绪 4 / 4 条', { exact: true }).waitFor();
  await page.getByRole('button', { name: '开始发布', exact: true }).last().click();
  await page.getByText('确认按所选范围发布并保留缺口', { exact: true }).click();
  await click(page, '确认开始发布');
  await page.getByRole('button', { name: '确认开始发布', exact: true }).waitFor({ state: 'hidden' });
  await click(page, '返回复刻任务');
  const started = (await page.store.get()).data.tasks.filter(row => row.batchId === batch.id);
  assert.equal(started.length, 4);
  assert.equal(new Set(started.map(row => row.accountId)).size, 4);
  assert.equal(started.find(row => row.accountId === batch.candidates[0].accountId).description, '复刻后确认的新标题');
  assert.equal(started.find(row => row.accountId === batch.candidates[0].accountId).imageId, 401);
  const saving = page.waitForResponse(response => response.request().method() === 'PUT' && response.url().includes('/__example/'));
  await page.locator('.ops-comment').filter({ hasText: '复刻后确认的新标题' }).getByRole('button', { name: '演示核实公开', exact: true }).click();
  await saving;
  await page.getByText('已核实公开 1 条', { exact: true }).waitFor();
  const state = (await page.store.get()).data;
  assert.equal(state.operations.interactions.length, 1, JSON.stringify(state.operations.replications.map(rep => ({ after: rep.after, status: rep.status }))));
  const task = state.operations.interactions[0];
  assert.equal(task.title, '复刻后确认的新标题');
  await page.getByRole('region', { name: '发布后互动' }).getByRole('button', { name: task.title, exact: true }).click();
  await heading(page, '账号与动作结果');
  await click(page, '演示执行结果');
  await page.getByText('演示失败', { exact: true }).click();
  await click(page, '重试该动作');
  await click(page, '演示执行结果');
  await page.getByText('演示结果待核对', { exact: true }).click();
  assert.equal(await page.getByRole('button', { name: '重试该动作', exact: true }).count(), 0);
  await click(page, '重新检查');
  const recheck = page.getByRole('dialog', { name: '重新检查动作结果' });
  await click(page, '运行演示检查');
  await recheck.waitFor({ state: 'hidden' });
  await click(page, '重新检查');
  await recheck.getByText('查到已完成', { exact: true }).click();
  await click(page, '运行演示检查');
  await page.getByText('成功 1', { exact: true }).waitFor();
  await click(page, '执行记录');
  const history = page.getByRole('dialog', { name: '动作执行记录' });
  await history.getByText('动作提交失败（演示回执）').waitFor();
  await history.getByText('第 2 次 · 重试该动作').waitFor();
  await page.keyboard.press('Escape');
  await click(page, '返回关联复刻任务');
  assert.equal(page.url(), replicationURL);
  await page.getByRole('button', { name: /查看发布批次/ }).click();
  await page.waitForURL(/\/publishing\/batches\/\d+\?fromReplicationId=\d+$/);
  await click(page, '返回复刻任务');
  assert.equal(page.url(), replicationURL);
  assert.equal(await page.evaluate(() => window.sameShell), true);
  await page.reload();
  await page.getByText('已核实公开 1 条', { exact: true }).waitFor();
});

test('评论深链恢复作品与未回复筛选，回复后计数下降', async t => {
  const page = await setup(t, '/example/operations/works/list', { width: 1024, height: 768 });
  await page.getByRole('button', { name: '详情：三角洲单人撤离实战', exact: true }).click();
  await click(page, '查看 2 条未回复');
  await page.waitForURL(/comments\?workId=\d+&accountId=21&replyStatus=unreplied/);
  await page.reload();
  const dialog = page.getByRole('dialog', { name: '作品评论' });
  await dialog.getByText('评论 3 条 · 2 条未回复').waitFor();
  const first = dialog.locator('article').filter({ hasText: '树下等风' });
  await first.getByRole('button', { name: '回复', exact: true }).click();
  await first.getByPlaceholder('输入评论回复').fill('沿建筑背面走。');
  await click(page, '跳过此条');
  await first.getByText('本轮已跳过 · 仍待回复').waitFor();
  await dialog.getByText('评论 3 条 · 2 条未回复').waitFor();
  const second = dialog.locator('article').filter({ hasText: '木子' });
  const reply = second.getByPlaceholder('输入评论回复');
  await reply.fill('大约二十万。');
  let rejected = false;
  await page.route('**/__example/publishing/**', async route => {
    const request = route.request();
    if (!rejected && request.method() === 'PUT' && requestBody(request).data?.operations?.comments.some(comment => comment.reply === '大约二十万。')) {
      rejected = true;
      await route.fulfill({ status: 503, json: { error: '演示保存失败' } });
    } else await route.fallback();
  });
  await click(page, '发送回复（演示）');
  await second.getByText('发送未保存，草稿已保留。').waitFor();
  assert.equal(await reply.inputValue(), '大约二十万。');
  await dialog.getByText('评论 3 条 · 2 条未回复').waitFor();
  await click(page, '发送回复（演示）');
  await dialog.getByText('评论 3 条 · 1 条未回复').waitFor();
  await first.getByRole('button', { name: '回复', exact: true }).click();
  assert.equal(await first.getByPlaceholder('输入评论回复').inputValue(), '沿建筑背面走。');
  await click(page, '发送回复（演示）');
  await dialog.getByText('评论 3 条 · 0 条未回复').waitFor();
  await dialog.getByText('当前没有未回复评论').waitFor();
  await click(page, '查看作品详情');
  await page.getByRole('dialog', { name: '作品详情' }).getByText('评论总数 3 · 未回复 0').waitFor();
});

test('旧入口返回 404，多作品互动支持模板、AI 建议和人工文案', async t => {
  const page = await setup(t, '/example/operations/interaction/tasks');
  const old = await page.request.get(base + '/example/proto/content-operations/index.html');
  assert.equal(old.status(), 404);
  await click(page, '发起互动');
  const dialog = page.getByRole('dialog', { name: '发起互动' });
  const popup = () => page.locator('.t-popup:visible');
  await dialog.locator('label').filter({ hasText: '选择作品' }).locator('input').click();
  await popup().getByText('三角洲零失误撤离路线 · B站', { exact: true }).click();
  await popup().getByText('三角洲低成本配装实测 · B站', { exact: true }).click();
  await dialog.locator('.t-drawer__header').click();
  const shared = dialog.locator('section').filter({ hasText: 'B站统一配置' });
  await shared.locator('label').filter({ hasText: '互动账号' }).locator('input').click();
  await popup().getByText('游戏魔王嘟嘟', { exact: true }).click();
  await popup().getByText('游戏魔王嘟嘟 · 复刻演示', { exact: true }).click();
  await dialog.locator('.t-drawer__header').click();
  await shared.locator('label').filter({ hasText: '互动动作' }).locator('.t-select-input').click();
  await popup().getByText('评论', { exact: true }).click();
  await dialog.locator('.t-drawer__header').click();
  await click(page, '填入通用模板');
  const individual = dialog.locator('.ops-form-section').filter({ hasText: '三角洲零失误撤离路线' });
  await individual.getByRole('button', { name: '逐条调整', exact: true }).click();
  await click(page, 'AI 推荐（演示）');
  await individual.getByPlaceholder('替换为一条 AI 推荐').first().click();
  const suggestion = '「三角洲零失误撤离路线」这段讲得很清楚，想看后续实战。';
  await popup().getByText(suggestion, { exact: true }).click();
  const individualComment = individual.locator('label').filter({ hasText: '游戏魔王嘟嘟 · 复刻演示的评论' }).locator('textarea');
  await individualComment.fill(suggestion);
  await individual.getByText('有多个账号使用相同的评论文案。').waitFor();
  await individualComment.fill('最后一段撤离路线值得试一遍。');
  assert.equal(await dialog.getByRole('button', { name: '下一步', exact: true }).count(), 0);
  await click(page, '创建 2 个互动任务');
  await dialog.waitFor({ state: 'hidden' });
  const tasks = (await page.store.get()).data.operations.interactions;
  assert.equal(tasks.length, 2);
  assert.equal(tasks.find(task => task.workId === 'W-DEMO-EXT').results.find(row => row.accountId === 7111 && row.action === '评论').message, '最后一段撤离路线值得试一遍。');
  assert.equal(tasks.find(task => task.workId === 'W-DEMO-LATE').results.find(row => row.accountId === 7111 && row.action === '评论').message, '学到了，收藏了！');
});

test('查询和重置控制筛选状态，列表统一使用公共表格、分页和行操作', async t => {
  const page = await setup(t, '/example/operations/works/list', { width: 1024, height: 768 });
  const panel = page.locator('.resource-list-panel');
  const rows = () => panel.locator('.t-table__body tr');
  await panel.getByRole('columnheader', { name: '作品 ID' }).waitFor();
  const initial = await rows().count();
  assert.ok(initial > 1);
  await panel.getByRole('textbox', { name: '综合搜索' }).fill('三角洲零失误撤离路线');
  assert.equal(await rows().count(), initial);
  await click(page, '查询');
  await panel.getByText('共 1 条数据').waitFor();
  assert.equal(await rows().count(), 1);
  await click(page, '重置');
  await panel.getByText(`共 ${initial} 条数据`).waitFor();
  const advanced = panel.getByRole('button', { name: '高级筛选', exact: true });
  await advanced.click();
  assert.equal(await advanced.getAttribute('aria-expanded'), 'true');
  for (const name of ['复刻任务', '互动任务', '评论管理']) {
    await openMenuPage(page, name);
    await heading(page, name);
    await panel.locator('.resource-data-table').waitFor();
    await panel.locator('.operations-pagination').waitFor();
    await panel.getByRole('columnheader', { name: '操作', exact: true }).waitFor();
  }
});

test('数字 ID 倒序、按平台展示观察指标，评论可停用定时并手动同步', async t => {
  const page = await setup(t, '/example/operations/works/list');
  const ids = await page.locator('.ops-works-list .t-table__body .resource-id-value').allTextContents();
  assert.ok(ids.length > 1 && ids.every(value => /^\d+$/.test(value)));
  assert.deepEqual(ids.map(Number), ids.map(Number).sort((a, b) => b - a));
  await click(page, '详情：三角洲零失误撤离路线');
  let detail = page.getByRole('dialog', { name: '作品详情' });
  await detail.getByText('投币量', { exact: true }).waitFor();
  await detail.getByText('收藏量', { exact: true }).waitFor();
  await page.keyboard.press('Escape');
  await click(page, '详情：三角洲配装图鉴');
  detail = page.getByRole('dialog', { name: '作品详情' });
  await detail.getByText('收藏量', { exact: true }).waitFor();
  assert.equal(await detail.getByText('投币量', { exact: true }).count(), 0);
  assert.equal(await detail.getByText('播放量', { exact: true }).count(), 0);
  await page.keyboard.press('Escape');
  await openMenuPage(page, '评论管理');
  await click(page, '定时同步设置');
  const schedule = page.getByRole('dialog', { name: '定时同步设置' });
  await schedule.getByText('开启每日定时同步').click();
  await click(page, '保存设置');
  await schedule.waitFor({ state: 'hidden' });
  await page.getByText(/定时同步已停用/).waitFor();
  const syncSaved = page.waitForResponse(response => response.ok() && response.request().method() === 'PUT' && response.url().includes('/__example/') && requestBody(response.request()).data?.operations.commentSync?.chen?.lastMode === '手动');
  await click(page, '立即同步');
  await syncSaved;
  await page.getByText(/最近手动同步/).waitFor();
  await page.reload();
  await page.getByText(/定时同步已停用.*最近手动同步/).waitFor();
});
