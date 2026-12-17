import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { expect, it, vi } from 'vitest';
import Dialog from './PublishingTerminationDialog.vue';

async function setup(extra = {}) {
  const emit = vi.fn();
  const props = {
    visible: true,
    task: { id: '7', revision: '9', status: 'failed', current_attempt_id: '21', platform_account_uid: 'original-owner' },
    busy: false,
    ...extra,
  };
  let state;
  await renderToString(createSSRApp({ setup() { state = Dialog.setup(props, { emit, expose: () => {} }); return () => null; } }));
  return { state, emit, props };
}

it('allows optional reason and ignores submit while busy', async () => {
  const { state, emit, props } = await setup();
  state.submit();
  expect(emit).toHaveBeenCalledWith('submit', { expected_revision: '9' });
  props.busy = true;
  state.submit();
  expect(emit).toHaveBeenCalledTimes(1);
});

it('includes trimmed reason when provided', async () => {
  const { state, emit } = await setup();
  state.reason.value = '  停止当前安排  ';
  state.submit();
  expect(emit).toHaveBeenCalledWith('submit', { expected_revision: '9', reason: '停止当前安排' });
});

it('exposes task title, platform label, and account name without internal ID', async () => {
  const { state } = await setup({
    task: {
      id: '66',
      revision: '3',
      platform: 'baidu',
      status: 'failed',
      content: { description: '三角洲行动教学视频' },
      resources: { account_name: '手游资讯分享' },
    },
  });
  expect(state.taskTitle.value).toBe('三角洲行动教学视频');
  expect(state.taskPlatform.value).toBe('百度');
  expect(state.taskAccount.value).toBe('手游资讯分享');
});
