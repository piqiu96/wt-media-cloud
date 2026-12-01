import { createSSRApp, reactive } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { expect, it, vi } from 'vitest';
const { renderCover } = vi.hoisted(() => ({ renderCover: vi.fn() }));
const { confirmWarning } = vi.hoisted(() => ({ confirmWarning: vi.fn() }));
vi.mock('../../../shared/ui/feedback/index.js', () => ({feedback:{confirmWarning}}));
vi.mock('../../../shared/api/image.js', () => ({ createImageClient: () => ({ renderCover }) }));
vi.mock('../../../shared/api/files.js',()=>({createFilesClient:()=>({})}));
const { generate } = vi.hoisted(() => ({ generate: vi.fn() }));
vi.mock('../../../shared/api/publication.js', () => ({ createPublicationBatchClient: () => ({ generate }) }));
import BatchSelectedPreparation from './BatchSelectedPreparation.vue';
it('reviews and explicitly applies empty Bilibili descriptions but rejects empty Baidu titles',async()=>{
 generate.mockImplementation(async (input, options) => {
   for (const item of input.items) options.onEvent({ event: 'item_result', data: { ...item, result: { content: { description: '' }, field_revisions: item.field_revisions } } });
 });
 for(const platform of ['bilibili','baidu']) {
  const row={row_key:'r',input_revision:'1',field_revisions:{description:'1'},category_id:'1',media_account_id:'18',composite_output_id:'153',content:{title:'原标题',description:'原简介'}};
  const emit=vi.fn();let state;
  const props=reactive({platform,rows:[row],outputFor:()=>({}),labelFor:()=> '候选'});
  await renderToString(createSSRApp({setup(){state=BatchSelectedPreparation.setup(props,{emit,expose:()=>{}});return()=>null;}}));
  state.chosen.value=['ai'];state.fields.value=['description'];state.overwrite.value=true;await state.prepare();
  const info=state.rowsReviewed.value.r;
  if(platform==='bilibili') {
   expect(info.errors).toEqual([]);expect(info.values.description).toBe('');expect(state.canApply.value).toBe(true);
   expect(row.content.description).toBe('原简介');
   confirmWarning.mockResolvedValueOnce(false);
   await state.applyRows([{row,info}]);expect(emit.mock.calls.some(([name])=>name==='apply')).toBe(false);
   confirmWarning.mockResolvedValueOnce(true);await state.applyRows([{ row, info }]);
   expect(emit).toHaveBeenCalledWith('apply','r',{description:''},[]);
  } else {expect(info.errors.length).toBe(1);expect(state.canApply.value).toBe(false);}
 }
});

it('saves a generated cover only when its batch preview is applied', async () => {
  const row = {
    row_key: 'candidate', input_revision: '1', category_id: '1',
    media_account_id: '18', composite_output_id: '153', cover_title: '封面文字',
    field_revisions: {}, content: {},
  };
  const draftKey = '3937d340-454b-459c-87d8-551ec82d08f9';
  const hash = 'a'.repeat(64);
  renderCover.mockReset();
  renderCover.mockImplementation(async (input, options) => {
    if (input.items) {
      const [item] = input.items;
      expect(item.publication_draft_key).toBe(draftKey);
      options.onEvent({ event: 'item_result', data: { ...item, result: { artworks: [{
        specification: 'recommendation', preview: true, preview_image: 'sample', render_input_hash: hash,
        row_key: item.row_key, input_revision: item.input_revision,
      }] } } });
      return;
    }
    return { artwork: {
      row_key: row.row_key, input_revision: row.input_revision, preview: false, render_input_hash: hash,
      file: { id: '91', resource_path: '/api/v1/file-access/91', metadata: { width: 1200, height: 900, format: 'png' } },
      snapshot: { template_id: '5', published_revision: 1, title: row.cover_title },
    } };
  });
  const emit = vi.fn();
  let state;
  const props = reactive({ platform: 'bilibili', rows: [row], labelFor: () => '候选',
    outputFor: () => undefined, coverDraftKey: () => draftKey });
  await renderToString(createSSRApp({ setup() {
    state = BatchSelectedPreparation.setup(props, { emit, expose: () => {} });
    return () => null;
  } }));
  state.chosen.value = ['cover'];
  state.coverKeys.value = ['horizontal'];
  state.coverConfig.value.horizontal = { method: 'template', template_id: '5', published_revision: 1, background_mode: 'solid' };
  await state.prepare();
  const info = state.rowsReviewed.value.candidate;
  expect(info.errors).toEqual([]);
  expect(info.covers.horizontal).toMatchObject({ previewURL: 'data:image/png;base64,sample' });
  expect(renderCover).toHaveBeenCalledTimes(1);
  expect(emit.mock.calls.some(([event]) => event === 'apply')).toBe(false);
  await state.applyRows([{ row, info }]);
  expect(renderCover).toHaveBeenLastCalledWith(expect.objectContaining({
    publication_draft_key: draftKey, publication_slot: 'bilibili-feed',
    publication_category_id: row.category_id, expected_render_input_hash: hash,
  }), expect.any(Object));
  expect(emit).toHaveBeenCalledWith('apply', row.row_key, {}, [expect.objectContaining({
    file: expect.objectContaining({ id: '91' }), render: expect.objectContaining({ render_input_hash: hash }),
  })]);
});

it('keeps the successful suggestion while retrying only the failed candidate', async () => {
  const rows = ['one', 'two'].map((key, index) => ({ row_key: key, input_revision: '1', field_revisions: {},
    category_id: '1', media_account_id: '18', composite_output_id: String(index + 1), content: {} }));
  const requested = [];
  generate.mockImplementation(async ({ items }, { onEvent }) => {
    requested.push(items.map(item => item.row_key));
    for (const item of items) {
      if (item.row_key === 'two' && requested.length === 1) {
        onEvent({ event: 'item_error', data: { ...item, message: '请重试' } });
      } else {
        onEvent({ event: 'item_result', data: { ...item, result: {
          content: { description: `简介 ${item.row_key}` }, field_revisions: item.field_revisions,
        } } });
      }
    }
  });
  let state;
  const props = reactive({ platform: 'bilibili', rows, outputFor: () => ({}), labelFor: row => row.row_key });
  await renderToString(createSSRApp({ setup() {
    state = BatchSelectedPreparation.setup(props, { emit: vi.fn(), expose: () => {} });
    return () => null;
  } }));
  state.chosen.value = ['ai'];
  state.fields.value = ['description'];
  await state.prepare();
  expect(state.rowsReviewed.value.two.errors).toEqual(['请重试']);
  state.rowsReviewed.value.one.values.description = '人工审阅后的简介';
  await state.prepare(['two']);
  expect(requested).toEqual([['one', 'two'], ['two']]);
  expect(state.rowsReviewed.value.one.values.description).toBe('人工审阅后的简介');
  expect(state.rowsReviewed.value.two.values.description).toBe('简介 two');
  expect(state.rowsReviewed.value.two.errors).toEqual([]);
});
