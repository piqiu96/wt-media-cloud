// Deterministic UI regression. All API calls are intercepted; no real task is created or executed.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import { chromium } from 'playwright';
import { spawn } from 'node:child_process';
import { assertOverlayClosed } from './lib/uiAudit.mjs';
import { auditPageUI, createFixtureCoverPng, isolatePublicationPage, publicationFixtureOnly } from './lib/publicationBrowser.mjs';
const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = process.env.WT_MEDIA_BROWSER_EVIDENCE || '/tmp/wt-media-publication-visual';
await fs.mkdir(evidence, { recursive: true });
const fixtureBase = process.env.WT_MEDIA_BROWSER_BASE_URL;
const server = fixtureBase ? null : await createServer({ root, cacheDir: path.join(evidence, '.vite-cloud'),
 configFile: path.join(root, 'vite.config.js'), plugins: [publicationFixtureOnly()],
 server: { host: '127.0.0.1', port: 18770, strictPort: false, open: false, hmr: false } });
await server?.listen();
const base = fixtureBase || `http://127.0.0.1:${server.httpServer.address().port}`;
const browser = await chromium.launch({
 headless: true,
 executablePath: process.env.CHROMIUM_EXECUTABLE,
 channel: process.env.WT_MEDIA_BROWSER_CHANNEL || (fixtureBase ? 'chrome' : undefined),
});
const resourcePath = '/api/v1/file-resources/' + 'a'.repeat(64);
const account = { id: '9', user_id: '1', platform: 'baidu', platform_name: '走查账号', platform_account_id: '123456789', user_name: '运营用户', enabled: true, identification_status: 'identified', browser_profile_id: '8', platform_login_status: 'normal', category_ids: ['1'], team_id: '1' };
const output = { id: '130', name: '真实接口字段的成片摘要 · 横版', category_id: '1', team_id: '1', platforms: ['baidu'], video: { status: 'ready' }, publish_status: 'unpublished' };
const cover = { id: '12', name: '走查封面', resource_path: resourcePath, deleted_at: null };
const pickableOutput = {
 ...output, id: '131', material_title: '成片原素材标题',
 thumbnail: { file_id: cover.id, resource_path: resourcePath, width: 1280, height: 720 },
};
const imageAssets = ['走查封面', '远景', '人物', '场景', '备用'].map((name, index) => ({
 ...cover, name, id: String(100 + index), file_id: String(12 + index),
 width: 1280, height: 720, category_ids: ['1'], size_bytes: 1000, format: 'png', enabled: true, allow_as_cover: true,
}));
const title = '这是一个特别长的发布标题'.repeat(5);
const task = { id: '3', operator_id: '1', revision: '2', request_key: 'visual-only', platform: 'baidu', category_id: '1', media_account_id: '9', composite_output_id: '130', platform_account_uid: '123456789', status: 'pending', attempt_count: 0, current_attempt_id: null, authorized_at: null, created_at: '2026-11-18T06:00:00Z', not_before: null, content: { description: title, cover_file_id: '12', topics: '#公共规范', declaration: '无需声明', confirmed: true }, resources: { account_name: account.platform_name, account_owner: '运营用户', output_name: output.name, cover_name: cover.name, cover_resource_path: resourcePath } };
const checks = [], errors = [], writes = [], audits = [];
const check = (name, value) => { assert(value, name); checks.push(name); };
const style = (locator, properties) => locator.evaluate((node, keys) => Object.fromEntries(keys.map(key => [key, getComputedStyle(node)[key]])), properties);
try {
 for (const width of (process.env.WT_MEDIA_BROWSER_WIDTH ? [Number(process.env.WT_MEDIA_BROWSER_WIDTH)] : [1440, 390])) {
  task.status = 'pending'; task.revision = '2';
  task.current_attempt_id = task.execution_stage = task.accepted_at = null;
  const context = await browser.newContext({ viewport: { width, height: 1000 } });
  // WebKit may leave currentSrc empty when CSP rejects a video before selection.
  await context.addInitScript(() => Object.defineProperty(HTMLMediaElement.prototype, 'currentSrc', { get() { return ''; } }));
  let videoRequests = 0, history = [], candidateFailure = false, candidate131Occupied = false, accountFailure = false;
  let savedTask, saveResponse, listMode = 'normal';
  const saveRequests = [], cropRequests = [];
  const page = await context.newPage(); page.on('pageerror', error => errors.push(error.message));
  await isolatePublicationPage(page, base);
  page.setDefaultTimeout(8500);
  const audit = async state => {
   const name = `publication-task-${width}-${state}`;
   audits.push(await auditPageUI(page, { name, screenshotDir: process.env.WT_MEDIA_BROWSER_EVIDENCE }));
   checks.push(`${width}: ${state} UI audit`);
  };
  const coverPng = await createFixtureCoverPng(page);
  const portraitPath = '/api/v1/file-resources/' + 'b'.repeat(64);
  await page.route('https://video.visual.invalid/**', route => route.fulfill({ status: 404, body: 'fixture media unavailable' }));
  await page.route('**/api/v1/**', async route => {
   const request = route.request(), url = new URL(request.url()), p = url.pathname;
   const send = data => route.fulfill({ json: { errcode: 0, message: 'ok', data } });
   let data;
   if (p === portraitPath && cropRequests.length) {
    return route.fulfill({ contentType: 'image/jpeg', body: cropRequests.at(-1).bytes });
   }
   if (p.includes('/file-resources/') || p.endsWith('/thumbnail')) {
    return route.fulfill({ contentType: 'image/png', body: coverPng });
   }
   if (p === '/api/v1/files/publication-cover-crop' && request.method() === 'POST') {
    const form = await new Response(request.postDataBuffer(), { headers: { 'content-type': request.headers()['content-type'] } }).formData();
    const file = form.get('file');
    cropRequests.push({ slot: form.get('slot'), key: form.get('draft_key'), bytes: Buffer.from(await file.arrayBuffer()) });
    return send({ id: '31', name: '竖版成片裁切', resource_path: portraitPath,
     metadata: { width: 540, height: 720, format: 'jpeg', origin_type: 'publication_crop' } });
   }
   if (p === '/api/v1/publication' && request.method() === 'POST' && saveResponse) {
    const input = request.postDataJSON();
    saveRequests.push(input);
    const status = await saveResponse;
    if (status !== 200) return route.fulfill({ status, json: { errcode: 18001, message: '模拟保存失败', data: null } });
    savedTask = { ...task, ...input, id: '4', revision: '1', status: 'pending', current_attempt_id: null, execution_stage: null,
     attempt_count: 0, accepted_at: null, allowed_actions: ['start'] };
    return send(savedTask);
   }
   if (request.method() !== 'GET') { writes.push({ path: p, body: request.postDataJSON() }); return route.fulfill({ json: { errcode: 18001, message: '视觉走查不写入真实任务', data: null } }); }
   if (p === '/api/v1/auth/me') data = { id: '1', username: 'operator01', nickname: '走查用户', role: 'operator', category_ids: ['1'] };
   else if (p.endsWith('/categories')) data = [{ id: '1', name: '游戏', enabled: true }];
   else if (p === '/api/v1/publication') {
    check(`${width}: default page size`, url.searchParams.get('page_size') === '10');
    if (listMode === 'error' || listMode === 'forbidden') {
     return route.fulfill({ status: listMode === 'forbidden' ? 403 : 503,
      json: { errcode: 18001, message: '模拟列表暂不可读', data: null } });
    }
    const items = listMode === 'empty' || url.searchParams.get('search') === '无匹配任务' ? [] : savedTask ? [savedTask, task] : [task];
    data = { items, total: items.length, summary: { all: items.length, awaiting_human: 0, running: 0, uncertain: 0 } };
   }
   else if (p.endsWith('/platform-rules')) data = { revision: '1', platforms: [{ platform: 'baidu', enabled: true }] };
   else if (p.endsWith('/attempt')) data = history;
   else if (p === '/api/v1/publication/output') {
    if (candidateFailure) return route.fulfill({ status: 503, json: { errcode: 18006, message: '模拟成片占用查询失败', data: null } });
    data = { items: [{ ...output, id: '129', occupied: true }, { ...output, id: '130', occupied: true }, { ...pickableOutput, occupied: candidate131Occupied }], total: 3, page: 1, page_size: 10 };
   }
   else if (p === '/api/v1/publication/3') data = task;
   else if (p === '/api/v1/media-accounts/9') {
    if (accountFailure) return route.fulfill({ status: 503, json: { errcode: 10001, message: '账号信息暂时不可读', data: null } });
    data = account;
   }
   else if (p === '/api/v1/browser-profiles') { check(`${width}: summary queries only bound profile`, url.searchParams.get('id') === '8'); data = [{ id: '8', user_id: '1', bit_profile_id: 'bit-8', bit_name: '走查绑定窗口', bit_group_name: '运营分组', enabled: true, local_state: 'active' }]; }
   else if (p.endsWith('/media-accounts')) data = { items: [account], total: 1 };
   else if (p.endsWith('/video-url')) {
    videoRequests++;
    if (videoRequests === 1) return route.fulfill({ status: 503, json: { errcode: 10001, message: '测试视频暂不可读', data: null } });
    data = { url: 'https://video.visual.invalid/preview.mp4' };
   }
   else if (p === '/api/v1/compose-outputs/130') data = { output };
   else if (p === '/api/v1/compose-outputs/131') data = { output: pickableOutput };
   else if (p.endsWith('/compose-outputs')) data = { items: [output], total: 1 };
   else if (p === '/api/v1/image-asset') data = { items: imageAssets, total: imageAssets.length };
   else if (p.endsWith('/files')) data = { items: [cover], total: 1 };
   else data = { items: [], total: 0 };
   await send(data);
  });
  await page.goto(base + '/publish', { waitUntil: 'domcontentloaded', timeout: 30_000 });
  await page.getByRole('heading', { name: '发布任务', exact: true }).waitFor({ timeout: 30_000 });
  const titleNode = page.locator('.publication-content strong');
  await titleNode.waitFor();
  check(`${width}: title ellipsis and full text on hover`, await titleNode.getAttribute('title') === title && await titleNode.evaluate(node => node.scrollWidth > node.clientWidth && getComputedStyle(node).textOverflow === 'ellipsis' && node.parentElement.clientWidth <= node.closest('td').clientWidth));
  await page.getByRole('button', { name: '走查账号', exact: true }).click();
  const accountSummary = page.getByRole('dialog', { name: '账号信息', exact: true });
  await accountSummary.getByText('走查绑定窗口', { exact: true }).waitFor();
  check(`${width}: account summary shows UID and login`, await accountSummary.getByText('123456789', { exact: true }).isVisible() && await accountSummary.getByText('登录正常', { exact: true }).isVisible());
  check(`${width}: web explains disabled browser action`, await accountSummary.getByRole('button', { name: '打开窗口', exact: true }).count() === 0 && await accountSummary.getByText('请在起飞桌面端操作浏览器窗口', { exact: true }).isVisible());
  await audit('account-summary');
  await accountSummary.getByRole('button', { name: '关闭', exact: true }).click(); await accountSummary.waitFor({ state: 'hidden' });
  const h = await style(page.locator('.resource-page-header h1'), ['fontSize', 'fontWeight']);
  check(`${width}: list heading`, h.fontSize === '24px' && h.fontWeight === '500');
  const th = await style(page.locator('.t-table__header th').first(), ['fontSize', 'backgroundColor']);
  check(`${width}: table typography`, th.fontSize === '13px');
  check(`${width}: no viewport overflow`, await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await audit('list');
  const badge = page.locator('.wt-resource-table tbody .resource-status-badge');
  const listScrollLeft = await badge.evaluate(node => node.closest('.t-table__content').scrollLeft);
  await badge.scrollIntoViewIfNeeded();
  const status = await badge.evaluate(node => {
   const { left, right } = node.getBoundingClientRect();
   const scroller = node.closest('.t-table__content');
   const bounds = scroller.getBoundingClientRect();
   return { visible: left >= bounds.left - 1 && right <= Math.min(bounds.right, innerWidth) + 1, scrollLeft: scroller.scrollLeft };
  });
  check(`${width}: fixture status badge is inside the visible table viewport`, status.visible);
  if (status.scrollLeft !== listScrollLeft) {
   await audit('list-status');
   await badge.evaluate((node, position) => { node.closest('.t-table__content').scrollLeft = position; }, listScrollLeft);
  }
  if (width >= 1024) {
   const timestamp = page.locator('.publication-created-time');
   const geometry = await timestamp.evaluate(async node => {
    const cell = node.closest('td'), table = node.closest('.t-table__content');
    const operation = cell.parentElement.querySelector('.t-table__cell--fixed-right');
    const initial = table.scrollLeft, operationRight = operation.getBoundingClientRect().right;
    table.scrollLeft = table.scrollWidth;
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    const text = document.createRange();
    text.selectNodeContents(node);
    const fragments = [...text.getClientRects()];
    const viewport = table.getBoundingClientRect(), bounds = cell.getBoundingClientRect();
    const left = Math.max(viewport.left, bounds.left, 0), right = Math.min(viewport.right, bounds.right, innerWidth);
    const visible = fragments.length === 1 && fragments.every(rect => rect.left >= left - 1 && rect.right <= right + 1 &&
     [rect.left + 1, (rect.left + rect.right) / 2, rect.right - 1].every(x =>
      cell.contains(document.elementFromPoint(x, (rect.top + rect.bottom) / 2))));
    return { initial, visible, text: node.textContent.trim(), scrollLeft: table.scrollLeft, limit: table.scrollWidth - table.clientWidth,
     operationDrift: Math.abs(operationRight - operation.getBoundingClientRect().right) };
   });
   assert.match(geometry.text, /\d{4}\/\d{1,2}\/\d{1,2}\s\d{2}:\d{2}/);
   check(`${width}: creation time is fully visible at the right scroll limit (${JSON.stringify(geometry)})`,
    geometry.limit > 0 && Math.abs(geometry.scrollLeft - geometry.limit) <= 1 && geometry.visible);
   check(`${width}: operation column remains fixed`, geometry.operationDrift <= 1);
   await audit('list-right-edge');
   await timestamp.evaluate((node, initial) => { node.closest('.t-table__content').scrollLeft = initial; }, geometry.initial);
  }
  await page.getByRole('button', { name: '快速发布', exact: true }).click();
  await page.getByRole('heading', { name: '快速发布', exact: true }).waitFor();
  const footerBoundary = async () => page.locator('.resource-detail-page__footer').evaluate(node => {
    const footer = node.getBoundingClientRect(), aside = document.querySelector('.app-aside').getBoundingClientRect();
    return { left: footer.left, sidebarRight: aside.right, bottom: footer.bottom, viewportHeight: innerHeight };
  });
  const checkFooter = async () => page.locator('footer[aria-label="页面操作"]').evaluate(footer => {
    const returned = footer.querySelector('.resource-detail-page__back').getBoundingClientRect();
    const button = footer.querySelector('.resource-detail-page__actions button:last-of-type');
    const bounds = footer.getBoundingClientRect(), style = getComputedStyle(footer);
    return Math.abs(returned.left - bounds.left - parseFloat(style.paddingLeft)) < 1
      && (!button || Math.abs(bounds.right - button.getBoundingClientRect().right - parseFloat(style.paddingRight)) < 1);
  });
  check(`${width}: create footer back left, actions right`, await checkFooter());
  const expanded = await footerBoundary();
  check(`${width}: page footer never covers sidebar`, expanded.left >= expanded.sidebarRight - 1);
  if (width > 600) {
    await page.locator('.topbar .t-button').first().click();
    await page.waitForFunction(() => document.querySelector('.app-aside').getBoundingClientRect().width < 70);
    await page.waitForFunction(() => Math.abs(document.querySelector('.resource-detail-page__footer').getBoundingClientRect().left - document.querySelector('.app-aside').getBoundingClientRect().right) < 1);
    checks.push(`${width}: footer follows collapsed sidebar`);
    await page.locator('.topbar .t-button').first().click();
    await page.waitForFunction(() => document.querySelector('.app-aside').getBoundingClientRect().width > 240);
    await page.waitForFunction(() => Math.abs(document.querySelector('.resource-detail-page__footer').getBoundingClientRect().left - document.querySelector('.app-aside').getBoundingClientRect().right) < 1);
    checks.push(`${width}: footer follows expanded sidebar`);
  }
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await page.getByText('请选择发布类目、账号和成片', { exact: true }).waitFor();
  await audit('quick-publish-validation');
  check(`${width}: empty creation stays in form`, await page.getByRole('heading', { name: '快速发布', exact: true }).isVisible());
  await page.locator('[aria-label="发布类目"]').click();
  await page.locator('.t-select-option').filter({ hasText: /^游戏$/ }).click();
  await page.getByRole('button', { name: '选择', exact: true }).click();
  const accountPicker = page.getByRole('dialog', { name: '选择发布账号', exact: true }); await accountPicker.waitFor();
  await accountPicker.getByRole('button', { name: '走查账号', exact: true }).waitFor();
  await audit('account-picker');
  await accountPicker.getByRole('button', { name: '走查账号', exact: true }).click();
  await accountSummary.getByText('走查绑定窗口', { exact: true }).waitFor();
  check(`${width}: viewing a candidate keeps picker and does not select`, await accountPicker.isVisible() && await page.locator('input[placeholder="请选择发布账号"]').inputValue() === '');
  await page.keyboard.press('Escape'); await accountSummary.waitFor({ state: 'hidden' });
  await page.waitForFunction(() => document.activeElement?.textContent?.trim() === '走查账号');
  checks.push(`${width}: nested summary restores candidate focus`);
  await accountPicker.getByRole('button', { name: '选择', exact: true }).click(); await accountPicker.waitFor({ state: 'hidden' });
  accountFailure = true;
  await page.getByRole('button', { name: '查看账号信息', exact: true }).click();
  await accountSummary.getByText('账号信息暂时不可读', { exact: true }).waitFor();
  check(`${width}: failed account read disables opening`, await accountSummary.getByRole('button', { name: '打开窗口', exact: true }).count() === 0);
  accountFailure = false;
  await accountSummary.getByRole('button', { name: '重新读取', exact: true }).click();
  await accountSummary.getByText('走查绑定窗口', { exact: true }).waitFor();
  await accountSummary.getByRole('button', { name: '关闭', exact: true }).click(); await accountSummary.waitFor({ state: 'hidden' });
  check(`${width}: viewing selected account preserves selection`, await page.locator('input[placeholder="请选择发布账号"]').inputValue() === '走查账号');
  await page.getByRole('button', { name: '选择成片', exact: true }).click();
  const outputPicker = page.getByRole('dialog', { name: '选择成片', exact: true }); await outputPicker.waitFor();
  const outputRow = id => outputPicker.locator('tbody tr').filter({ has: page.locator('td').filter({ hasText: new RegExp(`^${id}$`) }) });
  for (const id of ['129', '130']) {
   await outputRow(id).getByText('该成片已被当前平台的任务占用', { exact: true }).waitFor();
   check(`${width}: occupied output ${id} cannot be selected`, await outputRow(id).getByRole('button', { name: '选择', exact: true }).count() === 0);
  }
  check(`${width}: unoccupied output 131 is selectable`, await outputRow('131').getByRole('button', { name: '选择', exact: true }).count() === 1);
  await audit('output-picker');
  candidate131Occupied = true;
  await outputPicker.getByRole('button', { name: '查询', exact: true }).click();
  await outputRow('131').getByText('该成片已被当前平台的任务占用', { exact: true }).waitFor();
  check(`${width}: new task occupancy removes output 131 choice`, await outputRow('131').getByRole('button', { name: '选择', exact: true }).count() === 0);
  candidateFailure = true;
  await outputPicker.getByRole('button', { name: '查询', exact: true }).click();
  await outputPicker.locator('.feedback-alert').getByText('模拟成片占用查询失败', { exact: true }).waitFor();
  check(`${width}: failed occupancy query exposes no candidate choice`, await outputPicker.getByRole('button', { name: '选择', exact: true }).count() === 0);
  await audit('occupied-output-query');
  await assertOverlayClosed(page, {
   name: `publication-task-${width}-occupied-output-query`,
   overlay: outputPicker,
   close: () => outputPicker.getByRole('button', { name: '关闭选择成片', exact: true }).click(),
  });
  checks.push(`${width}: failed occupancy feedback stays in candidate picker`);
  await page.getByRole('button', { name: '返回', exact: true }).click();
  const discardCreation = page.locator('.resource-feedback-dialog'); await discardCreation.waitFor();
  await discardCreation.getByRole('button', { name: '保存并返回', exact: true }).click(); await discardCreation.waitFor({ state: 'hidden' });
  await page.getByRole('heading', { name: '发布任务', exact: true }).waitFor();
  await page.getByRole('button', { name: '高级筛选', exact: false }).click();
  await page.locator('#publication-advanced').waitFor();
  await page.getByRole('button', { name: '详情', exact: true }).click();
  await page.getByRole('heading', { name: '发布任务详情', exact: true }).waitFor();
  await page.locator('.resource-descriptions').first().waitFor();
  await page.getByRole('button', { name: '走查账号', exact: true }).click();
  await accountSummary.getByText('走查绑定窗口', { exact: true }).waitFor();
  await accountSummary.getByRole('button', { name: '关闭', exact: true }).click(); await accountSummary.waitFor({ state: 'hidden' });
  check(`${width}: account summary returns to task detail`, await page.getByRole('heading', { name: '发布任务详情', exact: true }).isVisible());
  check(`${width}: detail only returns to list`, await page.locator('.resource-detail-page__footer button').allTextContents().then(labels => labels.length === 1 && labels[0].trim() === '返回'));
  check(`${width}: detail with no business actions has return on the left`, await checkFooter());
  check(`${width}: progress refreshes automatically without a manual button`, await page.getByRole('button', { name: '刷新执行进度', exact: true }).count() === 0);
  check(`${width}: shared detail fields`, await page.locator('.resource-descriptions').count() === 3);
  if (width < 600) {
   const compact = page.locator('.resource-descriptions').first();
   const bounds = await compact.evaluate(node => {
    const value = node.querySelector('.t-descriptions__content');
    return { sectionRight: node.getBoundingClientRect().right, valueRight: value.getBoundingClientRect().right, valueWidth: value.getBoundingClientRect().width, columns: node.dataset.columns };
   });
   check(`${width}: compact fields stay in one column (${JSON.stringify(bounds)})`,
    bounds.columns === '1' && bounds.valueWidth > 0 && bounds.valueRight <= bounds.sectionRight + 1);
  }
  await page.locator('.content-area').evaluate(node => { node.scrollTop = 0; });
  await page.screenshot({ path: path.join(evidence, `${width}-detail.png`), fullPage: true });
  await page.getByRole('button', { name: '预览最终发布封面', exact: true }).click();
  const preview = page.getByRole('dialog', { name: '发布封面预览', exact: true });
  await preview.waitFor(); await audit('cover-preview');
  await preview.getByRole('button', { name: '关闭发布封面预览', exact: true }).click(); await preview.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '返回', exact: true }).click();
  const execute = page.getByRole('button', { name: '执行', exact: true });
  check(`${width}: execution is a list text action`, await execute.evaluate(node => node.classList.contains('t-button--variant-text')));
  check(`${width}: list actions use 32px controls`, await execute.evaluate(node => getComputedStyle(node).height === '32px'));
  task.revision = '3';
  await execute.click();
  await page.getByText('任务内容或状态已变化，请核对更新后的列表再操作', { exact: true }).waitFor();
  check(`${width}: stale execution cannot authorize unseen content`, writes.length === 0 && await page.locator('.resource-feedback-dialog').count() === 0);
  await execute.click();
  const executionConfirm = page.locator('.resource-feedback-dialog'); await executionConfirm.waitFor();
  await audit('execution-confirmation');
  await executionConfirm.getByRole('button', { name: '取消', exact: true }).click(); await executionConfirm.waitFor({ state: 'hidden' });
  check(`${width}: cancelled execution performs no write`, writes.length === 0);
  await page.getByRole('button', { name: '编辑', exact: true }).click();
  await page.getByRole('heading', { name: '编辑发布内容', exact: true }).waitFor();
  const description = page.locator('[aria-label="发布标题"] textarea');
  await description.fill('返回资源选择弹窗后应保留这段输入');
  check(`${width}: no extra confirmation checkbox`, await page.getByText(/已核对当前文案、封面和声明/).count() === 0);
  await page.getByRole('button', { name: '预览成片', exact: true }).click();
  const videoDialog = page.getByRole('dialog', { name: '成片预览', exact: true }); await videoDialog.waitFor();
  await videoDialog.getByText('测试视频暂不可读', { exact: true }).waitFor();
  check(`${width}: video error is recoverable`, await videoDialog.getByRole('button', { name: '重试预览', exact: true }).isVisible());
  await videoDialog.getByRole('button', { name: '重试预览', exact: true }).click();
  await videoDialog.locator('.feedback-alert').getByText('视频暂时无法读取，请重试预览', { exact: true }).waitFor();
  check(`${width}: media load failure can renew preview URL`, videoRequests === 2 && await videoDialog.getByRole('button', { name: '重试预览', exact: true }).isVisible());
  await audit('video-preview-error');
  await assertOverlayClosed(page, {
   name: `publication-task-${width}-video-preview-error`,
   overlay: videoDialog,
   close: () => videoDialog.getByRole('button', { name: '关闭成片预览', exact: true }).click(),
  });
  checks.push(`${width}: media preview feedback stays in preview`);
  check(`${width}: video preview preserves input`, await description.inputValue() === '返回资源选择弹窗后应保留这段输入');
  const label = await style(page.locator('.quick-block label').first(), ['fontSize', 'fontWeight']);
  check(`${width}: form label`, label.fontSize === '14px' && label.fontWeight === '400');
  const backStyle = await style(page.locator('.resource-detail-page__back'), ['backgroundColor']);
  check(`${width}: solid secondary action`, backStyle.backgroundColor !== 'rgba(0, 0, 0, 0)' && backStyle.backgroundColor !== 'rgb(255, 255, 255)');
  const coverPanel = page.getByTestId('publication-cover-panel');
  await coverPanel.getByRole('button', { name: '从图片库更换', exact: true }).first().click();
  const picker = page.getByRole('dialog', { name: '选择发布封面', exact: true }); await picker.waitFor();
  const imageOption = picker.getByRole('button', { name: /走查封面/ });
  await imageOption.getByText(/1280 × 720.*游戏/).waitFor();
  const grid = picker.locator('.publication-image-grid');
  await grid.locator('img').first().waitFor();
  check(`${width}: picker renders image cards instead of rows`, await grid.getByRole('button').count() === 5 &&
   await picker.getByRole('table').count() === 0);
  if (width >= 1024) {
   const cards = await grid.getByRole('button').evaluateAll(nodes => nodes.map(node => node.offsetTop));
   assert.ok(cards.filter(top => top === cards[0]).length >= 4);
   assert.ok(Math.abs((await picker.boundingBox()).width - 960) <= 1);
  }
  await audit('cover-picker');
  await picker.getByRole('button', { name: '关闭选择发布封面', exact: true }).click(); await picker.waitFor({ state: 'hidden' });
  check(`${width}: picker preserves input`, await description.inputValue() === '返回资源选择弹窗后应保留这段输入');
  await page.locator('.content-area').evaluate(node => { node.scrollTop = node.scrollHeight; });
  const footerTop = (await page.locator('.resource-detail-page__footer').boundingBox()).y;
  const lastField = await page.locator('[aria-label="预约公开时间"]').first().boundingBox();
  check(`${width}: footer leaves last field readable`, lastField.y + lastField.height <= footerTop);
  await page.locator('.content-area').evaluate(node => { node.scrollTop = 0; });
  await audit('editor');
  check(`${width}: editor no viewport overflow`, await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await page.getByRole('button', { name: '返回', exact: true }).click();
  const confirm = page.locator('.resource-feedback-dialog').filter({ hasText: '当前修改尚未保存' }); await confirm.waitFor();
  await confirm.getByRole('button', { name: '离开', exact: true }).click();
  await page.getByRole('heading', { name: '发布任务', exact: true }).waitFor();
  check(`${width}: list context retained`, await page.locator('#publication-advanced').isVisible());
  task.status = 'failed';
  await page.getByRole('button', { name: '查询', exact: true }).click();
  const retry = page.getByRole('button', { name: '重试', exact: true });
  await retry.waitFor();
  task.revision = '4';
  await retry.click();
  await page.getByText('任务内容或状态已变化，请核对更新后的列表再操作', { exact: true }).waitFor();
  check(`${width}: stale retry requires rereading task`, writes.length === 0 && await page.locator('.resource-feedback-dialog').count() === 0);
  await retry.click();
  const retryConfirm = page.locator('.resource-feedback-dialog'); await retryConfirm.waitFor();
  await retryConfirm.getByRole('button', { name: '取消', exact: true }).click(); await retryConfirm.waitFor({ state: 'hidden' });
  check(`${width}: retry uses list and cancellation performs no write`, writes.length === 0);
  task.status = 'uncertain';
  task.current_attempt_id = '3';
  await page.getByRole('button', { name: '查询', exact: true }).click();
  await page.getByRole('button', { name: '补录结果', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '补录结果', exact: true }); await recovery.waitFor();
  check(`${width}: recovery uses the shared date picker`, await recovery.locator('.resource-date-time').count() === 1 && await recovery.locator('input[type="datetime-local"]').count() === 0);
  await recovery.getByRole('button', { name: '保存', exact: true }).click();
  await recovery.getByText('请输入作品链接', { exact: true }).waitFor();
  check(`${width}: verification preserves required validation`, writes.length === 0);
  const cancelStyle = await style(recovery.getByRole('button', { name: '取消', exact: true }), ['backgroundColor']);
  check(`${width}: verification uses scoped solid actions`, cancelStyle.backgroundColor !== 'rgba(0, 0, 0, 0)');
  await audit('verification');
  await assertOverlayClosed(page, {
   name: `publication-task-${width}-verification`,
   overlay: recovery,
   close: () => recovery.getByRole('button', { name: '取消', exact: true }).click(),
  });
  await page.getByRole('button', { name: '补录结果', exact: true }).click();
  await recovery.waitFor();
  check(`${width}: reopening verification clears field validation`, await recovery.getByText('请输入作品链接', { exact: true }).count() === 0);
  await recovery.getByRole('button', { name: '取消', exact: true }).click(); await recovery.waitFor({ state: 'hidden' });
  history = [
   { id: 'a', attempt_no: 1, status: 'completed', result_status: 'failed', stage: 'finished', started_at: task.created_at, finished_at: task.created_at, input_snapshot: { content: { description: '旧尝试独立快照', cover_file_id: '11' } }, steps: [] },
   { id: 'b', attempt_no: 2, status: 'completed', result_status: 'reviewing', stage: 'finished', started_at: task.created_at, finished_at: task.created_at, input_snapshot: { content: { description: '新尝试独立快照', cover_file_id: '12' } }, steps: [] },
  ];
  await page.getByRole('button', { name: '详情', exact: true }).click();
  await page.getByRole('heading', { name: '发布任务详情', exact: true }).waitFor();
  for (const [number, title] of [[1, '旧尝试独立快照'], [2, '新尝试独立快照']]) {
   await page.getByRole('button', { name: `查看第 ${number} 次执行详情`, exact: true }).click();
   const closeHistory = page.getByRole('button', { name: '关闭执行详情', exact: true }); await closeHistory.waitFor();
   await page.getByText(title, { exact: true }).waitFor();
   check(`${width}: history ${number} shows its frozen content`, await page.getByText(title, { exact: true }).count() === 1);
   check(`${width}: history ${number} fits viewport`, await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
   await audit(`attempt-${number}`);
   await closeHistory.click(); await closeHistory.waitFor({ state: 'hidden' });
  }
  await page.getByRole('button', { name: '返回', exact: true }).click();
  task.status = 'running';
  history = [{ ...history[1], status: 'running', result_status: null, finished_at: null, stage: 'preparing',
    steps: [{ at: task.created_at, report: { activity: 'download_video' } }] }];
  task.current_attempt_id = history[0].id;
  task.execution_stage = 'preparing';
  await page.getByRole('button', { name: '查询', exact: true }).click();
  await page.locator('tbody .resource-status-badge').filter({ hasText: /^执行中$/ }).waitFor();
  await page.getByRole('button', { name: '详情', exact: true }).click();
  await page.getByRole('button', { name: '查看第 2 次执行详情', exact: true }).click();
  const liveDrawer = page.getByRole('button', { name: '关闭执行详情', exact: true });
  await liveDrawer.waitFor();
  await liveDrawer.click(); await liveDrawer.waitFor({ state: 'hidden' });
  const liveProgress = page.locator('.publication-progress');
  await liveProgress.getByText('正在下载成片', { exact: true }).waitFor();
  check(`${width}: current activity and start time occupy the same row`, await liveProgress.locator(':scope > div').evaluateAll(nodes =>
    nodes.length === 2 && nodes[0].offsetTop === nodes[1].offsetTop && nodes[0].offsetLeft < nodes[1].offsetLeft));
  await audit('live-progress');
  await page.getByRole('button', { name: '查看第 2 次执行详情', exact: true }).click();
  await liveDrawer.waitFor();
  task.status = 'reviewing';
  task.accepted_at = '2026-11-18T06:00:01Z';
  history = [{ ...history[0], status: 'completed', result_status: 'reviewing', finished_at: task.created_at, stage: 'finished' }];
  await page.locator('.publication-attempt-detail .resource-status-badge').filter({ hasText: /^平台审核中$/ }).waitFor();
  check(`${width}: executing detail and open attempt drawer refresh automatically`, await liveDrawer.isVisible());
  await liveDrawer.click(); await liveDrawer.waitFor({ state: 'hidden' });
  check(`${width}: task detail reaches the latest result`, await page.locator('.resource-status-badge').filter({ hasText: /^平台审核中$/ }).count() >= 1);

  // Start a fresh form, save to the fixture, and leave both publish actions untouched.
  candidateFailure = candidate131Occupied = false;
  await page.goto(base + '/publish');
  await page.getByRole('button', { name: '快速发布', exact: true }).click();
  await page.locator('[aria-label="发布类目"]').click();
  await page.locator('.t-select-option:visible').getByText('游戏', { exact: true }).click();
  await page.getByRole('button', { name: '选择', exact: true }).click();
  await accountPicker.getByRole('button', { name: '选择', exact: true }).click();
  await page.getByRole('button', { name: '选择成片', exact: true }).click();
  await outputRow('131').getByRole('button', { name: '选择', exact: true }).click();
  await description.waitFor();
  assert.equal(await description.inputValue(), pickableOutput.material_title);
  await coverPanel.getByRole('radio', { name: '直接用图', exact: true }).waitFor();
  assert.equal(await coverPanel.locator('[aria-label="封面策略"]').count(), 1);
  assert.ok(await coverPanel.getByRole('radio', { name: '直接用图', exact: true }).isChecked());
  const portrait = coverPanel.getByTestId('publication-cover-portrait');
  const portraitImage = portrait.locator('img');
  await portraitImage.waitFor();
  await page.waitForFunction(() => document.querySelector('[data-testid="publication-cover-portrait"] img')?.naturalHeight === 720);
  assert.equal(await portraitImage.evaluate(image => image.naturalWidth), 540);
  assert.equal(cropRequests.length, 1, 'selecting a landscape-only output automatically uploads one portrait crop');
  assert.equal(cropRequests[0].slot, 'baidu-portrait');
  await audit('cover-direct');
  await page.locator('[aria-label="创作声明"]').click();
  await page.locator('.t-select-option:visible').getByText('无需声明', { exact: true }).click();
  const save = page.locator('.resource-detail-page__actions button').last();
  assert.equal((await save.innerText()).trim(), '保存');
  let releaseSave;
  saveResponse = new Promise(resolve => { releaseSave = resolve; });
  const saving = page.waitForRequest(request => request.url().endsWith('/api/v1/publication') && request.method() === 'POST');
  await save.click();
  await saving;
  try {
   assert.ok(await save.isDisabled());
   await page.keyboard.press('Enter');
   assert.equal(saveRequests.length, 1);
  } finally {
   releaseSave(422);
  }
  await page.getByText('模拟保存失败', { exact: false }).waitFor();
  assert.equal(await description.inputValue(), pickableOutput.material_title);
  await audit('save-rejected');
  saveResponse = Promise.resolve(200);
  await save.click();
  const ready = page.getByRole('dialog', { name: '任务已保存', exact: true });
  await ready.getByRole('button', { name: '立即发布', exact: true }).waitFor();
  assert.equal(saveRequests.length, 2);
  assert.equal(saveRequests[1].content.cover_file_id, '12');
  assert.equal(saveRequests[1].content.portrait_cover_file_id, '31');
  assert.equal(saveRequests[1].request_key, cropRequests[0].key);
  await audit('save-guide');
  await ready.getByRole('button', { name: width < 600 ? '关闭任务已保存' : '返回列表', exact: true }).click();
  await ready.waitFor({ state: 'hidden' });
  await page.getByRole('heading', { name: '发布任务', exact: true }).waitFor();
  await page.reload();
  await page.getByRole('row').filter({ hasText: pickableOutput.material_title }).waitFor();
  check(`${width}: saved task persists after reload without an execution request`, writes.length === 0);

  if (width >= 1024) {
   const empty = page.locator('.resource-empty-state');
   const taskHeaders = page.locator('.publication-task-table thead:visible').first().locator('th');
   const expectedHeaders = ['任务 ID', '发布内容', '平台 / 类目', '发布账号', '状态', '创建时间', '操作'];
   listMode = 'empty';
   await page.reload();
   await empty.getByRole('heading', { name: '暂无发布任务', exact: true }).waitFor();
   assert.deepEqual((await taskHeaders.allTextContents()).map(label => label.trim()), expectedHeaders);
   assert.equal(await page.getByRole('button', { name: '快速发布', exact: true }).count(), 1);
   await audit('list-empty');
   listMode = 'normal';
   const search = page.getByPlaceholder('发布标题 / 任务 ID');
   await search.fill('无匹配任务');
   await page.getByRole('button', { name: '查询', exact: true }).click();
   await empty.getByRole('heading', { name: '没有符合筛选条件的记录', exact: true }).waitFor();
   assert.deepEqual((await taskHeaders.allTextContents()).map(label => label.trim()), expectedHeaders);
   await audit('list-filtered-empty');
   await empty.getByRole('button', { name: '重置筛选', exact: true }).click();
   await page.getByRole('row').filter({ hasText: pickableOutput.material_title }).waitFor();
   assert.equal(await search.inputValue(), '');
   listMode = 'error';
   await page.reload();
   await empty.getByRole('heading', { name: '加载失败', exact: true }).waitFor();
   await audit('list-error');
   listMode = 'normal';
   await empty.getByRole('button', { name: '重试', exact: true }).click();
   await page.getByRole('row').filter({ hasText: pickableOutput.material_title }).waitFor();
   listMode = 'forbidden';
   await page.reload();
   await empty.getByRole('heading', { name: '无权查看', exact: true }).waitFor();
   assert.equal(await page.getByRole('button', { name: '快速发布', exact: true }).count(), 0);
   await audit('list-forbidden');
  }

  if (!fixtureBase) {
   await page.goto(base + '/files');
   await page.locator('.resource-filter-bar').waitFor();
   const sample = () => page.locator('.resource-filter-bar .t-button').evaluateAll(nodes => nodes.map(node => { const s = getComputedStyle(node); return [s.height, s.fontSize, s.backgroundColor, s.borderColor]; }));
   const after = await sample();
   const sheets = ['resource-form-actions.css', 'resource-list.css', 'resource-data-table.css'];
   await page.evaluate(names => { for (const node of document.querySelectorAll('style[data-vite-dev-id]')) if (names.some(name => node.dataset.viteDevId.endsWith('/' + name))) node.sheet.disabled = true; }, sheets);
   assert.deepEqual(await sample(), after, 'unmigrated files page must retain existing buttons');
  }
  await context.close();
 }
 assert.deepEqual(errors, []); assert.deepEqual(writes, []);
 await fs.writeFile(path.join(evidence, 'checks.json'), JSON.stringify({ base, fixtureOnly: true, checks, audits, pageErrors: errors, writes }, null, 2));
 console.log(`PASS task UI: ${checks.length} checks, ${audits.length} audits, ${errors.length} page errors, ${writes.length} unexpected writes`);
} finally { await browser.close(); await server?.close(); }

if (process.env.WT_MEDIA_CHECK_PROTOTYPE === '1') {
 await fs.mkdir(path.join(evidence, 'prototype'), { recursive: true });
 const prototype = await createServer({ root, cacheDir: path.join(evidence, '.vite-example'), configFile: path.join(root, 'vite.config.example.js'), server: { host: '127.0.0.1', port: 18768, strictPort: true, open: false } });
 try {
  await prototype.listen();
  const child = spawn(process.execPath, ['--test', 'example/proto/publishing-design/tests/commonVisual.browser.cjs', 'example/proto/publishing-design/tests/taskPages.browser.cjs'], { cwd: root, stdio: 'inherit', env: { ...process.env, EXAMPLE_URL: 'http://127.0.0.1:18768', SCREENSHOT_DIR: path.join(evidence, 'prototype') } });
  const code = await new Promise(resolve => child.on('exit', resolve));
  assert.equal(code, 0, 'existing common and task prototype regressions');
 } finally { await prototype.close(); }
}
