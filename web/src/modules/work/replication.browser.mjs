import assert from 'node:assert/strict';
import { createServer as createHttpServer } from 'node:http';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';
import { createServer } from 'vite';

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
  const replication = cloudRoutes.find(route => route.path === '/').children.find(route => route.name === 'WorkReplication');
  const router = createRouter({ history: createWebHistory(), routes: [
    { ...replication, path: '/' + replication.path },
    { path: '/:pathMatch(.*)*', component: { render: () => h('p', '关联详情') } },
  ] });
  createApp({ render: () => h('main', { class: 'content-area', style: 'overflow:auto;height:700px' }, [h(RouterView)]) })
    .use(router).use(TDesign).mount('#app');
`;
const taskId = '9007199254740993';
const sourceId = '9007199254740997';
const preset = { copywriting_style_id: 'guide', cover_template_id: '12' };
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

async function fixture(t, { actor = { role: 'operator', id: 9, team_id: 8 }, initialTask = baseTask, coverResponse } = {}) {
  const cacheDir = await mkdtemp(join(tmpdir(), 'wt-replication-vite-'));
  const server = createHttpServer();
  const vite = await createServer({
    root, cacheDir, server: { middlewareMode: true, hmr: { server } },
    plugins: [{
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
  const browser = await chromium.launch({ executablePath: process.env.WT_REPLICATION_CHROMIUM });
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.setDefaultTimeout(8000);
  const errors = [], calls = [];
  page.on('pageerror', error => errors.push(error.message));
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
      case '/cover-template': return ok({ total: 1, items: [{ id: '12', name: '攻略封面', enabled: true, published_revision: 1, platform_codes: ['bilibili'] }] });
      case '/publication/platform-rules': return ok({ revision: '2', platforms: [{ platform: 'bilibili', name: 'B站', enabled: true }] });
      case '/publication/copy-styles': return ok({ default_style: 'guide', styles: [{ key: 'guide', label: '攻略风格' }] });
      case `/work/${sourceId}`: return ok({ id: sourceId, title: '来源攻略', category_id: '5', platform: 'bilibili',
        media_account_id: '21', platform_account_uid: 'uid-21', operator_id: '9', publication_id: '56', tags: [{ tag: 'viral' }] });
      case '/publication/56': return ok({ content: { cover_render: { template_id: '12' } } });
      case '/files': return ok({ id: 64 });
      case '/work-replication':
        if (method === 'GET') return ok({ total: 40, items: [task], page: Number(url.searchParams.get('page')), page_size: 10 });
        if (++saveAttempts === 1) return route.abort('failed');
        task = { ...task, ...body, items: body.account_ids.map((id, i) => ({ id: String(i + 31), item_order: i + 1, media_account_id: id, status: 'pending' })), status: 'pending' };
        return ok(task);
      case `/work-replication/${taskId}`:
        if (method === 'PUT') {
          task = { ...task, ...body, revision: '11' };
          if (++editAttempts === 1) return route.abort('failed');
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
  return { page, calls, errors, setTask: value => { task = value; }, visit: path => page.goto(`http://127.0.0.1:${server.address().port}${path}`) };
}

const visible = locator => locator.waitFor({ state: 'visible' });

test('internal source prefill, account exclusion, uncertain create replay, and edit/start', async t => {
  const { page, calls, errors, visit } = await fixture(t);
  await visit(`/work-replication?source_work_id=${sourceId}`);
  const dialog = page.getByRole('dialog', { name: '新增复刻任务' });
  await visible(dialog.getByText('来源攻略', { exact: true }));
  await dialog.getByLabel('合成策略').click();
  await page.getByText('攻略策略', { exact: true }).click();
  await dialog.getByLabel('发布账号').click();
  await visible(page.getByText('账号22', { exact: true }));
  assert.equal(await page.getByText('账号21', { exact: true }).count(), 0);
  assert.equal(await page.getByText('账号24', { exact: true }).count(), 0);
  await page.getByText('账号22', { exact: true }).click();
  await dialog.getByText('业务配置', { exact: true }).click();
  await dialog.getByRole('button', { name: '保存', exact: true }).click();
  await visible(dialog.getByText('保存结果待确认', { exact: false }));
  await dialog.getByRole('button', { name: '重试', exact: true }).click();
  await visible(page.getByRole('heading', { name: '来源攻略' }));
  const creates = calls.filter(call => call.path === '/work-replication' && call.method === 'POST');
  assert.equal(creates.length, 2);
  assert.deepEqual(creates[0].body, creates[1].body);
  assert.equal(creates[0].body.source_work_id, sourceId);
  assert.deepEqual(creates[0].body.account_ids, ['22']);
  assert.deepEqual(creates[0].body.content_preset, preset);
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

test('external editor validates source and account count before creating', async t => {
  const { page, calls, errors, visit } = await fixture(t);
  await visit('/work-replication');
  await page.getByRole('button', { name: '新增', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '新增复刻任务' });
  await dialog.getByRole('button', { name: '保存', exact: true }).click();
  await visible(dialog.getByText('请输入抖音作品链接或短链接'));
  assert.equal(await dialog.getByLabel('作品链接').getAttribute('aria-invalid'), 'true');
  assert.equal(calls.find(call => call.method === 'POST'), undefined);
  await dialog.getByLabel('任务名称').fill('新的外部任务');
  await dialog.getByLabel('作品链接').fill('https://v.douyin.com/test/');
  await dialog.getByLabel('参考标题').fill('外部攻略');
  await dialog.getByLabel('游戏类目').click();
  await page.getByText('测试游戏', { exact: true }).last().click();
  await dialog.getByLabel('目标平台').click();
  await page.getByText('B站', { exact: true }).last().click();
  await dialog.getByLabel('合成策略').click();
  await page.getByText('攻略策略', { exact: true }).last().click();
  await dialog.getByLabel('封面模板').click();
  await page.getByText('攻略封面', { exact: true }).click();
  await dialog.getByRole('button', { name: '保存', exact: true }).click();
  await visible(dialog.getByText('请为每条目标成片选择一个不同的可用账号'));
  await dialog.getByLabel('发布账号').click();
  await page.getByText('账号21', { exact: true }).click();
  await dialog.getByText('业务配置', { exact: true }).click();
  await dialog.getByRole('button', { name: '保存', exact: true }).click();
  await visible(dialog.getByText('保存结果待确认', { exact: false }));
  await dialog.getByRole('button', { name: '重试', exact: true }).click();
  await visible(page.getByRole('heading', { name: '新的外部任务' }));
  const saved = calls.find(call => call.path === '/work-replication' && call.method === 'POST').body;
  assert.equal(saved.mode, 'external');
  assert.equal(saved.source_url, 'https://v.douyin.com/test/');
  assert.equal(saved.reference_title, '外部攻略');
  assert.equal(saved.source_work_id, undefined);
  assert.deepEqual(errors, []);
});

test('filtered page, failure preview, and exact retry after readback advances the revision', async t => {
  const { page, calls, errors, visit } = await fixture(t);
  await visit('/work-replication?keyword=攻略&page=2');
  await page.getByRole('button', { name: '详情', exact: true }).click();
  await visible(page.getByText('含异常', { exact: true }));
  await visible(page.getByText('目标 2 / 合成 1 / 公开 0', { exact: true }));
  await page.getByRole('button', { name: '预览成片' }).click();
  await visible(page.locator('video'));
  assert.equal(await page.locator('video').getAttribute('src'), 'https://preview.example.test/output.mp4');
  assert.ok(calls.some(call => call.path === coverPath.slice('/api/v1'.length) + '/image'));
  assert.ok(calls.some(call => call.path === '/compose-outputs/71/video-url'));
  await page.getByRole('button', { name: '关闭成片预览' }).click();
  await page.getByRole('button', { name: '重试', exact: true }).click();
  await visible(page.getByText('合成与配内容中', { exact: true }));
  await page.getByRole('button', { name: '核实请求' }).click();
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
  await visit(`/work-replication?replication_id=${taskId}`);
  await page.getByRole('button', { name: '降量发布', exact: true }).click();
  await page.locator('.resource-feedback-dialog').getByRole('button', { name: '降量发布', exact: true }).click();
  await visible(page.getByText('待确认发布', { exact: true }));
  await visible(page.getByText('目标 2 / 合成 1 / 公开 0', { exact: true }));
  await page.getByRole('link', { name: '编辑', exact: true }).click();
  assert.equal(new URL(page.url()).search, '?view=edit&id=88');
  await page.goBack();
  await page.getByRole('button', { name: '发布', exact: true }).click();
  await page.locator('.resource-feedback-dialog').getByRole('button', { name: '发布', exact: true }).click();
  await visible(page.getByRole('link', { name: '去处理', exact: true }));
  assert.equal(await page.getByRole('link', { name: '发布任务 77' }).getAttribute('href'), '/publish?from_batch=88&publication_id=77');
  assert.equal(await page.getByRole('link', { name: '作品 57' }).getAttribute('href'), '/work?work_id=57');
  assert.equal(calls.find(call => call.path.endsWith('/publish')).body.expected_revision, '11');
  assert.deepEqual(errors, []);
  const readonly = await fixture(t, { actor: { id: 8, role: 'senior_operator', team_id: 8 } });
  await readonly.visit(`/work-replication?replication_id=${taskId}`);
  await visible(readonly.page.getByRole('button', { name: '降量发布', exact: true }));
  assert.equal(await readonly.page.getByRole('button', { name: '降量发布', exact: true }).isDisabled(), true);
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
