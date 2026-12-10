import { describe, expect, it, vi } from 'vitest';
import { buildInteractionInput, createInteractionTaskClient, interactionTaskActions } from './InteractionTask.js';

const workID = '9007199254740993';
const firstComment = { step: 1, action: 'first_comment', params: { content: ' 游戏攻略见简介。 ' } };
function draft(actions) {
  return { name: ' 首评 ', interval_seconds: 10, items: [{ work_id: workID, actions }] };
}

it('preserves decimal IDs and sends a pin referencing the comment-producing step', () => {
  expect(buildInteractionInput(draft([firstComment, { step: 2, action: 'pin', params: { target_from_step: 1 } }]), 'request-key', 17)).toEqual({
    name: '首评', interval_seconds: 10, request_key: 'request-key', revision: 17,
    items: [{ work_id: workID, actions: [
      { step: 1, action: 'first_comment', params: { content: '游戏攻略见简介。' } },
      { step: 2, action: 'pin', params: { target_from_step: 1 } },
    ] }],
  });
});

it.each([0, 2, 3])('rejects pinning a non-producing, current or future step (%s)', target => {
  const actions = [{ step: 1, action: 'like' }, { step: 2, action: 'pin', params: { target_from_step: target } }];
  expect(() => buildInteractionInput(draft(actions), 'request-key')).toThrow('目标评论');
});

it('keeps target comment IDs as strings and omits empty params for parameterless actions', () => {
  const actions = [
    { step: 1, action: 'reply', params: { content: '收到', target_comment_id: workID } },
    { step: 2, action: 'like', params: {} },
  ];
  expect(buildInteractionInput(draft(actions), 'key').items[0].actions).toEqual([actions[0], { step: 2, action: 'like' }]);
});

it('prevents author engagement twice for the same work across items', () => {
  const input = draft([{ step: 1, action: 'like' }]);
  input.items.push(input.items[0]);
  expect(() => buildInteractionInput(input, 'key')).toThrow('单次');
});

it('encodes every mutation endpoint with the current revision or draft payload', async () => {
  const detail = { id: workID, revision: 18, items: [] };
  const fetch = vi.fn(async () => new Response(JSON.stringify({ errcode: 0, data: detail })));
  const api = createInteractionTaskClient({ fetch });
  const payload = buildInteractionInput(draft([firstComment]), 'key');
  expect(await api.create(payload)).toEqual(detail);
  await api.update(workID, { ...payload, revision: 17 });
  await api.control(workID, 'start', 18);
  await api.control(workID, 'cancel', 19);
  await api.control(workID, 'retry', 20, '9007199254740995');
  await api.control(workID, 'abandon', 21, '9007199254740995');
  expect(fetch.mock.calls.map(([url, options]) => [url, options.method, JSON.parse(options.body)])).toEqual([
    ['/api/v1/interaction-task', 'POST', payload],
    [`/api/v1/interaction-task/${workID}`, 'PUT', { ...payload, revision: 17 }],
    [`/api/v1/interaction-task/${workID}/start`, 'POST', { revision: 18 }],
    [`/api/v1/interaction-task/${workID}/cancel`, 'POST', { revision: 19 }],
    [`/api/v1/interaction-task/${workID}/items/9007199254740995/retry`, 'POST', { revision: 20 }],
    [`/api/v1/interaction-task/${workID}/items/9007199254740995/abandon`, 'POST', { revision: 21 }],
  ]);
});

describe('interaction task controls', () => {
  const task = { status: 'pending', operator_id: '7', revision: 1 };
  it('offers a live original scene exclusively to its owner in native Desktop', () => {
    const waiting = { ...task, status: 'awaiting_human' };
    const live = { status: 'awaiting_human', human_scene_open: true };
    const actor = { id: 7, role: 'operator' };
    const keys = (user, item, native = true, current = waiting) =>
      interactionTaskActions(current, user, item, native).map(action => action.key);
    expect(keys(actor, live)).toEqual(['scene']);
    expect(keys(actor, live, true, { ...waiting, status: 'running' })).toEqual(['scene']);
    expect(keys(actor, live, false)).toEqual([]);
    expect(keys({ id: 8, role: 'senior_operator' }, live)).toEqual([]);
    expect(keys({ ...actor, role: 'admin' }, live)).toEqual([]);
    expect(keys(actor, { status: 'awaiting_human' })).toEqual(['retry', 'abandon']);
    expect(keys(actor, { ...live, human_scene_open: false })).toEqual(['retry', 'abandon']);
  });
  it('restricts execution to the owner and keeps administrators read-only', () => {
    expect(interactionTaskActions(task, { id: 7, role: 'operator' }).map(action => action.key)).toEqual(['edit', 'start', 'cancel']);
    expect(interactionTaskActions(task, { id: 8, role: 'senior_operator' }).every(action => action.disabled)).toBe(true);
    expect(interactionTaskActions(task, { id: 7, role: 'admin' })).toEqual([]);
  });
  it('offers recovery only for failed items in a terminal failure state', () => {
    const actor = { id: 7, role: 'operator' };
    const item = { status: 'failed', step_results: [{ step: 1, status: 'completed' }, { step: 2, status: 'failed' }] };
    expect(interactionTaskActions({ ...task, status: 'partial_completed' }, actor, item).map(action => action.key)).toEqual(['retry', 'abandon']);
    expect(interactionTaskActions({ ...task, status: 'running' }, actor, item)).toEqual([]);
    expect(interactionTaskActions({ ...task, status: 'failed' }, actor, { status: 'uncertain' })).toEqual([]);
  });
  it('disables cancellation once a queued task has a previous execution attempt', () => {
    const actor = { id: 7, role: 'operator' };
    const queued = { ...task, status: 'queued', items: [{ attempt_count: 0 }] };
    expect(interactionTaskActions(queued, actor)[0]).toMatchObject({ key: 'cancel', disabled: false });
    queued.items[0].attempt_count = 1;
    expect(interactionTaskActions(queued, actor)[0]).toMatchObject({ key: 'cancel', disabled: true });
  });
});
