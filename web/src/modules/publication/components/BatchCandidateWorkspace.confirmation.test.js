import { createSSRApp, reactive } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { expect, it, vi } from 'vitest';
import { emptyBatch } from '../batchPreparation.js';
import Workspace from './BatchCandidateWorkspace.vue';

const { validate } = vi.hoisted(() => ({validate:vi.fn()}));
vi.mock('../../../shared/api/publication.js',()=>({createPublicationBatchClient:()=>({validate}),createPublicationClient:()=>({})}));

async function setup() {
  const form = reactive(emptyBatch());
  form.targets = [{category_id:'2',target_count:2}];
  form.config.candidates = ['a','b'].map(key=>({row_key:key,media_account_id:'3',composite_output_id:key,
    category_id:'2',input_revision:'1',field_revisions:{},content:{description:'标题',cover_file_id:'4',portrait_cover_file_id:'5',declaration:'无需声明'}}));
  const props = reactive({form,recipes:{},coverFiles:{},categories:[],catalog:{},validationIssues:[]});
  let state;
  await renderToString(createSSRApp({setup(_,context){state=Workspace.setup(props,context);return()=>null;}}));
  return {form,state};
}

it('confirms every valid row in one click and reports invalid rows without requiring execution settings', async () => {
  const {form,state} = await setup();
  validate.mockResolvedValueOnce({issues:[{row_key:'a',field:'confirmed',code:'confirmation_required'},
    {row_key:'b',field:'cover_file_id',message:'封面不可用'}]});
  await state.confirmAll();
  expect(form.config.candidates.map(row=>!!row.content.confirmed)).toEqual([true,false]);
  expect(form.execution_setting.exception_task_limit).toBeNull();
  expect(state.confirmationRows.value.b.message).toBe('封面不可用');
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
