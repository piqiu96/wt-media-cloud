import { createSSRApp, ref } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { expect, it, vi } from 'vitest';
import BilibiliContentFields from './components/BilibiliContentFields.vue';

vi.mock('./usePublicationPlatforms.js', () => ({
  usePublicationPlatforms: () => ({ loading: ref(false), error: ref(''), ruleFor: () => ({ statement_options: ['内容无需标注', '内容含营销信息'] }) }),
}));

it('hides ordinary default statement and preserves an existing historical statement as readonly', async () => {
  const defaultContent = { bilibili: { statement: '内容无需标注', tags: [] } };
  const defaultHtml = await renderToString(createSSRApp(BilibiliContentFields, { content: defaultContent }));
  expect(defaultHtml).not.toContain('aria-label="B站创作声明"');
  expect(defaultContent.bilibili.statement).toBe('内容无需标注');

  const legacyContent = { bilibili: { statement: '内容含营销信息', tags: [] } };
  const legacyHtml = await renderToString(createSSRApp(BilibiliContentFields, { content: legacyContent }));
  const field = legacyHtml.split('aria-label="B站创作声明"')[1].split('</label>')[0];
  expect(field).toMatch(/<input[^>]*readonly[^>]*value="内容含营销信息"/);
  expect(field).not.toContain('t-select');
  expect(legacyHtml).toContain('保留已保存内容的原声明');
});

it('completes an unspecified editable draft through a patch and leaves disabled content untouched', async () => {
  for (const disabled of [false, true]) {
    const content = { bilibili: { statement: '', tags: ['游戏'] } };
    const patch = vi.fn();
    await renderToString(createSSRApp(BilibiliContentFields, { content, disabled, onPatch: patch }));
    if (disabled) expect(patch).not.toHaveBeenCalled();
    else expect(patch).toHaveBeenCalledExactlyOnceWith({ bilibili: { statement: '内容无需标注', tags: ['游戏'] } });
    expect(content.bilibili.statement).toBe('');
  }
});
