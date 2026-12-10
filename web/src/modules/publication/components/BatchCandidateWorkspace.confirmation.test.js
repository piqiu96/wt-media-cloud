import { createSSRApp, reactive } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { afterEach, expect, it, vi } from 'vitest';
import { emptyBatch } from '../batchPreparation.js';
import Workspace from './BatchCandidateWorkspace.vue';

const { validate, readImage, savePublicationCrop, encodeCoverCrop, toast } = vi.hoisted(() => ({
  validate: vi.fn(), readImage: vi.fn(), savePublicationCrop: vi.fn(), encodeCoverCrop: vi.fn(),
  toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() },
}));
vi.mock('../../../shared/api/publication.js',()=>({createPublicationBatchClient:()=>({validate}),createPublicationClient:()=>({})}));
vi.mock('../../../shared/api/files.js', () => ({ createFilesClient: () => ({ readImage, savePublicationCrop }) }));
vi.mock('../../../shared/ui/feedback/index.js', () => ({ feedback: { toast } }));
vi.mock('../coverCrop.js', async importOriginal => ({ ...await importOriginal(), encodeCoverCrop }));
afterEach(() => vi.unstubAllGlobals());

async function setup(extra = {}) {
  const form = reactive(emptyBatch());
  form.targets = [{category_id:'2',target_count:2}];
  form.config.candidates = ['a','b'].map(key=>({row_key:key,media_account_id:'3',composite_output_id:key,
    category_id:'2',input_revision:'1',field_revisions:{},content:{description:'标题',cover_file_id:'4',portrait_cover_file_id:'5',declaration:'无需声明'}}));
  const output = { category_id: '2', team_id: '7', platforms: ['baidu'], occupancy_status: 'none', video: { status: 'ready' } };
  const catalog = { accounts: new Map([['3', { eligible: true }]]), outputs: new Map([['a', output], ['b', output]]) };
  const props = reactive({form,recipes:{},coverFiles:{},categories:[],catalog,actor:{team_id:'7'},validationIssues:[],...extra});
  const emit = vi.fn();
  let state;
  await renderToString(createSSRApp({setup(_,context){state=Workspace.setup(props,{...context,emit});return()=>null;}}));
  return {form,state,catalog:props.catalog,emit};
}

it('confirms every valid row in one click and reports invalid rows without requiring execution settings', async () => {
  const {form,state} = await setup();
  validate.mockResolvedValueOnce({issues:[{row_key:'a',field:'confirmed',code:'confirmation_required'},
    {row_key:'b',field:'cover_file_id',message:'封面不可用'}]});
  await state.confirmAll();
  expect(form.config.candidates.map(row=>!!row.content.confirmed)).toEqual([true,false]);
  expect(form.execution_setting.exception_task_limit).toBeNull();
  expect(state.confirmationRows.value.b.message).toBe('封面不可用');
  expect(toast.info).toHaveBeenCalledWith('已确认 1 条，1 条待完善');
});

it.each([
  { platform: 'baidu', slot: 'baidu-portrait', width: 540, cover: '10', secondary: 'portrait_cover_file_id', second: '11', title: 'description' },
  { platform: 'bilibili', slot: 'bilibili-feed', width: 960, cover: '11', secondary: 'space_cover_file_id', second: '10', title: 'title' },
])('writes the source title and both $platform cover ratios together on one candidate', async fixture => {
  const { form, state, catalog, emit } = await setup({ preparedSources: new Set(), coverDraftKey: () => 'draft-key' });
  const thumbnail = { file_id: '10', width: 1280, height: 720, resource_path: '/thumbnail' };
  catalog.outputs.set('a', { ...catalog.outputs.get('a'), thumbnail, name: '合成文件名', material_title: '素材原题' });
  form.platform = fixture.platform;
  form.config.candidates[0].content = { declaration: '无需声明' };
  const close = vi.fn();
  vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 1280, height: 720, close })));
  const jpeg = new Blob(['crop'], { type: 'image/jpeg' });
  readImage.mockResolvedValueOnce(new Uint8Array([1, 2, 3]));
  encodeCoverCrop.mockResolvedValueOnce(jpeg);
  savePublicationCrop.mockClear().mockResolvedValueOnce({
    id: '11', resource_path: '/cropped', metadata: { width: fixture.width, height: 720, format: 'jpeg' },
  });
  await state.prepareDefaults();
  await state.prepareDefaults();
  expect(savePublicationCrop).toHaveBeenCalledExactlyOnceWith('draft-key', fixture.slot, jpeg);
  expect(close).toHaveBeenCalledOnce();
  expect(form.config.candidates[0]).toMatchObject({
    input_revision: '1',
    content: { [fixture.title]: '素材原题', cover_file_id: fixture.cover, [fixture.secondary]: fixture.second, confirmed: false },
  });
  expect(emit.mock.calls.filter(([event]) => event === 'changed')).toHaveLength(1);
  expect(form.config.candidates[1].content.description).toBe('标题');
});

it('saves a manual edit and confirms it only after the server validates the changed row', async () => {
  const {form,state} = await setup();
  state.openEditor(form.config.candidates[0]);
  state.editDraft({description:'人工改写'});
  expect(form.config.candidates[0].content.description).toBe('标题');
  validate.mockImplementationOnce(async input=>{
    expect(input.config.candidates[0].content.description).toBe('人工改写');
    return {issues:[]};
  });
  await state.saveEditor();
  expect(form.config.candidates[0]).toMatchObject({content:{description:'人工改写',confirmed:true},field_revisions:{description:'1',confirmed:'1'}});
  expect(form.config.candidates[1].content.confirmed).toBeUndefined();
});

it('saves the current row before opening the next row in the same filtered order', async () => {
  const { form, state } = await setup();
  state.openEditor(form.config.candidates[0]);
  state.editDraft({ description: '逐条审阅' });
  validate.mockResolvedValueOnce({ issues: [] });
  await state.saveEditor(true);
  expect(form.config.candidates[0].content).toMatchObject({ description: '逐条审阅', confirmed: true });
  expect(state.active.value.row_key).toBe('b');
});

it('keeps the inline field open and the original row unchanged when validation fails', async () => {
  const { form, state } = await setup();
  state.openInline(form.config.candidates[0], 'copy');
  state.inline.value.value = '尚未保存的文案';
  validate.mockRejectedValueOnce(new Error('读取失败'));
  await state.saveInline();
  expect(state.inline.value).toMatchObject({ value: '尚未保存的文案', error: '读取失败' });
  expect(form.config.candidates[0].content.description).toBe('标题');
});
