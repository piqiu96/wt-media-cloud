import { createRenderer, nextTick, reactive, ssrContextKey } from 'vue';
import { afterEach, expect, it, vi } from 'vitest';
import WorkCommentPreviewDialog from './WorkCommentPreviewDialog.vue';

const renderer = createRenderer({
  createComment: () => ({}), insert: () => {}, remove: () => {}, parentNode: () => null, nextSibling: () => null,
});
let app;
afterEach(() => {
  app?.unmount();
  vi.unstubAllGlobals();
});
const comment = id => ({ id, author_name: '作者', content: `留言 ${id}`, commented_at: '2026-12-08T00:00:00Z' });
const response = data => ({ ok: true, status: 200, json: async () => ({ errcode: 0, data }) });

it('reads the exact work, puts its pinned comment first, and ignores an older response', async () => {
  let finishOlder;
  const pinned = comment('4');
  const fetch = vi.fn().mockImplementationOnce(() => new Promise(resolve => { finishOlder = resolve; }))
    .mockResolvedValueOnce(response({ pinned, items: [comment('6'), pinned] }));
  vi.stubGlobal('fetch', fetch);
  const props = reactive({ work: { id: '9007199254740993' } });
  let state;
  app = renderer.createApp({ setup(_, context) {
    state = WorkCommentPreviewDialog.setup(props, context);
    return () => null;
  } });
  app.provide(ssrContextKey, {});
  app.mount({});
  props.work = { id: '9007199254740995' };
  await nextTick();
  await vi.waitFor(() => expect(state.comments.value.map(row => row.id)).toEqual(['4', '6']));
  expect(fetch.mock.calls.map(([url]) => url)).toEqual([
    '/api/v1/work/9007199254740993/comment-preview', '/api/v1/work/9007199254740995/comment-preview',
  ]);
  finishOlder(response({ pinned: comment('2'), items: [] }));
  await new Promise(resolve => setTimeout(resolve, 0));
  expect(state.comments.value.map(row => row.id)).toEqual(['4', '6']);
});
