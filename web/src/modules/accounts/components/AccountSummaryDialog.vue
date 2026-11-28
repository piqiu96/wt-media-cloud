<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { createMediaAccountClient } from '../../../shared/api/mediaAccounts.js';
import { createProfileBindingClient } from '../../../shared/api/profileBindings.js';
import { createSessionClient } from '../../../shared/api/session.js';
import { createLocalAgentService } from '../../../apps/desktop/features/local-agent/service.js';
import { executionErrorMessage } from '../../../shared/utils/executionErrors.js';
import { platformLabel } from '../../../shared/utils/platforms.js';
import { loginStatusText } from '../../../shared/utils/mediaAccountLabels.js';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue';
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue';
import { feedback } from '../../../shared/ui/feedback/index.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';

const props = defineProps({ visible: Boolean, accountId: String });
const emit = defineEmits(['update:visible']);
const accounts = createMediaAccountClient(), profiles = createProfileBindingClient(), session = createSessionClient();
const localAgent = createLocalAgentService({ invoke });
const account = ref(null), profile = ref(null), user = ref(null);
const loading = ref(false), operating = ref(false), error = ref('');
const windowOpen = ref(null);
let sequence = 0;
const windowHint = computed(() => {
  if (!account.value) return '请先读取账号信息';
  if (globalThis.window?.__WT_MEDIA_APP__ !== 'desktop' || !globalThis.window?.__TAURI_INTERNALS__) return '请在起飞桌面端操作浏览器窗口';
  if (!['operator', 'senior_operator'].includes(user.value?.role)) return '当前角色不能执行本地窗口操作';
  if (String(account.value.user_id) !== String(user.value?.id)) return '仅账号本人可操作浏览器窗口';
  if (!account.value.browser_profile_id) return '账号尚未绑定浏览器窗口';
  if (!profile.value) return '未找到可用的绑定窗口，请到社媒账号页检查';
  if (String(profile.value.user_id) !== String(user.value?.id)) return '仅窗口本人可操作浏览器窗口';
  if (profile.value.enabled === false || profile.value.local_state !== 'active' || !profile.value.bit_profile_id) return '绑定窗口不可用，请到浏览器窗口页检查';
  return '';
});
async function load() {
  const n = ++sequence;
  account.value = null; profile.value = null; user.value = null;
  windowOpen.value = null;
  loading.value = true; error.value = '';
  try {
    const [current, me] = await Promise.all([accounts.get(props.accountId), session.me()]);
    if (n !== sequence || !props.visible) return false;
    account.value = current; user.value = me;
    if (current.browser_profile_id) {
      const items = await profiles.listProfiles({ id: String(current.browser_profile_id) });
      if (n !== sequence || !props.visible) return false;
      profile.value = items.find(item => String(item.id) === String(current.browser_profile_id)) || null;
    }
    if (!windowHint.value) {
      const snapshot = await localAgent.profileScan();
      if (n !== sequence || !props.visible) return false;
      const bitProfileId = String(profile.value.bit_profile_id);
      const state = String(snapshot?.profiles?.find(item => String(item.bit_profile_id) === bitProfileId)?.status ?? '').trim();
      if (state !== '0' && state !== '1') throw new Error('未读取到绑定窗口的运行状态，请重新读取');
      windowOpen.value = state === '1';
    }
    return true;
  } catch (e) {
    if (n === sequence && props.visible) error.value = e.message || '账号信息暂时无法读取，请重试';
    return false;
  } finally { if (n === sequence) loading.value = false; }
}
async function toggleWindow() {
  if (operating.value || loading.value || windowHint.value || windowOpen.value === null) return;
  const bitProfileId = String(profile.value.bit_profile_id);
  const wasOpen = windowOpen.value;
  const accountId = props.accountId;
  operating.value = true;
  const operationSequence = sequence + 1;
  try {
    // Read the current binding again: a task snapshot is not a window target.
    if (!(await load()) || operationSequence !== sequence || props.accountId !== accountId) return;
    if (windowHint.value) { error.value = windowHint.value; return; }
    if (String(profile.value.bit_profile_id) !== bitProfileId || windowOpen.value !== wasOpen) {
      error.value = '绑定窗口或运行状态已变化，请核对后再操作';
      return;
    }
    if (wasOpen) await localAgent.profileClose(bitProfileId);
    else await localAgent.profileOpen(bitProfileId);
    if (operationSequence === sequence && props.visible && props.accountId === accountId) {
      windowOpen.value = !wasOpen;
      feedback.toast.success(wasOpen ? '窗口已关闭' : '窗口已打开');
    }
  } catch (e) {
    if (operationSequence === sequence && props.visible && props.accountId === accountId) {
      windowOpen.value = null;
      error.value = executionErrorMessage(e);
    }
  } finally { operating.value = false; }
}
function close() { if (!operating.value) emit('update:visible', false); }
watch(() => [props.visible, props.accountId], ([visible]) => {
  if (visible) load();
  else { sequence++; loading.value = false; account.value = null; profile.value = null; windowOpen.value = null; error.value = ''; }
}, { immediate: true });
onBeforeUnmount(() => { sequence++; });
</script>

<template>
  <ResourceOverlay :visible="visible" title="账号信息" :width="640" :busy="operating" form-actions @update:visible="value => { if (!value) close(); }">
    <p v-if="loading" role="status">正在读取账号信息…</p>
    <FeedbackAlert v-if="error" theme="error" :message="error"><template #operation><t-button variant="text" :disabled="operating || loading" @click="load">重新读取</t-button></template></FeedbackAlert>
    <template v-if="account">
      <ResourceSection title="账号概况">
        <ResourceDescriptions>
          <t-descriptions-item label="账号名称">{{ account.platform_name || '未识别账号' }}</t-descriptions-item>
          <t-descriptions-item label="平台">{{ platformLabel(account.platform) }}</t-descriptions-item>
          <t-descriptions-item label="真实 UID">{{ account.platform_account_id || '尚未识别' }}</t-descriptions-item>
          <t-descriptions-item label="所属用户">{{ account.user_name || '—' }}</t-descriptions-item>
          <t-descriptions-item label="账号状态">{{ account.enabled ? '启用' : '停用' }}</t-descriptions-item>
          <t-descriptions-item label="登录状态">{{ loginStatusText(account.platform_login_status) }}</t-descriptions-item>
          <t-descriptions-item label="备注" full>{{ account.remark || '—' }}</t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection>
      <ResourceSection title="当前绑定窗口">
        <ResourceDescriptions>
          <t-descriptions-item label="窗口名称">{{ profile?.bit_name || (account.browser_profile_id ? '暂不可用' : '未绑定') }}</t-descriptions-item>
          <t-descriptions-item label="窗口分组">{{ profile?.bit_group_name || '—' }}</t-descriptions-item>
        </ResourceDescriptions>
        <p v-if="!loading && windowHint" class="account-window-hint">{{ windowHint }}</p>
      </ResourceSection>
    </template>
    <template #footer>
      <t-button variant="outline" :disabled="operating" @click="close">关闭</t-button>
      <t-button v-if="windowOpen !== null" theme="primary" :loading="operating" :disabled="loading || !!windowHint" @click="toggleWindow">{{ windowOpen ? '关闭窗口' : '打开窗口' }}</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.account-window-hint { color: var(--wt-text-secondary); margin: 12px 0 0; line-height: 22px; }
</style>
