import { describe, expect, it, vi } from 'vitest';
import {
  createReplicationClient, replicationActions, replicationRequest, isReplicationID,
  replicationInput, replicationFormErrors, eligibleReplicationAccounts, eligibleReplicationCover, replicationLinks,
  replicationPublicationLocation, replicationReturn, replicationStage, replicationDegradeCount, replicationListPrimary,
  replicationCounts, replicationCompositionFailures,
} from './replication.js';

const actor = { id: '9', role: 'operator', team_id: 5 };
const task = { id: '9007199254740993', operator_id: '9', revision: '9007199254740995' };
const form = {
  name: '  攻略复刻  ', mode: 'external', source_url: 'https://www.douyin.com/video/123',
  reference_title: '  攻略  ', category_id: '2', platform: 'bilibili', compose_strategy_id: '8',
  target_count: 2, account_ids: ['3', '4'], content_preset: { copywriting_style_id: 'guide', cover_template_id: '6' },
};
const account = (id, overrides = {}) => ({
  id, user_id: 9, team_id: 5, identification_status: 'identified', enabled: true, platform: 'bilibili', category_ids: [2],
  platform_account_id: `uid-${id}`, ...overrides,
});

describe('replication API and actions', () => {
  it('preserves decimal strings and exact request bodies for list, detail, create, edit and all controls', async () => {
    const fetch = vi.fn(async () => new Response(JSON.stringify({ errcode: 0, data: task })));
    const api = createReplicationClient({ fetch });
    await api.list({ keyword: '攻略', platform: 'bilibili', mode: 'internal', status: 'pending', page: 2, page_size: 10 });
    await api.get(task.id);
    const input = replicationInput(form);
    await api.create(replicationRequest(input, undefined, () => 'create-key'));
    await api.update(task.id, replicationRequest(input, task.revision, () => 'update-key'));
    for (const action of ['start', 'retry-material', 'upload-material', 'retry-compose', 'degrade-to-publish', 'publish', 'cancel']) {
      const extras = action === 'retry-compose' ? { item_id: '11' } : action === 'upload-material' ? { file_id: '12' } : {};
      const body = replicationRequest(extras, task.revision, () => 'control-key');
      expect(await api.control(task.id, action, body)).toEqual(task);
      expect(fetch.mock.lastCall[0]).toBe(`/api/v1/work-replication/${task.id}/${action}`);
      expect(JSON.parse(fetch.mock.lastCall[1].body)).toEqual({ ...extras, expected_revision: task.revision, request_key: 'control-key' });
      expect(fetch.mock.lastCall[1].method).toBe('POST');
    }
    const [[list], [detail], [create, createInit], [edit, editInit]] = fetch.mock.calls;
    expect(Object.fromEntries(new URL(list, 'https://example.test').searchParams)).toEqual({
      keyword: '攻略', platform: 'bilibili', mode: 'internal', status: 'pending', page: '2', page_size: '10',
    });
    expect(detail).toBe(`/api/v1/work-replication/${task.id}`);
    expect(create).toBe('/api/v1/work-replication');
    expect(createInit.method).toBe('POST');
    expect(JSON.parse(createInit.body)).toEqual({ ...input, request_key: 'create-key' });
    expect(edit).toBe(detail);
    expect(editInit.method).toBe('PUT');
    expect(JSON.parse(editInit.body)).toEqual({ ...input, expected_revision: task.revision, request_key: 'update-key' });
    expect(['0', 12, '-2', '01', '1e3', ['2'], ' /2'].some(isReplicationID)).toBe(false);
    expect(isReplicationID(task.id)).toBe(true);
  });

  it('freezes the original key, revision and payload for uncertain replay after refetch', () => {
    const input = replicationInput(form);
    const write = replicationRequest(input, task.revision, () => 'original-key');
    input.account_ids.reverse();
    input.content_preset.cover_template_id = '90';
    expect(write.account_ids).toEqual(['3', '4']);
    expect(write.content_preset.cover_template_id).toBe('6');
    expect(write).toMatchObject({ request_key: 'original-key', expected_revision: '9007199254740995' });
  });

  it('offers only phase-appropriate, owner-authorized actions and per-item retry', () => {
    const actions = (status, patch = {}, currentActor = actor, item) =>
      replicationActions({ ...task, status, ...patch }, currentActor, item);
    const keys = (...args) => actions(...args).map(action => action.key);
    expect(keys('pending')).toEqual(['edit', 'start', 'cancel']);
    expect(keys('material_preparing')).toEqual(['cancel']);
    expect(keys('material_failed')).toEqual(['retry-material', 'upload-material', 'cancel']);
    expect(keys('composing')).toEqual([]);
    expect(keys('compose_partial', { composed_count: 1 })).toEqual(['degrade-to-publish', 'cancel']);
    expect(actions('compose_partial', { composed_count: 1 })[0].disabled).toBe(false);
    expect(actions('compose_partial', { items: [] })[0].disabled).toBe(true);
    const items = [{ status: 'prepare_failed', composite_output_id: '8' }, { status: 'composed', composite_output_id: '9' }];
    expect(actions('compose_partial', { items })[0].disabled).toBe(false);
    expect(actions('compose_partial', { items: items.slice(0, 1) })[0].disabled).toBe(true);
    expect(actions('compose_partial', { items, publication_batch_id: '4' })[0].disabled).toBe(true);
    expect(keys('compose_partial', {}, actor, { id: '5', status: 'compose_failed' })).toEqual(['retry-compose']);
    expect(keys('compose_partial', {}, actor, { id: '5', status: 'dropped' })).toEqual([]);
    expect(keys('publish_ready', { publication_batch_id: '4' })).toEqual(['publish', 'edit-batch']);
    expect(keys('publishing', { publication_batch_id: '4' })).toEqual(['process-batch']);
    expect(keys('completed')).toEqual([]);
    expect(actions('pending', { operator_id: '12' }).every(action => action.disabled)).toBe(true);
    expect(keys('pending', {}, { id: '9', role: 'admin' })).toEqual([]);
  });

  it('keeps publication return context on the replication route with independent detail and list offsets', () => {
    const origin = { replication_id: task.id, keyword: '攻略', page: '2', page_size: '20', status: 'publishing' };
    const { editBatch } = replicationLinks({ publication_batch_id: '4' });
    const location = replicationPublicationLocation(editBatch, { ...origin, source_work_id: '5', id: '8' }, 170, 280);
    expect(location.query).toMatchObject({ view: 'edit', id: '4' });
    expect(replicationReturn(location.query.replication_return)).toEqual({
      path: '/work-replication', query: origin, state: { replicationScroll: 170, replicationListScroll: 280 },
    });
    expect(replicationReturn('https://outside.test')).toBeNull();
  });

  it('shows the current lifecycle stage, including the furthest recorded stage after cancellation', () => {
    const stage = (status, patch) => replicationStage({ status, ...patch });
    expect(['pending', 'material_preparing', 'material_failed'].map(status => stage(status))).toEqual([0, 0, 0]);
    expect(['composing', 'compose_partial'].map(status => stage(status))).toEqual([1, 1]);
    expect(['publish_ready', 'publishing', 'completed', 'partial_completed', 'failed'].map(status => stage(status))).toEqual([2, 2, 2, 2, 2]);
    expect(stage('cancelled', { material_id: '2' })).toBe(0);
    expect(stage('cancelled', { compose_batch_id: '3' })).toBe(1);
    expect(stage('cancelled', { compose_batch_id: '3', publication_batch_id: '4' })).toBe(2);
  });

  it('keeps list routing separate from writes and only offers the existing authorized publication actions', () => {
    const action = (status, patch, currentActor = actor) => replicationListPrimary({ ...task, status, ...patch }, currentActor);
    expect(action('pending')).toBeUndefined();
    expect(action('material_failed')).toMatchObject({ key: 'detail', label: '去处理' });
    expect(action('compose_partial')).toMatchObject({ key: 'detail', label: '去处理' });
    expect(action('publish_ready', { publication_batch_id: '4' })).toMatchObject({ key: 'publish', label: '发布', disabled: false });
    expect(action('publish_ready')).toMatchObject({ key: 'publish', disabled: true });
    expect(action('publishing', { publication_batch_id: '4' })).toMatchObject({ key: 'process-batch', label: '查看批次' });
    expect(action('publishing', { publication_batch_id: '4', has_exception: true })).toMatchObject({ key: 'process-batch', label: '去处理' });
    expect(action('compose_partial', {}, { ...actor, id: '12' })).toBeUndefined();
    expect(action('publish_ready', { publication_batch_id: '4' }, { ...actor, id: '12' })).toMatchObject({ disabled: true });
    expect(action('publish_ready', { publication_batch_id: '4' }, { ...actor, role: 'admin' })).toBeUndefined();
  });

  it('distinguishes confirmed composition, eligible reduced quantity and verified publication', () => {
    const items = [
      { status: 'composed', composite_output_id: '8' },
      { status: 'prepare_failed', composite_output_id: '9' },
      { status: 'compose_failed' },
      { status: 'dropped', compose_task_id: '16' },
      { status: 'dropped', compose_task_id: '17', composite_output_id: '10' },
      { status: 'composing' },
    ];
    const result = { ...task, status: 'compose_partial', target_count: 6, composed_count: 3, published_count: 1, items };
    expect(replicationDegradeCount(result)).toBe(1);
    expect(replicationCompositionFailures(result)).toBe(2);
    expect(replicationCounts(result)).toBe('已合成 3/6');
    expect(replicationCounts({ ...result, status: 'publish_ready' })).toBe('已合成 3/6');
    expect(replicationCounts({ ...result, status: 'publishing' })).toBe('已公开 1/6');
  });

  it('links to existing batch, task, material and Work destinations', () => {
    const links = replicationLinks({ material_id: '2', compose_batch_id: '3', publication_batch_id: '4', source_work_id: '5' });
    expect(links.material).toEqual({ path: '/my-material', query: { material_id: '2' } });
    expect(links.composeBatch).toEqual({ path: '/compose', query: { batch_id: '3' } });
    expect(links.editBatch).toEqual({ path: '/publish-batches', query: { view: 'edit', id: '4' } });
    expect(links.source).toEqual({ path: '/work', query: { work_id: '5' } });
    expect(replicationLinks({}, { publication_task_id: '7', work_id: '8' }).publication).toEqual({ path: '/publish', query: { publication_id: '7' } });
  });
});

describe('replication editor', () => {
  const ids = ['3', '4'];
  it('requires exactly one eligible distinct account per output and both content presets', () => {
    expect(replicationFormErrors(form, ids)).toEqual({});
    expect(replicationFormErrors({ ...form, account_ids: ['3', '3'] }, ids).account_ids).toBeTruthy();
    expect(replicationFormErrors(form, ['3']).account_ids).toBeTruthy();
    expect(replicationFormErrors({ ...form, target_count: 51 }, ids).target_count).toBeTruthy();
    expect(replicationFormErrors({ ...form, source_url: 'javascript:alert(1)' }, ids).source_url).toBeTruthy();
    expect(replicationFormErrors({ ...form, content_preset: { copywriting_style_id: 'guide', cover_mode: 'direct' } }, ids)).toEqual({});
    expect(replicationFormErrors({ ...form, content_preset: { cover_mode: 'template' } }, ids)).toMatchObject({
      copywriting_style_id: expect.any(String), cover_template_id: expect.any(String),
    });
    expect(replicationInput(form)).toMatchObject({ name: '攻略复刻', reference_title: '攻略', content_preset: { cover_mode: 'template', cover_template_id: '6' } });
    expect(replicationInput({ ...form, content_preset: { copywriting_style_id: 'guide', cover_mode: 'direct' } }, { startImmediately: true })).toMatchObject({
      start_immediately: true,
      content_preset: { copywriting_style_id: 'guide', cover_mode: 'direct' },
    });
    const internal = { ...form, mode: 'internal', source_work_id: task.id };
    expect(replicationFormErrors(internal, ids)).toEqual({});
    expect(replicationInput(internal)).not.toHaveProperty('source_url');
    expect(replicationInput(internal).source_work_id).toBe(task.id);
  });

  it('matches the published canvas against each platform’s existing cover slots', () => {
    const template = (width, height, patch = {}) => ({ enabled: true, published_revision: 1,
      canvas_width: width, canvas_height: height, published_config: { width, height }, ...patch });
    const eligible = (width, height, platform, patch) => eligibleReplicationCover(template(width, height, patch), '2', platform);
    expect(eligible(1080, 1080, 'baidu', { platform_codes: ['baidu'] })).toBe(false);
    expect(eligible(1920, 1080, 'baidu')).toBe(true);
    expect(eligible(1080, 1440, 'baidu')).toBe(true);
    expect(eligible(1200, 900, 'bilibili')).toBe(true);
    expect(eligible(1920, 1080, 'bilibili')).toBe(true);
    expect(eligible(1200, 900, 'baidu')).toBe(false);
    expect(eligible(1920, 1080, 'baidu', { published_config: { width: 1080, height: 1080 } })).toBe(false);
    expect(eligible(1920, 1080, 'baidu', { platform_codes: ['bilibili'] })).toBe(false);
    expect(eligible(1920, 1080, 'baidu', { category_ids: ['3'] })).toBe(false);
  });

  it('excludes other operators, mismatched platforms/categories and the original same-platform account', () => {
    const accounts = [account('1'), account('3'), account('4'), account('5', { user_id: '8' }),
      account('6', { category_ids: [20] }), account('7', { platform: 'baidu' }), account('8', { enabled: false }),
      account('10', { platform_account_id: 'uid-1' }), account('11', { platform_account_id: 'uid-3' })];
    const source = { platform: 'bilibili', media_account_id: '1', platform_account_uid: 'uid-1' };
    expect(eligibleReplicationAccounts(accounts, form, actor, source).map(row => row.id)).toEqual(ids);
    expect(eligibleReplicationAccounts(accounts, { ...form, platform: 'baidu' }, actor, source).map(row => row.id)).toEqual(['7']);
  });
});
