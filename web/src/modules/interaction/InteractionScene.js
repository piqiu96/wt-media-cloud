import { invoke } from '@tauri-apps/api/core';
import { isInteractionID } from './InteractionTask.js';

export const nativeInteractionDesktop = () =>
  typeof window !== 'undefined' && Boolean(window.__TAURI_INTERNALS__);

export async function handleInteractionHuman({
  userId, taskId, itemId, sceneId, resume = false, native = nativeInteractionDesktop(), invokeImpl = invoke,
}) {
  if (!native) throw new Error('请在原任务所属电脑的桌面安装版中处理');
  if (![userId, taskId, itemId].every(isInteractionID)) {
    throw new Error('互动任务或登录身份已变化，请刷新后重试');
  }
  const args = { user_id: userId, task_id: taskId, item_id: itemId };
  if (!resume) return invokeImpl('local_interaction_scene', { args });
  if (typeof sceneId !== 'string' || !/^[0-9a-f]{32}$/.test(sceneId)) {
    throw new Error('原互动现场信息无效，请重新打开');
  }
  return invokeImpl('local_interaction_resume', { args, sceneId });
}
