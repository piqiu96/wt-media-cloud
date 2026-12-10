import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { beforeEach, expect, it, vi } from 'vitest';

const services = vi.hoisted(() => ({
  session: { me: vi.fn() },
  files: { get: vi.fn() },
  draft: { get: vi.fn(), save: vi.fn(), clear: vi.fn(), remember: vi.fn(), persistent: false },
  chooseDraft: vi.fn(),
  images: { getImageAsset: vi.fn() },
  publication: { platformRules: vi.fn(), copy: vi.fn(), outputs: vi.fn(), findByRequest: vi.fn(), get: vi.fn(), attempt: vi.fn(), list: vi.fn(), edit: vi.fn(), create: vi.fn(), start: vi.fn(), recheck: vi.fn(), retry: vi.fn(), cancel: vi.fn(), abandon: vi.fn() },
  compose: { getComposeOutput: vi.fn() },
  accounts: { get: vi.fn() },
  human: vi.fn(),
  manual: vi.fn(),
}));
vi.mock('../../../shared/api/publicationRun.js',()=>({handlePublicationHuman:services.human,prepareManualPublication:services.manual,nativePublicationDesktop:()=>true}));
vi.mock('../../../shared/api/image.js', () => ({ createImageClient: () => services.images }));
vi.mock('../../../shared/api/session.js', () => ({ createSessionClient: () => services.session }));
vi.mock('../../../shared/api/publicationDraft.js', () => ({ createPublicationDraftClient: () => services.draft }));
vi.mock('../draftRecovery.js', async importOriginal => ({ ...(await importOriginal()), choosePublicationDraft: services.chooseDraft }));
vi.mock('../../../shared/api/publication.js', () => ({ createPublicationClient: () => services.publication }));
vi.mock('../../../shared/api/compose.js', () => ({ createComposeClient: () => services.compose }));
vi.mock('../../../shared/api/mediaAccounts.js', () => ({ createMediaAccountClient: () => services.accounts }));
vi.mock('../../../shared/api/files.js', () => ({ createFilesClient: () => services.files }));
vi.mock('../../../shared/ui/feedback/index.js', () => ({ feedback: { toast: { error: vi.fn(), info: vi.fn(), success: vi.fn() }, confirmWarning: vi.fn(async () => true) } }));
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), useRouter: () => ({ push: vi.fn() }), onBeforeRouteLeave: vi.fn() }));
import PublishingPage from './PublishingPage.vue';
import { feedback } from '../../../shared/ui/feedback/index.js';

const task = id => ({
  id, operator_id: '9', revision: '1', status: 'pending', can_cancel: true, request_key: `request-${id}`,
  category_id: '1', media_account_id: '9', composite_output_id: '10', platform: 'baidu',
  content: { description: `标题-${id}`, cover_file_id: '11', portrait_cover_file_id:'12', declaration: '无需声明', confirmed: true },
  resources: {},
});
const history = [{ id: 'attempt-A', attempt_no: 1, input_snapshot: { content: { description: '仅属于任务A的历史快照' } } }];
let state;

const bilibiliContent = () => ({ title:'B站独立标题', description:'独立简介', cover_file_id:'11', space_cover_file_id:'13', confirmed:true,
  bilibili:{ partition_id:1008, partition_name:'游戏', tags:['游戏'], statement:'内容含营销信息', visibility:'public', rights_reserved:false } });

it('saves a Bilibili task with separate title/options and space cover without Baidu fields', async () => {
  const original = { ...task('B'), platform:'bilibili', content:{ ...bilibiliContent(), portrait_cover_file_id:'0', topics:'', declaration:'' } };
  services.publication.get.mockResolvedValue(original);
  await state.edit(original);
  expect(state.primaryProfile.value.aspect).toEqual([4,3]);
  expect(state.secondaryProfile.value.file).toBe('space_cover_file_id');
  await state.submit();
  const sent = services.publication.edit.mock.calls[0][1].content;
  expect(sent).toEqual(bilibiliContent());
  expect(state.formError.value).toBe('');
});

it('keeps the Bilibili platform when changing category and clears old content', async () => {
  await state.openCreate();
  state.form.value.platform='bilibili';
  state.form.value.content=bilibiliContent();
  await state.changeCategory('2');
  expect(state.form.value.platform).toBe('bilibili');
  expect(state.form.value.category_id).toBe('2');
  expect(state.form.value.content.title).toBe('');
  expect(state.form.value.content.bilibili.statement).toBe('内容无需标注');
  expect(state.form.value.content.confirmed).toBe(false);
});

it('captures Bilibili draft references separately from old portrait cover metadata', async () => {
  await state.openCreate();
  state.form.value.platform='bilibili';
  state.form.value.content={...bilibiliContent(),portrait_cover_file_id:'0'};
  state.portraitCover.value={image_asset_id:'15',origin:'image',resource_path:'/private-read-url'};
  const saved=state.draftPayload();
  expect(saved.form.platform).toBe('bilibili');
  expect(saved.form.content.space_cover_file_id).toBe('13');
  expect(saved.form.content).not.toHaveProperty('portrait_cover_file_id');
  expect(saved.space_image_asset_id).toBe('15');
  expect(saved).not.toHaveProperty('portrait_image_asset_id');
  expect(JSON.stringify(saved)).not.toContain('/private-read-url');
});
beforeEach(async () => {
  vi.clearAllMocks();
  services.session.me.mockResolvedValue({ id: '9', role: 'operator' });
  services.draft.get.mockResolvedValue({ payload: null, revision: '0', saved_at: null, schema_version: 1 });
  services.draft.save.mockResolvedValue({ revision: '1' });
  services.draft.clear.mockResolvedValue({ revision: '2' });
  services.publication.platformRules.mockResolvedValue({ revision: '1', platforms: [{ platform: 'baidu', enabled: true }, { platform: 'bilibili', enabled: false }] });
  services.publication.get.mockImplementation(async id => task(id));
  services.publication.attempt.mockImplementation(async id => id === 'A' ? history : []);
  services.publication.outputs.mockResolvedValue({ items: [{ id: 10, composite_output_id: "10", occupied: false }] });
  services.publication.list.mockResolvedValue({ items: [], total: 0, summary: {} });
  services.publication.edit.mockImplementation(async (id, input) => ({ ...task(id), content: input.content, revision: '2' }));
  services.publication.create.mockImplementation(async input => ({ ...input, id: 'C', revision: '1', status: 'pending' }));
  services.accounts.get.mockResolvedValue({ id: '9', user_id: '9', role: 'operator' });
  services.compose.getComposeOutput.mockResolvedValue({ output: { id: '10' } });
  // Mount the real page's setup without its visual shell. Navigation and save
  // handlers run unchanged; only external APIs and feedback are substituted.
  await renderToString(createSSRApp({ setup(props, context) { state = PublishingPage.setup(props, context); return () => null; } }));
});

it('does not show task A attempts after editing and saving task B from the list', async () => {
  await state.openDetail(task('A'));
  expect(state.attempts.value).toEqual(history);
  await state.back();
  expect(state.view.value).toBe('list');
  await state.edit(task('B'));
  expect(state.view.value).toBe('form');
  await state.submit();
  expect(services.publication.edit).toHaveBeenCalledWith('B', expect.objectContaining({ expected_revision: '1' }));
  expect(state.formError.value).toBe('');
  expect(state.view.value).toBe('detail');
  expect(state.detail.value.id).toBe('B');
  expect(state.attempts.value).toEqual([]);
});

it('returns to the same task and its execution history after opening edit from detail', async () => {
  const failed = { ...task('A'), status: 'failed', can_edit_failed: true, current_attempt_id: 'attempt-A' };
  services.publication.get.mockResolvedValue(failed);
  await state.openDetail(failed);
  await state.edit(failed);
  expect(state.view.value).toBe('form');
  await state.back();
  expect(state.view.value).toBe('detail');
  expect(state.detail.value.id).toBe('A');
  expect(state.attempts.value).toEqual(history);
  await state.back();
  expect(state.view.value).toBe('list');
});

it('shows Edit for a safely failed task and reloads the same history after saving', async () => {
  const failed = { ...task('A'), status: 'failed', can_edit_failed: true, current_attempt_id: 'attempt-A' };
  expect(state.taskActions(failed).map(action => action.key)).toContain('edit');
  expect(state.taskActions(failed).map(action => action.key)).not.toContain('start');
  expect(state.taskActions({ ...failed, can_edit_failed: false }).map(action => action.key)).not.toContain('edit');
  services.publication.get.mockResolvedValue(failed);
  services.publication.edit.mockImplementation(async (id, input) => ({ ...failed, content: input.content, revision: '2' }));
  await state.edit(failed);
  state.form.value.content.description = '修改后的内容';
  await state.submit();
  expect(state.detail.value.status).toBe('failed');
  expect(state.detail.value.content.description).toBe('修改后的内容');
  expect(state.attempts.value).toEqual(history);
  expect(services.publication.retry).not.toHaveBeenCalled();
});

it('offers execution after saving without carrying over another task history', async () => {
  await state.openDetail(task('A'));
  expect(state.attempts.value).toEqual(history);
  await state.back();
  await state.openCreate();
  state.form.value = { ...state.form.value, ...task('C') };
  await state.submit();
  expect(services.publication.create).toHaveBeenCalledOnce();
  expect(state.formError.value).toBe('');
  expect(state.view.value).toBe('list');
  expect(state.readyTask.value.id).toBe('C');
  expect(services.publication.start).not.toHaveBeenCalled();
  expect(state.attempts.value).toEqual([]);
  state.closeReady();
  expect(state.readyTask.value).toBeNull();
  await state.openDetail(task('A'));
  expect(state.attempts.value).toEqual(history);
});

it('refreshes the executing task and its history without leaving its detail', async () => {
  await state.openDetail(task('A'));
  state.detail.value.status = 'running';
  services.publication.get.mockResolvedValue({ ...task('A'), status: 'reviewing' });
  services.publication.attempt.mockResolvedValue([{ id: 'accepted-attempt', status: 'reviewing' }]);
  await state.refreshExecution();
  expect(state.view.value).toBe('detail');
  expect(state.detail.value.status).toBe('reviewing');
  expect(state.attempts.value[0].id).toBe('accepted-attempt');
  expect(state.needsExecutionRefresh.value).toBe(true);
  expect(state.executionRefreshInterval.value).toBe(30000);
});

it('opens task detail even when the execution records are unavailable', async () => {
  services.publication.attempt.mockRejectedValueOnce(new Error('记录服务暂不可用'));
  await state.openDetail(task('A'));
  expect(state.view.value).toBe('detail');
  expect(state.detail.value.id).toBe('A');
  expect(state.executionHistoryError.value).toBe('记录服务暂不可用');
  expect(state.attempts.value).toEqual([]);
});

it('shows a terminal task update while keeping the last successful history until refreshed', async () => {
  await state.openDetail(task('A'));
  state.detail.value.status = 'running';
  services.publication.get.mockResolvedValue({ ...task('A'), status: 'failed' });
  services.publication.attempt.mockRejectedValueOnce(new Error('连接超时'));
  await state.refreshExecution();
  expect(state.detail.value.status).toBe('failed');
  expect(state.attempts.value).toEqual(history);
  expect(state.executionHistoryError.value).toBe('连接超时');
  expect(state.needsExecutionRefresh.value).toBe(false);

  const updated = [{ id: 'attempt-A', status: 'completed', result_status: 'failed' }];
  services.publication.attempt.mockResolvedValue(updated);
  await state.refreshExecution({ manual: true });
  expect(state.attempts.value).toEqual(updated);
  expect(state.executionHistoryError.value).toBe('');
});

it('does not overwrite a new task detail with an earlier background response', async () => {
  await state.openDetail(task('A'));
  state.detail.value.status = 'running';
  let finish;
  services.publication.get.mockImplementation(id => id === 'A'
    ? new Promise(resolve => { finish = resolve; }) : Promise.resolve(task(id)));
  const pending = state.refreshExecution();
  await state.openDetail(task('B'));
  finish({ ...task('A'), status: 'reviewing' });
  await pending;
  expect(state.detail.value.id).toBe('B');
  expect(state.attempts.value).toEqual([]);
});

it('skips overlapping refreshes and leaves editing and result verification alone', async () => {
  await state.openDetail(task('A'));
  state.detail.value.status = 'running';
  services.publication.get.mockClear();
  state.busy.value = true;
  await state.refreshExecution();
  state.busy.value = false;
  state.recoveryVisible.value = true;
  await state.refreshExecution();
  state.recoveryVisible.value = false;
  state.view.value = 'form';
  await state.refreshExecution();
  expect(services.publication.get).not.toHaveBeenCalled();
  state.view.value = 'detail';
  let finish;
  services.publication.get.mockImplementation(() => new Promise(resolve => { finish = resolve; }));
  const pending = state.refreshExecution();
  await state.refreshExecution();
  expect(services.publication.get).toHaveBeenCalledOnce();
  finish({ ...task('A'), status: 'failed' });
  await pending;
});


it('closing draft recovery preserves the previous input and current page', async () => {
  services.draft.get.mockResolvedValue({ payload: { form: task('D') }, revision: '1' });
  services.chooseDraft.mockResolvedValue(null);
  await state.openCreate();
  expect(state.view.value).toBe('list');
  expect(services.draft.clear).not.toHaveBeenCalled();
});

it('saves creation input before posting and clears only after a confirmed task', async () => {
  await state.openCreate();
  state.form.value = { ...state.form.value, ...task('C') };
  await state.submit();
  expect(services.draft.save.mock.invocationCallOrder[0]).toBeLessThan(services.publication.create.mock.invocationCallOrder[0]);
  expect(services.draft.clear.mock.invocationCallOrder[0]).toBeGreaterThan(services.publication.create.mock.invocationCallOrder[0]);
});

it('preserves uncertain creation and queries the original key before any repost', async () => {
  await state.openCreate();
  state.form.value = { ...state.form.value, ...task('C') };
  services.publication.create.mockRejectedValueOnce(new Error('断网'));
  await state.submit();
  expect(state.pendingRequest.value.request_key).toBe('request-C');
  expect(services.draft.clear).not.toHaveBeenCalled();
  services.publication.findByRequest.mockResolvedValue(task('C'));
  await state.submit();
  expect(services.publication.findByRequest).toHaveBeenCalledWith('request-C');
  expect(services.publication.create).toHaveBeenCalledTimes(1);
  expect(state.view.value).toBe('list');
  expect(state.readyTask.value.id).toBe('C');
});

it('keeps the created task visible when clearing local input fails', async () => {
  await state.openCreate();
  state.form.value = { ...state.form.value, ...task('C') };
  services.draft.clear.mockRejectedValueOnce(new Error('本机保存冲突'));
  await state.submit();
  expect(state.view.value).toBe('list');
  expect(state.readyTask.value.id).toBe('C');
  expect(state.error.value).toContain('任务已创建');
  expect(state.pendingRequest.value).toBeNull();
});

it('restores human text when a selected resource is unavailable without silently replacing it', async () => {
  const old = task('D');
  services.draft.get.mockResolvedValue({ payload: { form: old, schedule: '', image_asset_id: '' }, revision: '2' });
  services.chooseDraft.mockResolvedValue('continue');
  services.accounts.get.mockRejectedValueOnce(new Error('无权限'));
  services.publication.outputs.mockRejectedValueOnce(new Error('已删除'));
  await state.openCreate();
  expect(state.form.value.content.description).toBe(old.content.description);
  expect(state.form.value.media_account_id).toBe('9');
  expect(state.form.value.composite_output_id).toBe('10');
  expect(state.form.value.content.confirmed).toBe(false);
  expect(state.account.value).toBeNull();
  expect(state.output.value).toBeNull();
  await state.submit();
  expect(services.publication.create).not.toHaveBeenCalled();
});

it('reselecting the same image preserves confirmation', async () => {
  await state.openCreate();
  state.form.value.content.cover_file_id = '11';
  state.form.value.content.confirmed = true;
  state.applyCoverSelection(state.primaryProfile.value, { id: '11', width: 1280, height: 720 });
  expect(state.form.value.content.confirmed).toBe(true);
  state.applyCoverSelection(state.primaryProfile.value, { id: '12', width: 1280, height: 720 });
  expect(state.form.value.content.confirmed).toBe(false);
});


it('reselects an unavailable original account after it becomes available without clearing unchanged confirmation', async () => {
  await state.openCreate();
  state.form.value.media_account_id = '9';
  state.form.value.content.confirmed = true;
  state.account.value = null;
  state.draftResourceIssue.value.account = '原账号不可用';
  state.picker.value = 'account';
  state.picked({ id: '9', user_id: '9', platform: 'baidu' });
  expect(state.account.value.id).toBe('9');
  expect(state.draftResourceIssue.value.account).toBeFalsy();
  expect(state.form.value.content.confirmed).toBe(true);
});

it('does not apply a previous new-draft resource error to editing an existing task', async () => {
  state.draftResourceIssue.value = { account: '上一份草稿的错误' };
  await state.edit(task('B'));
  await state.submit();
  expect(services.publication.edit).toHaveBeenCalledOnce();
  expect(state.view.value).toBe('detail');
});

it('keeps an unreadable cover reference through another explicit save', async () => {
  const old = task('D');
  services.draft.get.mockResolvedValue({ payload: { form: old, image_asset_id: '22' }, revision: '2' });
  services.chooseDraft.mockResolvedValue('continue');
  services.images.getImageAsset.mockRejectedValueOnce(new Error('网络不可用'));
  await state.openCreate();
  state.form.value.content.description = '新的人工稿';
  await state.saveDraft();
  expect(services.draft.save).toHaveBeenCalledWith(expect.objectContaining({ image_asset_id: '22', form: expect.objectContaining({ content: expect.objectContaining({ description: '新的人工稿' }) }) }));
});

it('rechecks cancellation against the original list revision before showing a decision', async () => {
 services.publication.get.mockResolvedValue({...task('A'),status:'running',revision:'2',current_attempt_id:'21'});
 await state.openTermination(task('A'),'cancel');
 expect(state.terminationVisible.value).toBe(false);
 expect(services.publication.cancel).not.toHaveBeenCalled();
 expect(feedback.toast.error).toHaveBeenCalledWith(expect.stringContaining('状态已变化'));
 expect(state.error.value).toBe('');
});
it('submits cancellation once and refreshes after a lost reply', async () => {
 await state.openTermination(task('A'),'cancel');
 expect(state.terminationVisible.value).toBe(true);
 services.publication.cancel.mockRejectedValue(new Error('响应中断'));
 await state.saveTermination({expected_revision:'1'});
 expect(services.publication.cancel).toHaveBeenCalledTimes(1);
 expect(services.publication.list).toHaveBeenCalled();
 expect(state.terminationError.value).toContain('查询核对');
 expect(state.terminationVisible.value).toBe(true);
});
it('keeps abandonment evidence on failure and sends the frozen original attempt', async () => {
 const failed = {...task('A'),status:'failed',current_attempt_id:'21'};
 services.publication.get.mockResolvedValue(failed);
 await state.openTermination(failed,'abandon');
 const input = {expected_revision:'1',attempt_id:'21',evidence:{basis:'原账号现场核实，没有可继续发布稿件'}};
 services.publication.abandon.mockRejectedValue(new Error('任务已变化'));
 await state.saveTermination(input);
 expect(services.publication.abandon).toHaveBeenCalledWith('A',input);
 expect(state.terminationTask.value.current_attempt_id).toBe('21');
 expect(state.terminationVisible.value).toBe(true);
});

it('uses the real output thumbnail by default and follows an output change without replacing a chosen image', async () => {
 await state.openCreate();
 state.setOutput({id:'10',material_title:'新成片',thumbnail:{file_id:'9007199254740993',resource_path:'/api/v1/file-resources/'+'a'.repeat(64),width:720,height:405}});
 expect(state.form.value.content.cover_file_id).toBe('9007199254740993');
 expect(state.cover.value.origin).toBe('output');
 state.setOutput({id:'11',thumbnail:{file_id:'21',width:640,height:360}});
 expect(state.form.value.content.cover_file_id).toBe('');
 state.setOutput({id:'12',thumbnail:null});
 expect(state.form.value.content.cover_file_id).toBe('');
 state.cover.value={id:'88',image_asset_id:'3',origin:'image'};state.form.value.content.cover_file_id='88';
 state.setOutput({id:'13',thumbnail:{file_id:'99'}});
 expect(state.form.value.content.cover_file_id).toBe('88');
});
it('restores an output thumbnail only when the current exact output still owns the saved file', async () => {
 services.draft.get.mockResolvedValue({payload:{form:task('D'),cover_origin:'output',cover_output_id:'10'},revision:'1'});
 services.chooseDraft.mockResolvedValue('continue');
 services.publication.outputs.mockResolvedValue({items:[{id:'10',occupied:false,thumbnail:{file_id:'11',resource_path:'/api/v1/file-resources/'+'a'.repeat(64)}}]});
 await state.openCreate();
 expect(state.cover.value.origin).toBe('output');expect(state.draftResourceIssue.value.cover).toBeFalsy();
 services.publication.outputs.mockResolvedValue({items:[{id:'10',occupied:false,thumbnail:{file_id:'12'}}]});
 await state.openCreate();
 expect(state.form.value.content.cover_file_id).toBe('11');expect(state.draftResourceIssue.value.cover).toContain('原封面不可用');
});

it('keeps output cover provenance through an offline draft save so it can recover later', async () => {
 const payload={form:task('D'),cover_origin:'output',cover_output_id:'10'};
 services.draft.get.mockResolvedValue({payload,revision:'1'});services.chooseDraft.mockResolvedValue('continue');
 services.publication.outputs.mockRejectedValue(new Error('offline'));
 await state.openCreate();
 await state.saveDraft();
 const saved=services.draft.save.mock.calls.at(-1)[0];
 expect(saved.cover_origin).toBe('output');expect(saved.cover_output_id).toBe('10');expect(saved.form.content.cover_file_id).toBe('11');
 services.draft.get.mockResolvedValue({payload:saved,revision:'2'});
 services.publication.outputs.mockResolvedValue({items:[{id:'10',occupied:false,thumbnail:{file_id:'11',resource_path:'/api/v1/file-resources/'+'a'.repeat(64)}}]});
 await state.openCreate();
 expect(state.cover.value.origin).toBe('output');expect(state.draftResourceIssue.value.cover).toBeFalsy();
});

it('preserves a rendered cover and confirmation when reselecting the same output', async()=>{
 await state.openCreate();const o={id:'71',thumbnail:{file_id:'81'}};state.setOutput(o);
 state.coverConfig.value={method:'template',background_mode:'business',background_source:'output'};
 state.cover.value={id:'91',origin:'template'};state.form.value.content.cover_file_id='91';state.form.value.content.cover_render={title:'实际标题'};state.form.value.content.confirmed=true;
 state.setOutput({...o,thumbnail:{...o.thumbnail}});
 expect(state.form.value.content.cover_file_id).toBe('91');expect(state.form.value.content.confirmed).toBe(true);
 state.setOutput({...o,thumbnail:{file_id:'82'}});expect(state.form.value.content.cover_file_id).toBe('');expect(state.form.value.content.confirmed).toBe(false);
});
it('keeps the frozen generated cover through draft restore without rereading the current template',async()=>{
 const ref={template_id:'8',published_revision:2,title:'实际标题',background_image_asset_id:'0',background_output_id:'10',render_input_hash:'a'.repeat(64)};
 const draft=task('D');draft.content.cover_render=ref;
 services.images.getCover=vi.fn().mockResolvedValue({file:{id:'11',resource_path:'/actual'},snapshot:{...ref,document:{backgroundMode:'business'}},render_input_hash:ref.render_input_hash});
 services.draft.get.mockResolvedValue({payload:{form:draft,cover_origin:'template'},revision:'1'});services.chooseDraft.mockResolvedValue('continue');
 await state.openCreate();expect(state.cover.value.origin).toBe('template');expect(state.draftResourceIssue.value.cover).toBeFalsy();
 await state.saveDraft();expect(services.draft.save.mock.calls.at(-1)[0].form.content.cover_render).toEqual(ref);
 expect(state.coverConfig.value.method).toBe('template');
});

it('shows the running stop request without claiming final cancellation', async () => {
 const running = {...task('A'), status:'running',current_attempt_id:'21',can_cancel:true};
 services.publication.get.mockResolvedValue(running);
 await state.openTermination(running,'cancel');
 expect(state.terminationVisible.value).toBe(true);
 services.publication.cancel.mockResolvedValue({...running,cancel_requested_at:'2026-11-21T00:00:00Z',can_cancel:false});
 await state.saveTermination({expected_revision:'1',reason:'停止当前安排'});
 expect(feedback.toast.success).toHaveBeenCalledWith('已请求安全停止，等待执行端确认；请查看任务结果');
 expect(state.terminationVisible.value).toBe(false);
});
it('hides running termination after submission permission or a previous stop request', async () => {
 expect(state.cancellable({...task('A'),status:'running',can_cancel:false})).toBe(false);
 expect(state.cancellable({...task('A'),status:'running',can_cancel:true,cancel_requested_at:'2026-11-21'})).toBe(false);
});

it('copies original output and human text into a new unconfirmed form',async()=>{
 services.publication.outputs.mockResolvedValue({items:[{id:10,composite_output_id:'10',category_id:'1',team_id:'7',platforms:['baidu'],occupied:true}]});
 services.publication.copy.mockResolvedValue({platform:'baidu',category_id:'1',composite_output_id:'10',content:{description:'可复用的人工文案',topics:'#话题',declaration:'无需声明'}});
 await state.copyTask({...task('A'),status:'published'});
 expect(services.publication.copy).toHaveBeenCalledWith('A','1');
 expect(state.view.value).toBe('form');expect(state.editing.value).toBe(null);
 expect(state.form.value.request_key).not.toBe('request-A');
 expect(state.form.value.content).toEqual({description:'可复用的人工文案',topics:'#话题',declaration:'无需声明',cover_file_id:'',portrait_cover_file_id:'',confirmed:false});
 expect(state.form.value.media_account_id).toBe('');expect(state.form.value.composite_output_id).toBe('10');
 expect(state.account.value).toBe(null);expect(state.output.value.id).toBe('10');expect(state.cover.value).toBe(null);
 expect(state.draftResourceIssue.value.output).toContain('占用');
 state.picker.value = 'account';
 state.picked({id:'9',user_id:'9',platform:'baidu',team_id:'7'});
 expect(state.form.value.composite_output_id).toBe('10');
 expect(state.draftResourceIssue.value.output).toContain('占用');
 expect(state.pendingRequest.value).toBe(null);expect(state.attempts.value).toEqual([]);
 expect(services.publication.create).not.toHaveBeenCalled();
 state.picker.value = 'output';
 state.picked({id:'99',category_id:'1',team_id:'7',platforms:['baidu'],video:{status:'ready'},material_title:'新成片默认标题'});
 expect(state.draftResourceIssue.value.output).toBeFalsy();
 expect(state.form.value.content.description).toBe('可复用的人工文案');
});
it('preserves copied text and output identity when the output lookup fails', async () => {
  services.publication.copy.mockResolvedValue({ platform: 'baidu', category_id: '1', composite_output_id: '10', content: { description: '原文案' } });
  services.publication.outputs.mockRejectedValueOnce(new Error('offline'));
  await state.copyTask({ ...task('A'), status: 'published' });
  expect(state.form.value.composite_output_id).toBe('10');
  expect(state.form.value.content.description).toBe('原文案');
  expect(state.draftResourceIssue.value.output).toContain('原成片不可用');
});
it('preserves an existing draft instead of replacing it with copied task text',async()=>{
 services.publication.copy.mockResolvedValue({platform:'baidu',category_id:'1',content:{description:'旧任务文案',topics:'',declaration:'无需声明'}});
 services.draft.get.mockResolvedValue({payload:{form:task('D'),schedule:''},revision:'2'});
 services.chooseDraft.mockResolvedValue('continue');
 await state.copyTask({...task('A'),status:'cancelled'});
 expect(state.form.value.request_key).toBe('request-D');expect(state.form.value.content.description).toBe('标题-D');
 expect(services.draft.clear).not.toHaveBeenCalled();expect(services.publication.create).not.toHaveBeenCalled();
});
it('keeps the list on rejected conditional copy and never initializes new work',async()=>{
 services.publication.copy.mockRejectedValue(new Error('原尝试尚未安全结束'));
 await state.copyTask({...task('A'),status:'failed'});
 expect(state.view.value).toBe('list');expect(state.error.value).toContain('尚未安全结束');
 expect(services.draft.get).not.toHaveBeenCalled();expect(services.publication.create).not.toHaveBeenCalled();
});

it('discards delayed copy content after the signed-in user changes before draft access',async()=>{
 let finish;services.publication.copy.mockImplementation(()=>new Promise(resolve=>{finish=resolve;}));
 const copying=state.copyTask({...task('A'),status:'published'});
 await vi.waitFor(()=>expect(finish).toBeTypeOf('function'));
 services.session.me.mockResolvedValue({id:'different-user',role:'operator'});
 finish({platform:'baidu',category_id:'1',content:{description:'原账号私有文案',topics:'',declaration:''}});
 await copying;
 expect(state.view.value).toBe('list');expect(services.draft.get).not.toHaveBeenCalled();expect(services.draft.clear).not.toHaveBeenCalled();
 expect(state.error.value).toContain('登录账号已变化');
});
it('does not clear an original draft after an account switch during the recovery choice',async()=>{
 services.publication.copy.mockResolvedValue({platform:'baidu',category_id:'1',content:{description:'原账号私有文案',topics:'',declaration:''}});
 services.draft.get.mockResolvedValue({payload:{form:task('D')},revision:'2'});
 services.chooseDraft.mockImplementation(async()=>{services.session.me.mockResolvedValue({id:'different-user',role:'operator'});return 'restart';});
 await state.copyTask({...task('A'),status:'published'});
 expect(services.draft.clear).not.toHaveBeenCalled();expect(state.view.value).toBe('list');
});
it('discards a copy response after the page has been disposed',async()=>{
 let finish;services.publication.copy.mockImplementation(()=>new Promise(resolve=>{finish=resolve;}));
 const copying=state.copyTask({...task('A'),status:'published'});
 await vi.waitFor(()=>expect(finish).toBeTypeOf('function'));
 state.invalidateCreation();
 finish({platform:'baidu',category_id:'1',content:{description:'迟到的文案',topics:'',declaration:''}});
 await copying;
 expect(services.draft.get).not.toHaveBeenCalled();expect(state.view.value).toBe('list');
});

it('handles human verification in the original task and retains retry context on a lost reply',async()=>{
 const waiting={...task('1'),revision:'5',status:'awaiting_human',current_attempt_id:'7'};
 services.publication.get.mockResolvedValue(waiting);
 services.human.mockResolvedValue({attempt_id:'7',status:'awaiting_human'});
 await state.openHumanScene(waiting);
 expect(services.human).toHaveBeenCalledWith({task:waiting,userId:'9'});
 expect(state.humanVisible.value).toBe(true);
 services.human.mockRejectedValueOnce(new Error('继续应答丢失'));
 await state.continueHumanScene();
 expect(state.humanVisible.value).toBe(true);
 expect(state.humanTask.value.revision).toBe('5');
 expect(state.humanError.value).toBe('继续应答丢失');
 services.human.mockResolvedValueOnce({attempt_id:'7',status:'running'});
 await state.continueHumanScene();
 expect(services.human).toHaveBeenLastCalledWith({task:waiting,userId:'9',resume:true});
 expect(state.humanVisible.value).toBe(false);
});
it('never continues an original scene after the signed-in user changes',async()=>{
 const waiting={...task('1'),status:'awaiting_human',current_attempt_id:'7'};
 services.publication.get.mockResolvedValue(waiting);
 services.human.mockResolvedValue({attempt_id:'7',status:'awaiting_human'});
 await state.openHumanScene(waiting);
 services.session.me.mockResolvedValue({id:'10',role:'operator'});
 await state.continueHumanScene();
 expect(services.human).toHaveBeenCalledTimes(1);
 expect(state.humanError.value).toContain('登录身份已变化');
 expect(state.humanVisible.value).toBe(true);
});

it('refreshes reviewing results and pauses while the human supplementation dialog is open',async()=>{
 const reviewing={...task('1'),status:'reviewing',revision:'5',current_attempt_id:'7'};
 services.publication.get.mockResolvedValue(reviewing);
 await state.openDetail(reviewing);
 expect(state.needsExecutionRefresh.value).toBe(true);
 expect(state.executionRefreshInterval.value).toBe(30000);
 services.publication.get.mockClear();
 state.recoveryVisible.value=true;
 await state.refreshExecution();
 expect(services.publication.get).not.toHaveBeenCalled();
 state.recoveryVisible.value=false;
 services.publication.get.mockResolvedValue({...reviewing,status:'published',revision:'6',work_id:'10',last_check_message:'指定作品已经公开'});
 await state.refreshExecution();
 expect(state.detail.value.status).toBe('published');
 expect(state.detail.value.work_id).toBe('10');
 expect(state.needsExecutionRefresh.value).toBe(false);
});

it('keeps the horizontal artwork when only the portrait configuration changes',async()=>{
 await state.openCreate();state.form.value.content.cover_file_id='11';
 state.cover.value={id:'11',origin:'template'};state.form.value.content.portrait_cover_file_id='12';
 state.form.value.content.confirmed=true;
 state.setCoverConfig(state.secondaryProfile.value, {...state.portraitCoverConfig.value,method:'template',title:'新竖版标题'});
 expect(state.form.value.content.cover_file_id).toBe('11');
 expect(state.form.value.content.portrait_cover_file_id).toBe('');
 expect(state.form.value.content.confirmed).toBe(false);
});
it('uses a matching Bilibili output thumbnail directly and clears a crop when its source output changes', async () => {
  await state.openCreate();
  state.form.value.platform = 'bilibili';
  const thumbnail = { file_id: '13', width: 1280, height: 720, resource_path: '/source' };
  state.setOutput({ id: '131', thumbnail });
  expect(state.form.value.content.space_cover_file_id).toBe('13');

  state.setOutput({ id: '132', thumbnail: { ...thumbnail, file_id: '14', width: 960 } });
  state.applyCoverSelection(state.secondaryProfile.value, { id: '15', origin: 'cropped_output', output_id: '132' });
  expect(state.form.value.content.space_cover_file_id).toBe('15');
  expect(state.draftPayload().space_cover_output_id).toBe('132');
  state.setOutput({ id: '133', thumbnail });
  expect(state.form.value.content.space_cover_file_id).toBe('13');
});

it.each([
  ['baidu', 'portrait_cover_file_id', 'portrait'],
  ['bilibili', 'space_cover_file_id', 'space'],
])('accepts the saved %s secondary crop without replacing the primary image', async (platform, field, prefix) => {
  await state.openCreate();
  state.form.value.platform = platform;
  state.form.value.content.cover_file_id = '11';
  state.form.value.content[field] = '12';
  state.form.value.content.confirmed = true;
  state.applyCoverSelection(state.secondaryProfile.value, { id: '14', resource_path: '/cropped', origin: 'publication_crop' });
  expect(state.form.value.content.cover_file_id).toBe('11');
  expect(state.form.value.content[field]).toBe('14');
  expect(state.form.value.content.confirmed).toBe(false);
  expect(state.draftPayload()[`${prefix}_image_asset_id`]).toBe('');
  expect(state.draftPayload()[`${prefix}_cover_origin`]).toBe('publication_crop');
});

it('rejects administrator creation and copy before accessing drafts or copied content', async () => {
  services.session.me.mockResolvedValue({ id: '1', role: 'admin' });
  await state.openCreate({ id: '10' });
  expect(state.view.value).toBe('list');
  expect(state.form.value).toBe(null);
  expect(services.draft.get).not.toHaveBeenCalled();
  expect(services.chooseDraft).not.toHaveBeenCalled();
  expect(state.error.value).toContain('管理员');
  await state.copyTask({ ...task('A'), status: 'published' });
  expect(services.publication.copy).not.toHaveBeenCalled();
  expect(services.draft.get).not.toHaveBeenCalled();
});

it('rejects administrator execution and original-scene continuation but keeps Cloud detail accessible', async () => {
  services.session.me.mockResolvedValue({ id: '1', role: 'admin' });
  await state.startExecution(task('A'));
  expect(feedback.confirmWarning).not.toHaveBeenCalled();
  await state.retryExecution({ ...task('A'), status: 'failed' });
  expect(feedback.confirmWarning).not.toHaveBeenCalled();
  await state.openHumanScene({ ...task('A'), status: 'awaiting_human', current_attempt_id: '7' });
  expect(services.human).not.toHaveBeenCalled();
  state.humanTask.value = { ...task('A'), status: 'awaiting_human', current_attempt_id: '7' };
  state.humanUserId.value = '1';
  await state.continueHumanScene();
  expect(services.human).not.toHaveBeenCalled();
  await state.openDetail(task('A'));
  expect(state.view.value).toBe('detail');
  expect(state.detail.value.id).toBe('A');
});


it('keeps member execution and original-scene actions out of the senior workflow', async () => {
 services.session.me.mockResolvedValue({id:'8',role:'senior_operator'});
 const member=task('7');services.publication.get.mockResolvedValue(member);
 await state.startExecution(member);
 await state.retryExecution({...member,status:'failed'});
 await state.copyTask({...member,status:'published'});
 await state.openHumanScene({...member,status:'awaiting_human',current_attempt_id:'21'});
 expect(services.publication.start).not.toHaveBeenCalled();
 expect(services.publication.retry).not.toHaveBeenCalled();
 expect(services.publication.copy).not.toHaveBeenCalled();
 expect(services.human).not.toHaveBeenCalled();
 expect(feedback.confirmWarning).not.toHaveBeenCalled();
 expect(services.draft.get).not.toHaveBeenCalled();
 await state.openDetail(member);expect(state.detail.value.id).toBe('7');
});
it('keeps member scene verification and running stop out of Cloud management',async()=>{
 services.session.me.mockResolvedValue({id:'8',role:'senior_operator'});
 const member={...task('7'),status:'uncertain',current_attempt_id:'21'};
 services.publication.get.mockResolvedValue(member);
 await state.openVerification(member);expect(state.recoveryVisible.value).toBe(false);
 services.publication.get.mockResolvedValue({...member,status:'running',can_cancel:true});
 await state.openTermination({...member,status:'running'},'cancel');
 expect(state.terminationVisible.value).toBe(false);
 services.publication.get.mockResolvedValue(task('7'));
 await state.openTermination(task('7'),'cancel');expect(state.terminationVisible.value).toBe(true);
});
it('preserves draft text but blocks a member account restored into the senior own preparation',async()=>{
 services.session.me.mockResolvedValue({id:'8',role:'senior_operator'});
 services.draft.get.mockResolvedValue({payload:{form:task('D')},revision:'2'});
 services.chooseDraft.mockResolvedValue('continue');
 services.accounts.get.mockResolvedValue({id:'9',user_id:'9',platform:'baidu'});
 await state.openCreate();
 expect(state.form.value.content.description).toBe('标题-D');
 expect(state.draftResourceIssue.value.account).toContain('本人');
 await state.submit();expect(services.publication.create).not.toHaveBeenCalled();
});

it('lets management supplement an eligible work while requiring saved attempt proof for abandonment',async()=>{
 services.session.me.mockResolvedValue({id:'8',role:'senior_operator'});
 const member={...task('7'),status:'reviewing',current_attempt_id:'21',platform_account_uid:'uid9'};
 services.publication.get.mockResolvedValue(member);
 await state.openVerification(member);
 expect(state.recoveryVisible.value).toBe(true);expect(state.recoveryManagement.value).toBe(true);
 expect(services.publication.attempt).not.toHaveBeenCalled();
 const recorded={id:'21',publication_id:'7',executor_user_id:'9',status:'completed',result_hash:'hash',input_snapshot:{platform_uid:'uid9'}};
 const failed={...member,status:'failed'};services.publication.get.mockResolvedValue(failed);
 await state.openTermination(failed,'abandon');expect(state.terminationVisible.value).toBe(false);
 services.publication.attempt.mockResolvedValue([{...recorded,submit_started_at:null,evidence:{status:'failed',evidence:{scene_closed:true,platform_uid:'uid9',not_submitted:true}}}]);
 await state.openTermination(failed,'abandon');expect(state.terminationVisible.value).toBe(true);expect(state.terminationEvidence.value.no_publishable_work).toBe(true);
});
it('senior own start and retry remain available with explicit confirmation',async()=>{
 services.session.me.mockResolvedValue({id:'9',role:'senior_operator'});
 await state.startExecution(task('7'));expect(services.publication.start).toHaveBeenCalledWith('7',{expected_revision:'1'});
 services.publication.get.mockResolvedValue({...task('7'),status:'failed'});
 await state.retryExecution({...task('7'),status:'failed'});expect(services.publication.retry).toHaveBeenCalledWith('7',{expected_revision:'1'});
});

it('reports blocked abandonment once as a toast without turning it into a page error',async()=>{
 services.session.me.mockResolvedValue({id:'1',role:'admin'});
 const member={...task('7'),status:'failed',current_attempt_id:'21',platform_account_uid:'uid9'};
 services.publication.get.mockResolvedValue(member);
 services.publication.attempt.mockResolvedValue([]);
 await state.openTermination(member,'abandon');
 expect(feedback.toast.error).toHaveBeenCalledWith('原尝试缺少安全结束且未投稿的记录，请由任务所属运营先核实');
 expect(feedback.toast.error).toHaveBeenCalledTimes(1);
 expect(state.error.value).toBe('');
 expect(state.terminationVisible.value).toBe(false);
 expect(services.publication.abandon).not.toHaveBeenCalled();
});


it('shows manual examination only after a recoverable check failure and renders execution without enabling publish actions', async () => {
  const reviewing = { ...task('31'), status: 'reviewing', can_cancel: false, current_attempt_id: '83' };
  state.currentUser.value = { id: '9', role: 'operator' };
  expect(state.taskActions(reviewing).map(item => item.label)).not.toContain('人工检验');
  const failed = { ...reviewing, check_retry_available: true };
  expect(state.taskActions(failed).map(item => item.label)).toContain('人工检验');
  expect(state.taskActions({ ...failed, operator_id: '8' }).map(item => item.label)).not.toContain('人工检验');
  const checking = { ...reviewing, manual_check_requested_at: '2026-11-28T01:00:00Z', revision: '2' };
  services.publication.recheck.mockResolvedValue(checking);
  services.publication.list.mockResolvedValue({ items: [checking], total: 1, summary: {} });
  await state.runTaskAction('recheck', failed);
  expect(services.publication.recheck).toHaveBeenCalledWith('31', { expected_revision: '1' });
  expect(state.displayStatus(checking)).toBe('running');
  expect(state.taskActions(checking)).toContainEqual(expect.objectContaining({ label: '检验中', disabled: true }));
  expect(state.taskActions(checking).map(item => item.key)).not.toContain('start');
  expect(services.publication.start).not.toHaveBeenCalled();
});


it('reports a rejected manual examination as a toast and keeps the task in review', async () => {
  const reviewing = { ...task('31'), status: 'reviewing', check_retry_available: true };
  state.currentUser.value = { id: '9', role: 'operator' };
  services.publication.recheck.mockRejectedValueOnce(new Error('任务状态已变化，请刷新后再试'));
  await state.runTaskAction('recheck', reviewing);
  expect(feedback.toast.error).toHaveBeenCalledExactlyOnceWith('任务状态已变化，请刷新后再试');
  expect(state.error.value).toBe('');
  expect(state.displayStatus(reviewing)).toBe('reviewing');
});

it('disables retry with a reason when the platform rules close publication', async () => {
  state.currentUser.value = { id: '9', role: 'operator' };
  const failed = { ...task('7'), platform: 'bilibili', status: 'failed' };
  await state.platforms.reload();
  expect(state.taskActions(failed).find(action => action.key === 'retry')).toMatchObject({
    disabled: true, reason: '当前平台尚未开放发布',
  });
  services.publication.platformRules.mockResolvedValue({ revision: '1', platforms: [{ platform: 'bilibili', enabled: true }] });
  await state.platforms.reload();
  expect(state.taskActions(failed).find(action => action.key === 'retry')).toMatchObject({ disabled: false });
});

it('shows a rejected retry in a toast and reloads without a persistent page error', async () => {
  const failed = { ...task('7'), status: 'failed' };
  services.publication.get.mockResolvedValue(failed);
  services.publication.retry.mockRejectedValueOnce(new Error('当前平台尚未开放该操作'));
  await state.retryExecution(failed);
  expect(services.publication.retry).toHaveBeenCalledOnce();
  expect(services.publication.list).toHaveBeenCalledOnce();
  expect(feedback.toast.error).toHaveBeenCalledExactlyOnceWith('当前平台尚未开放该操作');
  expect(state.error.value).toBe('');
});


it('shows the measured activity and its timestamp instead of the task update time', async () => {
  const row = { ...task('A'), status: 'running', current_attempt_id: 'attempt-A', execution_stage: 'preparing', updated_at: '2026-11-29T14:59:00+08:00' };
  services.publication.get.mockResolvedValue(row);
  services.publication.attempt.mockResolvedValue([{ ...history[0], stage: 'preparing', steps: [
    { at: '2026-11-29T14:20:00+08:00', report: { stage: 'preparing' } },
    { at: '2026-11-29T14:21:00+08:00', report: { activity: 'download_video' } },
  ] }]);
  await state.openDetail(row);
  expect(state.publicationProgress.value).toEqual({ label: '正在下载成片', timeLabel: '阶段开始', at: '2026-11-29T14:21:00+08:00' });
  services.publication.get.mockResolvedValue({ ...row, status: 'reviewing', accepted_at: '2026-11-29T14:30:00+08:00' });
  await state.refreshExecution();
  expect(state.publicationProgress.value).toEqual({ label: '已收到投稿回执，等待平台审核', timeLabel: '开始等待', at: '2026-11-29T14:30:00+08:00' });
});


it('stores the Beijing appointment separately from the legacy local start restriction', async () => {
  const existing = { ...task('12'), not_before: '2026-12-08T08:00:00Z' };
  services.publication.get.mockResolvedValue(existing);
  await state.edit(existing);
  expect(state.schedule.value).toBe('');
  state.schedule.value = '2026-12-10T12:00';
  await state.submit();
  const [, payload] = services.publication.edit.mock.calls[0];
  expect(payload.scheduled_publish_at).toBe('2026-12-10T04:00:00.000Z');
  expect(payload).not.toHaveProperty('not_before');
});

it('prepares an owned manual scene only after re-reading the exact eligible revision', async () => {
  const original = { ...task('12'), allowed_actions: ['manual_publish'] };
  services.publication.get.mockResolvedValue({ ...original, revision: '2' });
  await state.runTaskAction('manual_publish', original);
  expect(services.manual).not.toHaveBeenCalled();
  services.publication.get.mockResolvedValue(original);
  await state.runTaskAction('manual_publish', original);
  expect(services.manual).toHaveBeenCalledExactlyOnceWith({ task: original, userId: '9' });
  expect(services.publication.start).not.toHaveBeenCalled();
});

it('exposes manual result supplementation after the provider confirms closure', () => {
  state.currentUser.value = { id: '9', role: 'operator' };
  const parked = { ...task('12'), status: 'uncertain', failure_code: 'MANUAL_SUBMISSION_PENDING', allowed_actions: [] };
  expect(state.detailTaskActions(parked)).toEqual([]);
  const ready = state.detailTaskActions({ ...parked, allowed_actions: ['resolve'] });
  expect(ready).toEqual([expect.objectContaining({ key: 'resolve', label: '补录结果' })]);
});


it('lets the owner start an eligible Baidu appointment or use manual handoff', () => {
  state.currentUser.value = { id: '9', role: 'operator' };
  const appointed = { ...task('12'), scheduled_publish_at: '2026-12-10T04:00:00Z', allowed_actions: ['start', 'manual_publish'] };
  const actions = state.taskActions(appointed);
  expect(actions.find(action => action.key === 'start')).toEqual(expect.objectContaining({ disabled: false }));
  expect(actions.find(action => action.key === 'manual_publish')?.disabled).toBe(false);
  expect(state.taskActions({ ...appointed, allowed_actions: ['manual_publish'] }).some(action => action.key === 'start')).toBe(false);
});


it('uses the save confirmation and asks to publish only after creating the task', async () => {
  await state.openCreate();
  state.form.value = { ...state.form.value, ...task('C') };
  state.form.value.content.confirmed = false;
  services.publication.create.mockResolvedValueOnce(task('C'));
  await state.submit();
  expect(services.publication.create).toHaveBeenCalledWith(expect.objectContaining({
    content: expect.objectContaining({ confirmed: true }),
  }));
  expect(services.publication.start).not.toHaveBeenCalled();
  await state.publishReadyTask();
  expect(services.publication.start).toHaveBeenCalledWith('C', { expected_revision: '1' });
  expect(feedback.confirmWarning).not.toHaveBeenCalled();
  expect(state.readyTask.value).toBeNull();
  expect(state.view.value).toBe('list');
});

it('rechecks the saved revision before authorizing execution', async () => {
  await state.openCreate();
  state.form.value = { ...state.form.value, ...task('C') };
  services.publication.create.mockResolvedValueOnce(task('C'));
  await state.submit();
  services.publication.get.mockResolvedValueOnce({ ...task('C'), revision: '2' });
  await state.publishReadyTask();
  expect(services.publication.start).not.toHaveBeenCalled();
  expect(state.error.value).toContain('状态已变化');
});


it('restores a cropped primary cover from the same saved output', async () => {
  const input = task('D');
  services.chooseDraft.mockResolvedValue('continue');
  services.draft.get.mockResolvedValue({ payload: { form: input, cover_origin: 'cropped_output', cover_output_id: input.composite_output_id } });
  services.files.get.mockResolvedValue({ id: '11', metadata: { origin_type: 'publication_crop', width: 1280, height: 720 } });
  await state.openCreate();
  expect(state.cover.value).toMatchObject({ id: '11', origin: 'cropped_output', output_id: '10' });
  expect(state.draftResourceIssue.value.cover).toBeUndefined();
});


it('preserves both template crop positions in the same publication draft', async () => {
  await state.openCreate();
  state.setCoverConfig(state.primaryProfile.value, { ...state.coverConfig.value, method: 'template', background_crop: { x: 0.1, y: 1 } });
  state.setCoverConfig(state.secondaryProfile.value, { ...state.portraitCoverConfig.value, method: 'template', background_crop: { x: 0.8, y: 0 } });
  expect(state.draftPayload()).toMatchObject({
    cover_config: { background_crop: { x: 0.1, y: 1 } },
    portrait_cover_config: { background_crop: { x: 0.8, y: 0 } },
  });
});
