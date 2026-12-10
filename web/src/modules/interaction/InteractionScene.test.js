import { expect, it, vi } from 'vitest';
import { handleInteractionHuman } from './InteractionScene.js';

const taskId = '9007199254740993';
const itemId = '9007199254740995';
const sceneId = '0123456789abcdef0123456789abcdef';

it('opens the exact item and only requests continuation with the returned scene ID', async () => {
  const opened = { task_id: taskId, item_id: itemId, scene_id: sceneId, status: 'awaiting_human' };
  const invokeImpl = vi.fn().mockResolvedValueOnce(opened)
    .mockResolvedValueOnce({ ...opened, status: 'resume_requested' });
  const input = { userId: '7', taskId, itemId, native: true, invokeImpl };
  const scene = await handleInteractionHuman(input);
  const args = { user_id: '7', task_id: taskId, item_id: itemId };
  expect(invokeImpl).toHaveBeenCalledExactlyOnceWith('local_interaction_scene', { args });
  await expect(handleInteractionHuman({ ...input, resume: true, sceneId: scene.scene_id }))
    .resolves.toMatchObject({ status: 'resume_requested' });
  expect(invokeImpl).toHaveBeenNthCalledWith(2, 'local_interaction_resume', { args, sceneId });
});

it('refuses browser, malformed identity and malformed scene inputs before invoking', async () => {
  const invokeImpl = vi.fn();
  const input = { userId: '7', taskId, itemId, native: true, invokeImpl };
  await expect(handleInteractionHuman({ ...input, native: false })).rejects.toThrow('安装版');
  await expect(handleInteractionHuman({ ...input, itemId: 5 })).rejects.toThrow('任务');
  await expect(handleInteractionHuman({ ...input, resume: true })).rejects.toThrow('现场');
  await expect(handleInteractionHuman({ ...input, resume: true, sceneId: sceneId.toUpperCase() })).rejects.toThrow('现场');
  expect(invokeImpl).not.toHaveBeenCalled();
});
