import assert from 'node:assert/strict';
import { createServer as createHttpServer } from 'node:http';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { before, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';
import { createServer } from 'vite';
import { assertOverlayClosed } from '../../../scripts/lib/uiAudit.mjs';
import { auditPageUI, isolateWorkPage, workFixtureOnly } from '../../../scripts/lib/workWalkthrough.mjs';

const root = fileURLToPath(new URL('../../../', import.meta.url));
const entry = 'virtual:replication-browser';
const source = `
  import { createApp, h } from 'vue';
  import { createRouter, createWebHistory, RouterView } from 'vue-router';
  import TDesign from 'tdesign-vue-next';
  import 'tdesign-vue-next/es/style/index.css';
  import '/src/styles/design-token.css';
  import '/src/shared/styles/resource-module.css';
  import '/src/shared/styles/resource-surfaces.css';
  import { cloudRoutes } from '/src/apps/cloud/router.ts';
  const children = cloudRoutes.find(route => route.path === '/').children;
  const routes = children.filter(route => ['WorkReplication', 'PublishBatches', 'Publish'].includes(route.name));
  const router = createRouter({ history: createWebHistory(), routes: [
    ...routes.map(route => ({ ...route, path: '/' + route.path })),
    { path: '/:pathMatch(.*)*', component: { render: () => h('p', '关联详情') } },
  ] });
  createApp({ render: () => h('main', { class: 'content-area', style: 'overflow:auto;height:calc(100vh - 16px)' }, [h(RouterView)]) })
    .use(router).use(TDesign).mount('#app');
`;
const taskId = '9007199254740993';
const sourceId = '9007199254740997';
const preset = { copywriting_style_id: 'guide', cover_mode: 'template', cover_template_id: '12' };
const coverPath = `/api/v1/file-access/31/22/${'a'.repeat(64)}`;
const firstItem = {
  id: '31', item_order: 1, media_account_id: '22', status: 'composed', title: 'AI 攻略标题',
  cover_url: coverPath, video_url: '/api/v1/compose-outputs/71/video-url',
  composite_output_id: '71', compose_task_id: '72',
};
const otherItem = { id: '32', item_order: 2, media_account_id: '23', status: 'compose_failed', error_message: '素材渲染失败' };
const baseTask = {
  id: taskId, operator_id: '9', revision: '10', name: '外部攻略复刻', mode: 'external', source_url: 'https://www.douyin.com/video/123',
  category_id: '5', platform: 'bilibili', compose_strategy_id: '11', content_preset: preset, created_at: '2026-12-08T00:00:00Z',
  material_id: '6', compose_batch_id: '7', target_count: 2, composed_count: 1, published_count: 0, has_exception: true,
  status: 'compose_partial', items: [firstItem, otherItem],
};

let base = process.env.WT_MEDIA_BROWSER_BASE_URL, browser;

before(async t => {
  if (!base) {
  const cacheDir = await mkdtemp(join(tmpdir(), 'wt-replication-vite-'));
  const server = createHttpServer();
  const vite = await createServer({
    root, cacheDir, server: { middlewareMode: true, hmr: { server } },
    plugins: [workFixtureOnly(), {
      name: 'replication-browser',
      resolveId(id) { if (id === entry) return `\0${id}`; },
      load(id) { if (id === `\0${entry}`) return source; },
      configureServer(server) {
        server.middlewares.use(async (req, res, next) => {
          const path = new URL(req.url, 'http://localhost').pathname;
          if (req.method !== 'GET' || !req.headers.accept?.includes('text/html')) return next();
          res.setHeader('Content-Type', 'text/html');
          res.end(await server.transformIndexHtml(path, `<div id="app"></div><script type="module" src="/@id/__x00__${entry}"></script>`));
        });
      },
    }],
  });
  server.on('request', vite.middlewares);
  t.after(async () => { server.close(); await vite.close(); await rm(cacheDir, { recursive: true, force: true }); });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  base = `http://127.0.0.1:${server.address().port}`;
  }
  browser = await chromium.launch({
    executablePath: process.env.WT_REPLICATION_CHROMIUM,
    channel: process.env.WT_MEDIA_BROWSER_CHANNEL || (process.env.WT_MEDIA_BROWSER_BASE_URL ? 'chrome' : undefined),
  });
  t.after(() => browser.close());
});

async function fixture(t, { actor = { role: 'operator', id: 9, team_id: 8 }, initialTask = baseTask, coverResponse, conflictTask, longList = false } = {}) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  t.after(() => page.context().close());
  page.setDefaultTimeout(30_000);
  const errors = [], calls = [];
  page.on('pageerror', error => errors.push(error.message));
  await isolateWorkPage(page, base);
  await page.route('https://preview.example.test/**', route => route.fulfill({ status: 200, contentType: 'video/mp4', body: '' }));
  let task = structuredClone(initialTask), attempts = 0, saveAttempts = 0, editAttempts = 0;
  await page.route('**/api/v1/**', async route => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.slice('/api/v1'.length), method = request.method();
    const body = request.headers()['content-type']?.includes('application/json') ? request.postDataJSON() : null;
    calls.push({ path, method, body, query: Object.fromEntries(url.searchParams) });
    const ok = data => route.fulfill({ json: { errcode: 0, data } });
    if (coverResponse && path.startsWith('/file-access/')) return route.fulfill(await coverResponse(path));
    const account = (id, info = {}) => ({ id, user_id: 9, team_id: 8, enabled: true, platform: 'bilibili', category_ids: [5],
      platform_account_id: `uid-${id}`, platform_name: `账号${id}`, identification_status: 'identified',
      browser_profile_id: '77', platform_login_status: 'normal', ...info });
    switch (path) {
      case '/auth/me': return ok(actor);
      case '/categories': return ok([{ id: '5', name: '测试游戏', type: 'game', enabled: true }]);
      case '/media-accounts': return ok({ total: 4, items: [account('21'), account('22'), account('23'), account('24', { user_id: 10 })] });
      case coverPath.slice('/api/v1'.length) + '/image':
        return route.fulfill({ contentType: 'image/webp', body: Buffer.from('fixture') });
      case '/compose-outputs/71/video-url': return ok({ url: 'https://preview.example.test/output.mp4' });
      case '/compose-strategies/11': return ok({ id: 11, name: '攻略策略' });
      case '/compose-strategies': return ok({ total: 1, items: [{ id: 11, category_id: 5, operator_id: 9, team_id: 8, name: '攻略策略', status: 'enabled' }] });
      case '/cover-template': return ok({ total: 3, items: [
        { id: '13', name: '旧方形封面', enabled: true, published_revision: 1, canvas_width: 1080, canvas_height: 1080, published_config: { width: 1080, height: 1080 }, platform_codes: ['baidu', 'bilibili'] },
        { id: '12', name: '攻略封面', enabled: true, published_revision: 1, canvas_width: 1920, canvas_height: 1080, published_config: { width: 1920, height: 1080 }, platform_codes: ['baidu', 'bilibili'] },
        { id: '14', name: '新版封面', enabled: true, published_revision: 1, canvas_width: 1200, canvas_height: 900, published_config: { width: 1200, height: 900 }, platform_codes: ['bilibili'] },
      ] });
      case '/image-asset': return ok({ total: 1, items: [
        { id: '91', name: '干净底图', enabled: true, allow_as_background: true, category_ids: ['5'] },
      ] });
      case '/publication/platform-rules': return ok({ revision: '2', platforms: [{ platform: 'bilibili', name: 'B站', enabled: true }, { platform: 'baidu', name: '百家号', enabled: true }, { platform: 'xiaohongshu', name: '小红书', enabled: false }] });
      case '/publication/copy-styles': return ok({ default_style: 'guide', styles: [{ key: 'guide', label: '攻略风格' }, { key: 'news', label: '资讯风格' }] });
      case `/work/${sourceId}`: return ok({ id: sourceId, title: '来源攻略', category_id: '5', platform: 'bilibili',
        media_account_id: '21', platform_account_uid: 'uid-21', operator_id: '9', publication_id: '56', tags: [{ tag: 'viral' }] });
      case '/publication/56': return ok({ content: { cover_render: { template_id: '12' } } });
      case '/publication': return ok({ total: 0, items: [] });
      case '/publication/77': return ok({ id: '77', batch_id: '88', operator_id: '9', media_account_id: '22',
        category_id: '5', platform: 'bilibili', status: 'published', resources: {}, content: { title: '复刻发布任务' } });
      case '/publication/77/attempt': return ok([]);
      case '/files': return ok({ id: 64 });
      case '/publication-batch/88': return ok({ id: '88', revision: '1', name: '关联发布批次', operator_id: '9',
        platform: 'bilibili', source_type: 'replication', configuration_status: 'ready', execution_status: task.status === 'publishing' ? 'running' : 'not_started',
        targets: [{ category_id: '5', target_count: 1 }], allowed_actions: task.status === 'publishing' ? [] : ['edit'], config: { candidates: [] },
        execution_setting: { concurrency_limit: 1, group_interval_seconds: 0, between_group_policy: 'pause_on_exception', exception_task_limit: 3 } });
      case '/publication-batch/88/record':
      case '/publication-batch/88/task':
      case '/publication/account':
      case '/publication/resource': return ok({ total: 0, items: [] });
      case '/work-replication':
        if (method === 'GET') {
          const { items, ...summary } = task;
          const rows = longList ? Array.from({ length: 20 }, (_, i) => i === 10 ? summary : { ...summary, id: String(i + 100), status: 'completed' }) : [summary];
          return ok({ total: 40, items: rows, page: Number(url.searchParams.get('page')), page_size: Number(url.searchParams.get('page_size')) });
        }
        if (++saveAttempts === 1) return route.abort('failed');
        task = { ...task, ...body, items: body.account_ids.map((id, i) => ({ id: String(i + 31), item_order: i + 1, media_account_id: id, status: body.start_immediately ? 'composing' : 'pending' })), status: body.start_immediately ? 'material_preparing' : 'pending' };
        return ok(task);
      case `/work-replication/${taskId}`:
        if (method === 'PUT') {
          editAttempts++;
          if (editAttempts === 1 && conflictTask) {
            task = conflictTask;
            return route.fulfill({ status: 409, json: { errcode: 1, message: '任务已更新' } });
          }
          task = { ...task, ...body, revision: conflictTask ? '13' : '11' };
          if (editAttempts === 1) return route.abort('failed');
        }
        return ok(task);
      case `/work-replication/${taskId}/retry-compose`:
        if (++attempts === 1) {
          task = { ...task, revision: '11', status: 'composing' };
          return route.abort('failed');
        }
        return ok(task);
      case `/work-replication/${taskId}/degrade-to-publish`:
        task = { ...task, revision: '11', status: 'publish_ready', publication_batch_id: '88', items: [firstItem, { ...otherItem, status: 'dropped' }] };
        return ok(task);
      case `/work-replication/${taskId}/publish`:
        task = { ...task, revision: '12', status: 'publishing', items: [{ ...firstItem, publication_task_id: '77', status: 'published', work_id: '57' }] };
        return ok(task);
      case `/work-replication/${taskId}/upload-material`:
      case `/work-replication/${taskId}/start`:
        task = { ...task, revision: '12', status: 'material_preparing', ...(body.file_id ? { uploaded_file_id: body.file_id } : {}) };
        return ok(task);
      default: return route.fulfill({ status: 404, json: { errcode: 1, message: path } });
    }
  });
  return { page, calls, errors, setTask: value => { task = value; }, visit: path => page.goto(new URL(path, base).href, { waitUntil: 'domcontentloaded', timeout: 60_000 }) };
}

const visible = locator => locator.waitFor({ state: 'visible' });

test('internal source prefill, locked platform, account exclusion, uncertain create replay, and legacy edit/start', async t => {
  const { page, calls, errors, setTask, visit } = await fixture(t);
  await visit(`/work-replication?source_work_id=${sourceId}`);
  const dialog = page.getByRole('dialog', { name: '一键复刻' });
  const sourceInput = dialog.locator('.replication-source-row input');
  await sourceInput.waitFor();
  assert.equal(await sourceInput.inputValue(), '来源攻略');
  assert.equal(await sourceInput.isDisabled(), true);
  assert.equal(await dialog.getByLabel('游戏类目').isDisabled(), true);
  assert.equal(await dialog.getByLabel('目标平台').isDisabled(), true);
  await visible(dialog.getByText('沿用原模板换字（攻略封面）', { exact: false }));
  await dialog.getByLabel('发布账号').click();
  await visible(page.locator('.t-select-option').getByText('账号22', { exact: true }));
  assert.equal(await page.locator('.t-select-option').getByText('账号21', { exact: true }).count(), 0);
  assert.equal(await page.locator('.t-select-option').getByText('账号24', { exact: true }).count(), 0);
  await page.locator('.t-select-option').getByText('账号22', { exact: true }).click();
  await dialog.getByText('业务配置', { exact: true }).click();
  await dialog.getByRole('button', { name: '开始复刻', exact: true }).click();
  await visible(dialog.getByText('保存结果待确认', { exact: false }));
  await dialog.getByRole('button', { name: '重试', exact: true }).click();
  await dialog.waitFor({ state: 'hidden' });
  await visible(page.getByText('已开始复刻', { exact: false }));
  await page.getByRole('button', { name: '详情', exact: true }).click();
  await visible(page.getByRole('heading', { name: '来源攻略' }));
  const creates = calls.filter(call => call.path === '/work-replication' && call.method === 'POST');
  assert.equal(creates.length, 2);
  assert.deepEqual(creates[0].body, creates[1].body);
  assert.equal(creates[0].body.source_work_id, sourceId);
  assert.equal(creates[0].body.start_immediately, true);
  assert.deepEqual(creates[0].body.account_ids, ['22']);
  assert.deepEqual(creates[0].body.content_preset, preset);
  setTask({ ...baseTask, name: '来源攻略', mode: 'internal', source_work_id: sourceId, source_url: '', status: 'pending', target_count: 1, items: [firstItem] });
  await visit(`/work-replication?replication_id=${taskId}`);
  await page.getByRole('button', { name: '编辑', exact: true }).click();
  await page.getByRole('dialog', { name: '编辑复刻任务' }).getByLabel('任务名称').fill('新的复刻名称');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await visible(page.getByText('保存结果待确认', { exact: false }));
  await page.getByRole('button', { name: '重试', exact: true }).click();
  await visible(page.getByRole('heading', { name: '新的复刻名称' }));
  const edits = calls.filter(call => call.method === 'PUT');
  assert.equal(edits.length, 2);
  assert.equal(edits[0].body.expected_revision, '10');
  assert.deepEqual(edits[0].body, edits[1].body);
  await page.getByRole('button', { name: '执行', exact: true }).click();
  await visible(page.getByText('素材准备中', { exact: true }));
  assert.equal(calls.find(call => call.path.endsWith('/start')).body.expected_revision, '11');
  assert.deepEqual(errors, []);
});

test('external editor validates source and account count before creating with direct cover default', async t => {
  const { page, calls, errors, visit } = await fixture(t);
  await visit('/work-replication');
  await page.getByRole('button', { name: '新增', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '新增复刻任务' });
  await dialog.getByRole('button', { name: '开始复刻', exact: true }).click();
  await visible(dialog.getByText('请输入抖音作品链接或短链接'));
  assert.equal(await dialog.getByLabel('作品链接').getAttribute('aria-invalid'), 'true');
  assert.equal(calls.find(call => call.method === 'POST'), undefined);
  await dialog.getByLabel('任务名称').fill('新的外部任务');
  await dialog.getByLabel('作品链接').fill('https://v.douyin.com/test/');
  await dialog.getByLabel('参考标题').fill('外部攻略');
  await dialog.getByLabel('游戏类目').click();
  await page.locator('.t-select-option').getByText('测试游戏', { exact: true }).click();
  await dialog.getByLabel('目标平台').click();
  await page.locator('.t-select-option').getByText('B站', { exact: true }).click();
  await visible(dialog.getByText('封面：直接用图', { exact: false }));
  await dialog.getByRole('button', { name: '开始复刻', exact: true }).click();
  await visible(dialog.getByText('请为每条目标成片选择一个不同的可用账号'));
  await dialog.getByLabel('发布账号').click();
  await page.locator('.t-select-option').getByText('账号21', { exact: true }).click();
  await dialog.getByText('业务配置', { exact: true }).click();
  await dialog.getByRole('button', { name: '开始复刻', exact: true }).click();
  await visible(dialog.getByText('保存结果待确认', { exact: false }));
  await dialog.getByRole('button', { name: '重试', exact: true }).click();
  await dialog.waitFor({ state: 'hidden' });
  await visible(page.getByText('已开始复刻', { exact: false }));
  await visible(page.getByRole('heading', { name: '复刻任务' }));
  await visible(page.getByText('新的外部任务', { exact: true }));
  const saved = calls.find(call => call.path === '/work-replication' && call.method === 'POST').body;
  assert.equal(saved.mode, 'external');
  assert.equal(saved.source_url, 'https://v.douyin.com/test/');
  assert.equal(saved.reference_title, '外部攻略');
  assert.equal(saved.source_work_id, undefined);
  assert.equal(saved.start_immediately, true);
  assert.deepEqual(saved.content_preset, { copywriting_style_id: 'guide', cover_mode: 'direct' });
  assert.deepEqual(errors, []);
});

test('filtered page, failure preview, and exact retry after readback advances the revision', async t => {
  const { page, calls, errors, visit } = await fixture(t);
  await visit('/work-replication?keyword=攻略&page=2');
  await page.getByRole('button', { name: '详情', exact: true }).click();
  await visible(page.getByText('合成缺量', { exact: true }));
  await page.getByRole('button', { name: '预览成片' }).click();
  await visible(page.locator('video'));
  assert.equal(await page.locator('video').getAttribute('src'), 'https://preview.example.test/output.mp4');
  assert.ok(calls.some(call => call.path === coverPath.slice('/api/v1'.length) + '/image'));
  assert.ok(calls.some(call => call.path === '/compose-outputs/71/video-url'));
  await page.getByRole('button', { name: '关闭成片预览' }).click();
  await page.getByRole('button', { name: '重试合成', exact: true }).click();
  await visible(page.getByText('合成与配内容中', { exact: true }));
  await page.getByRole('button', { name: '核实结果' }).click();
  await visible(page.getByText('任务已提交', { exact: true }));
  const retries = calls.filter(call => call.path.endsWith('/retry-compose'));
  assert.equal(retries.length, 2);
  assert.deepEqual(retries[0].body, retries[1].body);
  assert.equal(retries[0].body.item_id, '32');
  await page.getByRole('button', { name: '返回', exact: true }).click();
  await visible(page.getByRole('heading', { name: '复刻任务' }));
  assert.equal(new URL(page.url()).searchParams.get('page'), '2');
  assert.equal(new URL(page.url()).searchParams.get('keyword'), '攻略');
  assert.deepEqual(errors, []);
});

test('degrade preserves target, publish and linked task destinations, read-only team view', async t => {
  const { page, calls, errors, visit } = await fixture(t);
  await visit('/work-replication?keyword=攻略&page=2');
  await page.getByRole('button', { name: '详情', exact: true }).click();
  await page.getByRole('button', { name: '按现有 1 条发布', exact: true }).click();
  await page.locator('.resource-feedback-dialog').getByRole('button', { name: '降量发布', exact: true }).click();
  await visible(page.getByText('待确认发布', { exact: true }));
  await page.getByRole('link', { name: '批量调整内容', exact: true }).click();
  await visible(page.locator('button[aria-description="返回复刻任务"]'));
  assert.equal(new URL(page.url()).searchParams.get('view'), 'edit');
  await page.locator('button[aria-description="返回复刻任务"]').click();
  await visible(page.getByRole('heading', { name: baseTask.name }));
  assert.equal(new URL(page.url()).searchParams.get('replication_id'), taskId);
  assert.equal(new URL(page.url()).searchParams.get('keyword'), '攻略');
  assert.equal(new URL(page.url()).searchParams.get('page'), '2');
  await page.getByRole('button', { name: '确认发布', exact: true }).click();
  await page.locator('.resource-feedback-dialog').getByRole('button', { name: '发布', exact: true }).click();
  await visible(page.getByRole('link', { name: '去处理', exact: true }));
  const taskLink = new URL(await page.getByRole('link', { name: '发布任务 77' }).getAttribute('href'), page.url());
  assert.equal(taskLink.searchParams.get('from_batch'), '88');
  assert.equal(taskLink.searchParams.get('publication_id'), '77');
  assert.equal(await page.getByRole('link', { name: '作品 57' }).getAttribute('href'), '/work?work_id=57');
  assert.equal(calls.find(call => call.path.endsWith('/publish')).body.expected_revision, '11');
  assert.deepEqual(errors, []);
  const readonly = await fixture(t, { actor: { id: 8, role: 'senior_operator', team_id: 8 } });
  await readonly.visit(`/work-replication?replication_id=${taskId}`);
  await visible(readonly.page.getByRole('button', { name: '按现有 1 条发布', exact: true }));
  assert.equal(await readonly.page.getByRole('button', { name: '按现有 1 条发布', exact: true }).isDisabled(), true);
  assert.deepEqual(readonly.errors, []);
});

test('material upload sends the returned file reference and revision', async t => {
  const { page, calls, errors, visit } = await fixture(t, { initialTask: { ...baseTask, status: 'material_failed', error_message: '来源已过期' } });
  await visit(`/work-replication?replication_id=${taskId}`);
  await page.getByRole('button', { name: '上传素材', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '上传素材' });
  await dialog.locator('input[type=file]').setInputFiles({ name: 'sample.mp4', mimeType: 'video/mp4', buffer: Buffer.from('fixture') });
  await dialog.getByRole('button', { name: '上传素材', exact: true }).click();
  await visible(page.getByText('素材准备中', { exact: true }));
  assert.equal(calls.filter(call => call.path === '/files').length, 1);
  assert.deepEqual(calls.find(call => call.path.endsWith('/upload-material')).body,
    { expected_revision: '10', request_key: calls.find(call => call.path.endsWith('/upload-material')).body.request_key, file_id: '64' });
  assert.deepEqual(errors, []);
});


test('failed cover loads recover on a new grant and in-place cover edits refresh the preview', async t => {
  const renewed = coverPath.replace('/22/', '/23/');
  const newerGrant = coverPath.replace('/22/', '/24/');
  const replaced = coverPath.replace('/22/', '/25/');
  const initialTask = { ...baseTask, status: 'publish_ready', publication_batch_id: '88', items: [{ ...firstItem, cover_version: 'old' }] };
  const pixel = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aTXcAAAAASUVORK5CYII=', 'base64');
  let finishRenewed;
  const renewal = new Promise(resolve => { finishRenewed = resolve; });
  t.after(() => finishRenewed());
  const { page, calls, setTask, errors, visit } = await fixture(t, { initialTask, coverResponse: async path => {
    if (path.includes('/31/22/')) return { status: 403, json: { errcode: 1, message: '授权已过期' } };
    if (path.includes('/31/23/')) await renewal;
    return { status: 200, contentType: 'image/png', body: pixel };
  } });
  await page.clock.install();
  const responseFor = grant => page.waitForResponse(response => new URL(response.url()).pathname === `${grant}/image`);
  const expired = responseFor(coverPath);
  await visit(`/work-replication?replication_id=${taskId}`);
  assert.equal((await expired).status(), 403);
  setTask({ ...initialTask, items: [{ ...initialTask.items[0], cover_url: renewed }] });
  const active = page.waitForRequest(request => new URL(request.url()).pathname === `${renewed}/image`);
  const retried = responseFor(renewed);
  await page.clock.fastForward(10_100);
  await active;
  setTask({ ...initialTask, items: [{ ...initialTask.items[0], cover_url: newerGrant, title: '更新授权后的标题' }] });
  const refreshed = page.waitForResponse(response => new URL(response.url()).pathname.endsWith(`/work-replication/${taskId}`) && response.request().method() === 'GET');
  await page.clock.fastForward(10_100);
  assert.equal((await (await refreshed).json()).data.items[0].cover_url, newerGrant);
  await visible(page.getByText('更新授权后的标题'));
  assert.equal(calls.filter(call => call.path.includes('/31/24/')).length, 0);
  finishRenewed();
  assert.equal((await retried).status(), 200);
  await visible(page.locator('.replication-cover img'));
  setTask({ ...initialTask, revision: '11', items: [{ ...initialTask.items[0], cover_url: replaced, cover_version: 'new' }] });
  const changed = responseFor(replaced);
  await page.clock.fastForward(10_100);
  assert.equal((await changed).status(), 200);
  await visible(page.locator('.replication-cover img'));
  assert.deepEqual(errors, []);
});


test('409 reload replaces the whole draft before saving again and uses a plain number input', async t => {
  const initialTask = { ...baseTask, status: 'pending', target_count: 1, items: [firstItem] };
  const latest = { ...initialTask, revision: '12', name: '服务器最新任务', source_url: 'https://www.douyin.com/video/987',
    reference_title: '服务器参考标题', target_count: 2, items: [{ ...otherItem, item_order: 2 }, { ...firstItem, item_order: 1, media_account_id: '21' }],
    content_preset: { cover_mode: 'template', cover_template_id: '14', copywriting_style_id: 'news' } };
  const { page, calls, errors, visit } = await fixture(t, { initialTask, conflictTask: latest });
  await visit(`/work-replication?replication_id=${taskId}`);
  await page.getByRole('button', { name: '编辑', exact: true }).click();
  const editor = page.getByRole('dialog', { name: '编辑复刻任务' });
  await editor.getByLabel('任务名称').fill('过期草稿');
  await editor.getByRole('button', { name: '保存', exact: true }).click();
  await editor.getByRole('button', { name: '读取最新版本' }).click();
  await editor.getByLabel('作品链接').waitFor();
  await page.waitForFunction(() => !document.querySelector('button.t-is-loading'));
  assert.equal(await editor.getByLabel('作品链接').inputValue(), latest.source_url);
  assert.equal(await editor.getByLabel('参考标题').inputValue(), latest.reference_title);
  assert.equal(await editor.getByLabel('目标成片数').inputValue(), String(latest.target_count));
  assert.equal(await editor.locator('.t-input-number').getAttribute('class').then(value => value.includes('t-input-number--normal')), true);
  await editor.getByLabel('任务名称').fill('在最新草稿上修改');
  await editor.getByRole('button', { name: '保存', exact: true }).click();
  await visible(page.getByRole('heading', { name: '在最新草稿上修改' }));
  const [first, second] = calls.filter(call => call.method === 'PUT').map(call => call.body);
  assert.equal(first.expected_revision, '10');
  assert.equal(second.expected_revision, '12');
  assert.equal(second.name, '在最新草稿上修改');
  assert.equal(second.source_url, latest.source_url);
  assert.equal(second.reference_title, latest.reference_title);
  assert.deepEqual(second.account_ids, ['21', '23']);
  assert.deepEqual(second.content_preset, latest.content_preset);
  assert.deepEqual(errors, []);
});


test('Baidu picker excludes an explicitly tagged square template and blocks saving a legacy square draft', async t => {
  const initialTask = { ...baseTask, platform: 'baidu', status: 'pending', target_count: 1, items: [firstItem],
    content_preset: { ...preset, cover_template_id: '13' } };
  const { page, calls, errors, visit } = await fixture(t, { initialTask });
  await visit(`/work-replication?replication_id=${taskId}`);
  await page.getByRole('button', { name: '编辑', exact: true }).click();
  const editor = page.getByRole('dialog', { name: '编辑复刻任务' });
  await editor.getByRole('button', { name: '保存', exact: true }).click();
  await visible(editor.getByText('请选择与目标平台封面比例匹配的模板'));
  assert.equal(calls.some(call => call.method === 'PUT'), false);
  await editor.getByLabel('封面模板').click();
  await visible(page.getByText('攻略封面', { exact: true }));
  assert.equal(await page.getByText('旧方形封面', { exact: true }).count(), 0);
  assert.deepEqual(errors, []);
});

test('publication handoff restores the filtered list and its scroll via the batch return button', async t => {
  const initialTask = { ...baseTask, status: 'publishing', publication_batch_id: '88', items: [{ ...firstItem, publication_task_id: '77' }] };
  const { page, calls, errors, visit } = await fixture(t, { initialTask, longList: true });
  const location = '/work-replication?keyword=攻略&mode=external&status=publishing&page=2&page_size=20';
  const link = page.getByRole('link', { name: '去处理', exact: true });
  const scrollTop = () => page.locator('.content-area').evaluate(host => host.scrollTop);
  await visit(location);
  await link.scrollIntoViewIfNeeded();
  const originalScroll = await scrollTop();
  assert.ok(originalScroll > 0);
  await link.click();
  await visible(page.getByRole('heading', { name: '关联发布批次' })).catch(async error => {
    throw new Error(`${error.message}\n${page.url()}\n${errors.join('\n')}`, { cause: error });
  });
  await page.locator('button[aria-description="返回复刻任务"]').click();
  await visible(link);
  const returned = new URL(page.url());
  assert.equal(returned.pathname, '/work-replication');
  for (const [key, value] of new URL(location, page.url()).searchParams) assert.equal(returned.searchParams.get(key), value);
  await page.waitForFunction(scroll => document.querySelector('.content-area').scrollTop === scroll, originalScroll);
  assert.ok(calls.some(call => call.path === '/publication-batch/88'));
  assert.deepEqual(errors, []);
});

test('a publication task returns through its real batch page to the same replication detail', async t => {
  const initialTask = { ...baseTask, status: 'publishing', publication_batch_id: '88', items: [{ ...firstItem, publication_task_id: '77' }] };
  const { page, errors, visit } = await fixture(t, { initialTask });
  await visit(`/work-replication?keyword=攻略&page=2&replication_id=${taskId}`);
  await page.getByRole('link', { name: '发布任务 77' }).click();
  await visible(page.getByRole('heading', { name: '发布任务详情' }));
  await page.locator('button[aria-description="返回发布批次"]').click();
  await visible(page.getByRole('heading', { name: '关联发布批次' })).catch(async error => {
    throw new Error(`${error.message}\n${page.url()}\n${errors.join('\n')}`, { cause: error });
  });
  await page.locator('button[aria-description="返回复刻任务"]').click();
  await visible(page.getByRole('heading', { name: baseTask.name }));
  const { pathname, searchParams } = new URL(page.url());
  assert.equal(pathname, '/work-replication');
  assert.equal(searchParams.get('replication_id'), taskId);
  assert.equal(searchParams.get('keyword'), '攻略');
  assert.equal(searchParams.get('page'), '2');
  assert.deepEqual(errors, []);
});


test('replication UI audit covers the list, editor, selected detail and upload form', async t => {
  const { page, setTask, errors, visit } = await fixture(t, { initialTask: baseTask });
  await visit('/work-replication');
  await visible(page.getByRole('heading', { name: '复刻任务' }));
  const platform = page.getByRole('textbox', { name: /目标平台/ });
  await platform.click();
  await visible(page.getByText('百家号', { exact: true }));
  assert.equal(await page.getByText('小红书', { exact: true }).count(), 0);
  await page.getByRole('heading', { name: '复刻任务' }).click();
  await page.getByText('百家号', { exact: true }).waitFor({ state: 'hidden' });
  await auditPageUI(page, { name: 'replication-list' });

  await page.getByRole('button', { name: '新增', exact: true }).click();
  const editor = page.getByRole('dialog', { name: '新增复刻任务' });
  await visible(editor.getByLabel('目标成片数'));
  await auditPageUI(page, { name: 'replication-editor' });
  await assertOverlayClosed(page, { name: 'replication-editor', overlay: editor,
    close: () => editor.getByRole('button', { name: '取消', exact: true }).click() });

  await page.getByRole('button', { name: '详情', exact: true }).click();
  await visible(page.getByText('AI 攻略标题', { exact: true }));
  await auditPageUI(page, { name: 'replication-detail' });

  setTask({ ...baseTask, status: 'material_failed', error_message: '来源已过期' });
  await visit(`/work-replication?replication_id=${taskId}`);
  await visible(page.getByRole('button', { name: '上传素材', exact: true }));
  const detailPrimary = page.locator('.resource-detail-page__actions .t-button--theme-primary.t-button--variant-base');
  assert.equal(await detailPrimary.count(), 1);
  await page.getByRole('button', { name: '上传素材', exact: true }).click();
  const upload = page.getByRole('dialog', { name: '上传素材' });
  await visible(upload.getByLabel('选择补传视频'));
  await auditPageUI(page, { name: 'replication-upload' });
  await upload.getByRole('button', { name: '上传素材', exact: true }).click();
  await visible(upload.getByText('请选择有效的视频文件', { exact: true }));
  await assertOverlayClosed(page, { name: 'replication-upload', overlay: upload,
    close: () => upload.getByRole('button', { name: '取消', exact: true }).click() });
  assert.equal(await page.getByText('请选择有效的视频文件', { exact: true }).count(), 0);
  assert.deepEqual(errors, []);
});
