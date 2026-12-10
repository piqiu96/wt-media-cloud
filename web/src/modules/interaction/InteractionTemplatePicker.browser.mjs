import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';
import { createServer } from 'vite';
import { auditPageUI } from '../../../scripts/lib/uiAudit.mjs';

const root = fileURLToPath(new URL('../../../', import.meta.url));
const entry = 'virtual:interaction-template-picker';
const source = `
  import { createApp, h, ref } from 'vue';
  import TDesign from 'tdesign-vue-next';
  import 'tdesign-vue-next/es/style/index.css';
  import '/src/styles/design-token.css';
  import '/src/shared/styles/resource-surfaces.css';
  import InteractionTemplatePicker from '/src/modules/interaction/InteractionTemplatePicker.vue';
  createApp({ setup() {
    const visible = ref(false), templateType = ref(undefined);
    window.pickerFixture = { selected: [], setType: value => templateType.value = value };
    return () => h('main', [
      h('button', { onClick: () => visible.value = true }, '选用模板'),
      h(InteractionTemplatePicker, { visible: visible.value, templateType: templateType.value, platform: 'baidu', categoryId: '7',
        'onUpdate:visible': value => visible.value = value,
        onSelect: value => window.pickerFixture.selected.push(value),
      }),
    ]);
  } }).use(TDesign).mount('#app');
`;
const first = { id: '9007199254740993', scope: 'personal', category_id: '7', template_type: 'first_comment', enabled: true,
  title: '百度攻略', content: '完整正文\n第二行', platform: 'baidu' };
const fixtures = [
  first,
  { ...first, id: '2', scope: 'team', category_id: '0', title: '旧通用模板', content: '关键词来自正文', platform: undefined },
  { ...first, id: '3', title: 'B站模板', platform: 'bilibili' },
  { ...first, id: '4', title: '其他类目', category_id: '8' },
  { ...first, id: '5', title: '已停用', enabled: false },
  { ...first, id: '6', title: '快捷回复模板', template_type: 'reply' },
];

test('single-selects an enabled template, filters legacy rows, and ignores stale sessions', async () => {
  const cacheDir = await mkdtemp(join(tmpdir(), 'wt-template-picker-'));
  const server = await createServer({ root, configFile: join(root, 'vite.config.js'), cacheDir,
    server: { port: 0, strictPort: false, open: false, hmr: false, watch: null }, plugins: [{ name: 'template-picker-fixture',
      resolveId: id => id === entry ? `\0${entry}` : null,
      load: id => id === `\0${entry}` ? source : null,
      configureServer(vite) {
        vite.middlewares.use('/__template-picker', async (_, response) => {
          response.setHeader('Content-Type', 'text/html');
          response.end(await vite.transformIndexHtml('/__template-picker', '<!doctype html><html lang="zh"><meta name="viewport" content="width=device-width,initial-scale=1"><div id="app"></div><script type="module" src="/@id/virtual:interaction-template-picker"></script></html>'));
        });
      },
    }] });
  let browser;
  try {
    await server.listen();
    const base = new URL(server.resolvedUrls.local[0]).origin;
    browser = await chromium.launch({ channel: 'chrome' });
    const page = await browser.newPage({ viewport: { width: 1440, height: 920 } });
    page.setDefaultTimeout(8000);
    const unexpected = [], templateReads = [];
    let templateStatus = 0, hold;
    page.on('pageerror', error => unexpected.push(error.message));
    await page.route('**/api/v1/**', async route => {
      const request = route.request();
      const url = new URL(request.url());
      if (request.method() === 'GET' && url.pathname.endsWith('/categories')) {
        return route.fulfill({ json: { errcode: 0, data: [{ id: '7', name: '动作' }, { id: '8', name: '策略' }] } });
      }
      if (request.method() === 'GET' && url.pathname.endsWith('/comment-template')) {
        templateReads.push(Object.fromEntries(url.searchParams));
        if (hold) {
          const { wait, entered } = hold;
          hold = undefined;
          entered();
          await wait;
        }
        if (templateStatus) return route.fulfill({ status: templateStatus, json: { errcode: 1, message: '模板不可用' } });
        return route.fulfill({ json: { errcode: 0, data: { items: fixtures } } });
      }
      unexpected.push(`${request.method()} ${url.pathname}`);
      await route.abort();
    });
    await page.goto(`${base}/__template-picker`);
    const open = page.getByRole('button', { name: '选用模板', exact: true });
    await open.waitFor();
    assert.equal(templateReads.length, 0);
    await open.click();
    const dialog = page.getByRole('dialog', { name: '选用评论模板' });
    const options = dialog.getByRole('radiogroup', { name: '评论模板' });
    const confirm = dialog.getByRole('button', { name: '确定', exact: true });
    const dialogWidth = () => dialog.evaluate(element => Number.parseFloat(getComputedStyle(element).width));
    const row = id => dialog.getByTestId(`interaction-template-row-${id}`);
    const selectFilter = async (key, label) => {
      await dialog.getByTestId(`interaction-template-${key}`).click();
      await page.locator('.t-select-option').getByText(label, { exact: true }).click();
    };
    await options.waitFor();
    assert.equal(await dialogWidth(), 960);
    assert.deepEqual(templateReads[0], { template_type: 'first_comment', enabled: 'true' });
    assert.equal(await options.getByRole('radio').count(), 2);
    assert.equal(await confirm.isDisabled(), true);
    assert.deepEqual(await dialog.locator('.resource-overlay__footer button').allTextContents(), ['确定']);
    await row(first.id).click();
    assert.equal(await row(first.id).getByRole('radio').isChecked(), true);
    assert.match(await row(first.id).getAttribute('class'), /is-selected/);
    assert.equal(await page.evaluate(() => window.pickerFixture.selected.length), 0);
    await auditPageUI(page, { name: 'interaction-template-picker-selected' });

    await selectFilter('scope', '团队公共');
    assert.equal(await confirm.isDisabled(), true);
    await row('2').waitFor();
    assert.equal(await row(first.id).count(), 0);
    const keyword = dialog.getByTestId('interaction-template-keyword').locator('input');
    await keyword.fill('没有这段文字');
    await dialog.getByText('没有符合筛选条件的模板', { exact: true }).waitFor();
    assert.equal(await dialogWidth(), 560);
    await keyword.fill('关键词来自正文');
    await row('2').click();
    await confirm.click();
    await dialog.waitFor({ state: 'hidden' });
    assert.equal(await page.evaluate(() => window.pickerFixture.selected[0].id), '2');
    await page.waitForFunction(() => document.activeElement?.textContent === '选用模板');

    await open.click();
    await row(first.id).waitFor();
    assert.equal(await confirm.isDisabled(), true);
    await selectFilter('platform', 'B站');
    await row('3').waitFor();
    assert.equal(await row(first.id).count(), 0);
    await selectFilter('category', '策略');
    assert.equal(await row('3').count(), 0);
    await dialog.getByRole('button', { name: '清空筛选', exact: true }).click();
    await row('4').waitFor();
    assert.equal(await options.getByRole('radio').count(), 4);
    await row(first.id).click();
    await confirm.click();
    await dialog.waitFor({ state: 'hidden' });
    assert.deepEqual(await page.evaluate(() => window.pickerFixture.selected[1]), first);

    templateStatus = 503;
    await open.click();
    await dialog.getByText('模板加载失败').waitFor();
    assert.equal(await confirm.isDisabled(), true);
    templateStatus = 0;
    await dialog.getByRole('button', { name: '重试', exact: true }).click();
    await row(first.id).waitFor();
    await page.keyboard.press('Escape');
    await dialog.waitFor({ state: 'hidden' });

    let release, onRead;
    const pending = new Promise(resolve => { onRead = resolve; });
    hold = { entered: onRead, wait: new Promise(resolve => { release = resolve; }) };
    await open.click();
    await pending;
    await page.evaluate(() => window.pickerFixture.setType('reply'));
    await row('6').waitFor();
    release();
    await page.waitForLoadState('networkidle');
    assert.equal(await row(first.id).count(), 0);
    assert.equal(await page.evaluate(() => window.pickerFixture.selected.length), 2);
    assert.deepEqual(templateReads.at(-1), { template_type: 'reply', enabled: 'true' });
    assert.deepEqual(unexpected, []);
  } finally {
    await browser?.close();
    await server.close();
    await rm(cacheDir, { recursive: true, force: true });
  }
});
