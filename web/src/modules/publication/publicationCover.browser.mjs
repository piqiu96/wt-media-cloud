import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';
import { createServer } from 'vite';
import { auditPageUI, isolatePublicationPage, publicationFixtureOnly } from '../../../scripts/lib/publicationBrowser.mjs';
const root = fileURLToPath(new URL('../../../', import.meta.url));
const id = '/@publishing-cover-test';
const cached = await mkdtemp(join(tmpdir(), 'wt-cover-vite-'));
const fixture = `
import { createApp, defineComponent, h, reactive, ref } from 'vue';
import TDesign from 'tdesign-vue-next';
import 'tdesign-vue-next/es/style/index.css';
import '/src/styles/design-token.css';
import '/src/shared/styles/resource-surfaces.css';
import Editor from '/src/modules/publication/components/PublishingCoverEditor.vue';
import { platformCoverProfiles } from '/src/modules/publication/platformContent.js';
import { emptyCoverConfig } from '/src/modules/publication/coverPreparation.js';
const platform = new URL(location.href).searchParams.get('platform') || 'baidu';
const profiles = platformCoverProfiles(platform);
const configs = reactive(Object.fromEntries(profiles.map(row => [row.key, emptyCoverConfig()])));
const covers = reactive({});
const output = ref(null), busy = ref(false);
const asset = token => '/api/v1/file-resources/' + token.repeat(64);
window.fixture = { configs, covers, setOutput(id, width, height) {
  for (const key of Object.keys(covers)) delete covers[key];
  output.value = { id, thumbnail: { file_id: id + '000', width, height, resource_path: asset(id === '71' ? 'a' : 'b') } };
}, busy: () => busy.value };
window.fixture.setOutput('71', 1280, 720);
createApp(defineComponent({ setup: () => () => h('main', { style: 'margin:24px;max-width:940px' }, [h(Editor, {
  profiles, configs, covers, output: output.value, platform, category: '9', draftKey: '24d7d89f-3a1e-4b87-8944-b68019c9f68c',
  'onUpdate:config': (profile, config) => {
    if (config.method === 'template' || configs[profile.key].method !== config.method) delete covers[profile.key];
    configs[profile.key] = config;
  }, onSelected: (profile, file) => covers[profile.key] = file,
  onRendered: (profile, artwork) => covers[profile.key] = artwork.file,
  onBusyChange: value => busy.value = value,
})]) })).use(TDesign).mount('#app');`;
const server = await createServer({ configFile: join(root, 'vite.config.js'), cacheDir: cached,
  server: { host: '127.0.0.1', port: 18771, strictPort: false, open: false, hmr: false }, plugins: [publicationFixtureOnly(), { name: 'publishing-cover-fixture',
    resolveId(path) { return path === id ? `\0${id}` : null; }, load(path) { return path === `\0${id}` ? fixture : null; },
    configureServer(vite) { vite.middlewares.use('/__cover-fixture', async (_, res) => {
      res.setHeader('Content-Type', 'text/html');
      res.end(await vite.transformIndexHtml('/__cover-fixture', `<!doctype html><html lang="zh"><meta name="viewport" content="width=device-width,initial-scale=1"><div id="app"></div><script type="module" src="${id}"></script></html>`));
    }); },
  }] });
let browser;
try {
  await server.listen();
  const base = new URL(server.resolvedUrls.local[0]).origin;
  browser = await chromium.launch({ channel: process.env.WT_MEDIA_BROWSER_CHANNEL || 'chrome' });
  const page = await browser.newPage({ viewport: { width: 1280, height: 960 } });
  await isolatePublicationPage(page, base);
  page.setDefaultTimeout(12000);
  const errors = [], calls = [], cropCalls = [], uploadedCrops = [];
  page.on('pageerror', error => errors.push(error.message));
  const b64 = await page.evaluate(() => {
    const c = document.createElement('canvas'); c.width = 1280; c.height = 720;
    const ctx = c.getContext('2d'); ctx.fillStyle = '#c04828'; ctx.fillRect(0, 0, 1280, 720); ctx.fillStyle = '#1f4bd0'; ctx.fillRect(450, 0, 330, 720);
    return c.toDataURL('image/png').split(',')[1];
  });
  const image = Buffer.from(b64, 'base64');
  async function moveCropFrame(dialog) {
    const canvas = dialog.getByRole('img', { name: '封面裁剪预览' });
    await canvas.waitFor();
    const box = await canvas.boundingBox();
    const x = box.x + box.width / 2, y = box.y + box.height / 2;
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + 70, y, { steps: 5 });
    await page.mouse.up();
    await dialog.getByRole('button', { name: '确认裁剪' }).click();
  }
  const resource = token => '/api/v1/file-resources/' + token.repeat(64);
  const templates = [[ '8', '横版模板', 1280, 720 ], ['9', '竖版模板', 720, 960]].map(([id, name, canvas_width, canvas_height]) => ({ id, name, canvas_width, canvas_height, enabled: true, published_revision: 1, category_ids: ['9'], published_config: { backgroundMode: 'business', imageFit: 'slice', imageAnchor: 'xMidYMid' } }));
  let failCrop = true;
  await page.route('**/api/v1/**', async route => {
    const request = route.request();
    const { pathname } = new URL(request.url());
    const send = data => route.fulfill({ json: { errcode: 0, data } });
    if (pathname.includes('/file-resources/')) return route.fulfill({ contentType: 'image/png', body: image });
    if (pathname.endsWith('/files/publication-cover-crop')) {
      const form = await new Response(request.postDataBuffer(), { headers: { 'content-type': request.headers()['content-type'] } }).formData();
      const slot = form.get('slot');
      assert.equal(form.get('draft_key'), '24d7d89f-3a1e-4b87-8944-b68019c9f68c');
      const jpeg = form.get('file');
      assert.equal(jpeg.type, 'image/jpeg');
      const bytes = Buffer.from(await jpeg.arrayBuffer()).toString('base64');
      const cropped = await page.evaluate(async base64 => {
        const bitmap = await createImageBitmap(new Blob([Uint8Array.from(atob(base64), char => char.charCodeAt(0))], { type: 'image/jpeg' }));
        const canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
        const context = canvas.getContext('2d');
        context.drawImage(bitmap, 0, 0);
        const [red, , blue] = context.getImageData(45, bitmap.height / 2, 1, 1).data;
        const result = { width: bitmap.width, height: bitmap.height, leftBand: red > blue ? 'red' : 'blue' };
        bitmap.close();
        return result;
      }, bytes);
      cropCalls.push(slot);
      uploadedCrops.push(cropped);
      if (failCrop) { failCrop = false; return route.fulfill({ status: 400, json: { errcode: 400, message: '裁切保存失败' } }); }
      return send({
        id: '801', sha256: String(cropCalls.length).repeat(64), resource_path: resource('c'),
        metadata: { width: cropped.width, height: cropped.height, format: 'jpeg' },
      });
    }
    if (pathname.endsWith('/categories')) return send([{ id: '9', name: '动作' }]);
    if (pathname.endsWith('/image-asset')) return send({ total: 1, items: [{
      id: '105', file_id: '106', name: '图片库横版', width: 1280, height: 720, format: 'png', category_ids: ['9'], resource_path: resource('e'),
    }] });
    if (pathname.endsWith('/cover-template')) return send({ total: 2, items: templates });
    if (pathname.includes('/cover-template/')) return send(templates.find(item => pathname.endsWith(`/${item.id}`)));
    if (pathname.endsWith('/cover/render')) {
      const input = request.postDataJSON(); calls.push(input);
      const template = templates.find(row => row.id === input.template_id);
      const snapshot = { template_id: template.id, published_revision: 1, title: input.title, background_output_id: '71', background_crop: input.background_crop };
      const artwork = { snapshot, preview: input.preview_only, row_key: input.row_key, input_revision: input.input_revision, render_input_hash: template.id.repeat(64),
        ...(input.preview_only ? { preview_image: b64 } : { file: { id: template.id + '0', resource_path: resource('d'), metadata: { width: template.canvas_width, height: template.canvas_height, format: 'png' } } }) };
      return route.fulfill({ contentType: 'text/event-stream', body: `event: item_result\ndata: ${JSON.stringify({ result: { artwork } })}\n\nevent: done\ndata: {"total":1,"success":1,"failed":0}\n\n` });
    }
    errors.push(`${request.method()} ${pathname}`);
    await route.abort();
  });
  await page.goto(`${base}/__cover-fixture`);
  const portrait = page.getByTestId('publication-cover-portrait');
  await portrait.getByText('裁切保存失败').waitFor();
  assert.deepEqual(cropCalls, ['baidu-portrait']);
  await portrait.getByRole('button', { name: '重试', exact: true }).click();
  await portrait.getByRole('button', { name: '微调裁切' }).waitFor();
  assert.deepEqual(await page.evaluate(() => Object.values(window.fixture.covers).map(file => file.id)), ['71000', '801']);
  assert.deepEqual(uploadedCrops, [
    { width: 540, height: 720, leftBand: 'red' }, { width: 540, height: 720, leftBand: 'red' },
  ]);
  await auditPageUI(page, { name: 'publication-cover-shared-direct' });
  await portrait.getByRole('button', { name: /预览竖版封面/ }).click();
  await page.getByRole('dialog', { name: '预览封面' }).waitFor();
  await page.keyboard.press('Escape');
  await portrait.getByRole('button', { name: '微调裁切' }).click();
  const previousPreview = await portrait.locator('img').getAttribute('src');
  await moveCropFrame(page.getByRole('dialog', { name: '裁剪封面 · 3:4' }));
  await page.waitForFunction(() => window.fixture.covers.portrait?.sha256 === '3'.repeat(64));
  assert.notEqual(await portrait.locator('img').getAttribute('src'), previousPreview);
  assert.deepEqual(uploadedCrops.at(-1), { width: 540, height: 720, leftBand: 'blue' });
  await page.getByTestId('publication-cover-horizontal').getByRole('button', { name: '从图片库更换' }).click();
  const picker = page.getByRole('dialog', { name: '选择发布封面' });
  await picker.getByRole('button', { name: /图片库横版/ }).waitFor();
  assert.equal(Math.round((await picker.boundingBox()).width), 960);
  await auditPageUI(page, { name: 'publication-cover-shared-picker' });
  await picker.getByRole('button', { name: /图片库横版/ }).click();
  await page.waitForFunction(() => window.fixture.covers.horizontal?.id === '106');
  await picker.waitFor({ state: 'hidden' });
  await page.getByText('模板合成', { exact: true }).click();
  await portrait.getByRole('button', { name: '调整裁切', exact: true }).waitFor();
  await page.waitForFunction(() => window.fixture.configs.horizontal.template_id === '8' && window.fixture.configs.portrait.template_id === '9');
  assert.equal(await portrait.locator('img').evaluate(img => getComputedStyle(img).objectPosition), '50% 50%');
  await portrait.getByRole('button', { name: '调整裁切', exact: true }).click();
  await moveCropFrame(page.getByRole('dialog', { name: '调整裁切 · 3:4' }));
  const x = await page.evaluate(() => window.fixture.configs.portrait.background_crop.x);
  assert.ok(x > 0.5);
  await auditPageUI(page, { name: 'publication-cover-shared-template-before' });
  const title = page.getByTestId('publication-cover-panel').locator('.cover-title input');
  await title.fill('共同封面标题');
  await title.press('Tab');
  await page.getByRole('button', { name: '生成封面' }).click();
  await page.waitForFunction(() => window.fixture.covers.horizontal?.id === '80' && window.fixture.covers.portrait?.id === '90');
  assert.deepEqual(calls.map(input => [input.publication_slot, input.preview_only, input.background_crop?.x]), [
    ['baidu-landscape', true, undefined], ['baidu-portrait', true, x], ['baidu-landscape', false, undefined], ['baidu-portrait', false, x],
  ]);
  await auditPageUI(page, { name: 'publication-cover-shared-template-generated' });
  await page.goto(`${base}/__cover-fixture?platform=bilibili`);
  await page.waitForFunction(() => window.fixture.covers.horizontal?.id === '801' && window.fixture.covers.space?.id === '71000');
  assert.equal(cropCalls.at(-1), 'bilibili-feed');
  assert.deepEqual(uploadedCrops.at(-1), { width: 960, height: 720, leftBand: 'red' });
  assert.deepEqual(errors, []);
  console.log('PASS private crop and retry, both platform profile orders, 960px image grid selection, preview zoom, template defaults, drag, paired SSE confirmation, no unmocked API');
} finally { await browser?.close(); await server.close(); await rm(cached, { recursive: true, force: true }); }
