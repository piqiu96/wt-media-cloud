import { createSSRApp, reactive } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({ get: vi.fn(), listProfiles: vi.fn(), me: vi.fn(), invoke: vi.fn(), success: vi.fn() }));
vi.mock('../../../shared/api/mediaAccounts.js', () => ({ createMediaAccountClient: () => ({ get: api.get }) }));
vi.mock('../../../shared/api/profileBindings.js', () => ({ createProfileBindingClient: () => ({ listProfiles: api.listProfiles }) }));
vi.mock('../../../shared/api/session.js', () => ({ createSessionClient: () => ({ me: api.me }) }));
vi.mock('@tauri-apps/api/core', () => ({ invoke: api.invoke }));
vi.mock('../../../shared/ui/feedback/index.js', () => ({ feedback: { toast: { success: api.success } } }));
import AccountSummaryDialog from './AccountSummaryDialog.vue';

const account = { id: '9', user_id: '1', platform_name: '运营账号', browser_profile_id: '8' };
const profile = { id: '8', user_id: '1', bit_profile_id: 'bit-8', bit_name: '运营窗口', enabled: true, local_state: 'active' };
const scanCommand = 'local_agent_profile_scan';
const openCommand = 'local_agent_profile_open';
const closeCommand = 'local_agent_profile_close';
const snapshot = (status, id = 'bit-8') => ({ profiles: [{ bit_profile_id: id, status }] });
const actions = () => api.invoke.mock.calls.filter(([command]) => command !== scanCommand);
let state, props;
beforeEach(async () => {
  vi.resetAllMocks();
  vi.stubGlobal('window', { __WT_MEDIA_APP__: 'desktop', __TAURI_INTERNALS__: {} });
  api.get.mockResolvedValue({ ...account });
  api.me.mockResolvedValue({ id: '1', role: 'operator' });
  api.listProfiles.mockResolvedValue([{ ...profile }]);
  api.invoke.mockImplementation(async command => command === scanCommand ? snapshot('0') : {});
  props = reactive({ visible: false, accountId: '9' });
  await renderToString(createSSRApp({ setup(_, context) {
    state = AccountSummaryDialog.setup(props, context);
    return () => null;
  } }));
  props.visible = true;
  await state.load();
});
afterEach(() => vi.unstubAllGlobals());

it('reads the bound window state and opens it only after an explicit action', async () => {
  expect(api.listProfiles).toHaveBeenCalledWith({ id: '8' });
  expect(api.invoke).toHaveBeenCalledWith(scanCommand);
  expect(actions()).toEqual([]);
  expect(state.windowOpen.value).toBe(false);
  await state.toggleWindow();
  expect(actions()).toEqual([[openCommand, { args: { bit_profile_id: 'bit-8' } }]]);
  expect(state.windowOpen.value).toBe(true);
  expect(api.success).toHaveBeenCalledWith('窗口已打开');
});

it('closes a window that was already open when the dialog was loaded', async () => {
  api.invoke.mockImplementation(async command => command === scanCommand ? snapshot(1) : {});
  await state.load();
  expect(state.windowOpen.value).toBe(true);
  await state.toggleWindow();
  expect(actions()).toEqual([[closeCommand, { args: { bit_profile_id: 'bit-8' } }]]);
  expect(state.windowOpen.value).toBe(false);
  expect(api.success).toHaveBeenCalledWith('窗口已关闭');
});

it('shows a changed binding without applying the action to either window', async () => {
  api.get.mockResolvedValue({ ...account, browser_profile_id: '10' });
  api.listProfiles.mockResolvedValue([{ ...profile, id: '10', bit_profile_id: 'bit-10' }]);
  api.invoke.mockResolvedValue(snapshot('0', 'bit-10'));
  await state.toggleWindow();
  expect(actions()).toEqual([]);
  expect(state.profile.value.id).toBe('10');
  expect(state.error.value).toContain('已变化');
});

it('does not reverse the requested action when the window changes state externally', async () => {
  api.invoke.mockResolvedValue(snapshot('1'));
  await state.toggleWindow();
  expect(actions()).toEqual([]);
  expect(state.windowOpen.value).toBe(true);
});

it('does not operate on an unknown window state', async () => {
  api.invoke.mockResolvedValue(snapshot('', 'different-window'));
  await state.load();
  await state.toggleWindow();
  expect(actions()).toEqual([]);
  expect(state.windowOpen.value).toBeNull();
  expect(state.error.value).toContain('运行状态');
});

it.each([
  ['web', () => { window.__WT_MEDIA_APP__ = 'cloud'; }, '桌面端'],
  ['other owner', () => { state.account.value.user_id = '2'; }, '账号本人'],
  ['admin', () => { state.user.value.role = 'admin'; }, '当前角色'],
  ['unbound', () => { state.account.value.browser_profile_id = null; }, '尚未绑定'],
  ['missing profile', () => { state.profile.value = null; }, '未找到'],
  ['other profile owner', () => { state.profile.value.user_id = '2'; }, '窗口本人'],
  ['disabled profile', () => { state.profile.value.enabled = false; }, '不可用'],
  ['inactive profile', () => { state.profile.value.local_state = 'released'; }, '不可用'],
])('explains %s without invoking a local window action', async (_, change, hint) => {
  change();
  expect(state.windowHint.value).toContain(hint);
  api.invoke.mockClear();
  await state.toggleWindow();
  expect(api.invoke).not.toHaveBeenCalled();
});

it('stops opening if ownership changes during revalidation', async () => {
  api.get.mockResolvedValue({ ...account, user_id: '2' });
  api.invoke.mockClear();
  await state.toggleWindow();
  expect(api.invoke).not.toHaveBeenCalled();
  expect(state.error.value).toContain('账号本人');
});

it('recovers from a read failure and does not retain stale account information', async () => {
  api.get.mockRejectedValueOnce(new Error('账号已删除或无权查看'));
  await state.load();
  expect(state.error.value).toBe('账号已删除或无权查看');
  expect(state.account.value).toBeNull();
  await state.load();
  expect(state.error.value).toBe('');
  expect(state.account.value.id).toBe('9');
});

it('ignores an earlier response after switching accounts', async () => {
  let finish;
  api.get.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
  const earlier = state.load();
  props.accountId = '11';
  api.get.mockResolvedValue({ ...account, id: '11' });
  await state.load();
  finish(account);
  await earlier;
  expect(state.account.value.id).toBe('11');
});

it('prevents overlapping opens and reports a native failure without claiming success', async () => {
  let fail;
  api.invoke.mockImplementation(command => command === scanCommand
    ? Promise.resolve(snapshot('0'))
    : new Promise((_, reject) => { fail = reject; }));
  const opening = state.toggleWindow();
  await vi.waitFor(() => expect(actions()).toHaveLength(1));
  await state.toggleWindow();
  expect(actions()).toHaveLength(1);
  fail(new Error('浏览器连接失败'));
  await opening;
  expect(state.operating.value).toBe(false);
  expect(state.windowOpen.value).toBeNull();
  expect(state.error.value).toContain('浏览器连接失败');
  expect(api.success).not.toHaveBeenCalled();
});
