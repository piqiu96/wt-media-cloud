import { createSSRApp, reactive, ref } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { beforeEach, expect, it, vi } from 'vitest';
import { feedback } from '../../../shared/ui/feedback/index.js';
import BatchResourceSetup from './BatchResourceSetup.vue';
const { allocate, accounts, outputs } = vi.hoisted(() => ({allocate:vi.fn(),accounts:vi.fn(),outputs:vi.fn()}));

vi.mock('../../../shared/ui/feedback/index.js', () => ({ feedback: { confirmWarning: vi.fn(async () => true) } }));
vi.mock('../../../shared/api/publication.js', () => ({
  createPublicationBatchClient: () => ({ resources: vi.fn(async () => ({})), allocate, accounts }),
  createPublicationClient: () => ({ outputs }),
}));
vi.mock('../usePublicationPlatforms.js', () => ({ usePublicationPlatforms: () => ({
  options: ref([{ value: 'baidu', label: '百家号' }, { value: 'bilibili', label: 'B站' }]), loading: ref(false), error: ref(''), ruleFor: () => ({}),
}) }));

beforeEach(() => vi.clearAllMocks());
async function setup(extra = {}) {
  let state;
  const props = reactive({ form: { platform: 'baidu', targets: [{ category_id: '1', target_count: 1 }],
    config: { accounts: [{ media_account_id: '7', limit: 1 }], output_ids: ['8'], manual_pairs: [], candidates: [{ row_key: 'row' }] } },
    catalog: {}, categories: [], actor: {}, recipes: { row: { title: '原封面' } }, coverFiles: { row: '9' }, ...extra });
  await renderToString(createSSRApp({ setup(_props, context) { state = BatchResourceSetup.setup(props, context); return () => null; } }));
  return { state, props };
}
it('preserves saved batch platform, candidates and cover inputs without asking to clear them', async () => {
  const { state, props } = await setup({ platformLocked: true });
  const before = JSON.stringify(props);
  await state.changePlatform('bilibili');
  expect(JSON.stringify(props)).toBe(before);
  expect(feedback.confirmWarning).not.toHaveBeenCalled();
  expect(state.platformFixed.value).toBe(true);
});
it.each(['creation', 'copy'])('allows confirmed platform selection for %s', async () => {
  const { state, props } = await setup({ platformLocked: false });
  await state.changePlatform('bilibili');
  expect(props.form.platform).toBe('bilibili');
  expect(props.form.config).toEqual({ accounts: [], output_ids: [], manual_pairs: [], candidates: [] });
  expect(props.form.targets).toEqual([{ category_id: '1', target_count: 1 }]);
  expect(props.recipes).toEqual({});
  expect(props.coverFiles).toEqual({});
  expect(feedback.confirmWarning).toHaveBeenCalledOnce();
});
it('rechecks the platform lock if editing state changes during confirmation', async () => {
  const { state, props } = await setup({ platformLocked: false });
  feedback.confirmWarning.mockImplementationOnce(async () => { props.platformLocked = true; return true; });
  await state.changePlatform('bilibili');
  expect(props.form.platform).toBe('baidu');
  expect(props.form.config.candidates).toHaveLength(1);
});
it('distributes verified inventory into editable targets and preserves the existing pair until auto matching', async () => {
 const { state, props } = await setup();
 props.form.targets.push({ category_id:'2', target_count:1 });
 props.form.recommendation_quantity = 5;
 state.inventory.value = {
   '1': { as_of:'2026-12-08T00:00:00Z', available_output_count:2, unknown_output_count:0 },
   '2': { as_of:'2026-12-08T00:00:00Z', available_output_count:7, unknown_output_count:0 },
 };
 state.distributeInventory();
 expect(props.form.targets).toEqual([{category_id:'1',target_count:2},{category_id:'2',target_count:3}]);
 expect(props.form.config.candidates).toEqual([{row_key:'row'}]);
 expect(props.form.config.output_ids).toEqual(['8']);
});


it.each([['42', ['8', '10']], [undefined, ['10']]])('allocates compatible outputs using edit context %s', async (batchId, available) => {
 const base = {category_id:'1',team_id:'10',platforms:['baidu'],video:{status:'ready'}};
 const own = {...base,id:'8',occupancy_status:'soft_reserved',reserved_batch:{id:'42',name:'本批'}};
 const other = {...base,id:'9',occupancy_status:'soft_reserved'};
 const free = {...base,id:'10',occupancy_status:'none'};
 accounts.mockResolvedValue({items:[],total:0});
 outputs.mockResolvedValue({items:[own,other,free],total:3});
 allocate.mockResolvedValue({config:{candidates:[]}});
 const {state,props} = await setup({actor:{team_id:'10'},validationContext:batchId && {batch_id:batchId,expected_revision:'3'},
   catalog:{outputs:new Map([['8',own]]),remember() {}}});
 props.form.targets[0].target_count = 2;
 await state.allocate();
 expect(allocate.mock.calls[0][0]).toEqual({platform:'baidu',targets:[{category_id:'1',target_count:2}],
   accounts:[{media_account_id:'7',limit:1}],output_ids:available,manual_pairs:[],...(batchId && {batch_id:batchId})});
});
