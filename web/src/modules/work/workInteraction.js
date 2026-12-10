import {
  buildInteractionInput, interactionLimits, interactionPlatforms, isInteractionID, workInteractionReason,
} from '../interaction/InteractionTask.js'
import { canRunLocalAgent } from '../../utils.js'

export function quickInteractionActions(work) {
  if (work?.platform === 'bilibili') return ['first_comment', 'like']
  if (work?.platform === 'baidu') return ['first_comment']
  return []
}

export function buildWorkInteractionInput(work, actor, draft, requestKey, original = work) {
  if (!canRunLocalAgent(actor)) throw new Error('当前账号无权发起互动')
  const reason = workInteractionReason(work, actor)
  if (reason) throw new Error(reason)
  if (!interactionPlatforms.includes(work.platform)) throw new Error('该平台暂不支持互动')
  if (!isInteractionID(String(work.media_account_id))) throw new Error('作品缺少发布账号')
  if (String(work.media_account_id) !== String(original.media_account_id) || work.platform !== original.platform) {
    throw new Error('作品发布账号已变化，请重新打开')
  }
  const chosen = new Set(draft.actions)
  if (!chosen.size) throw new Error('请选择互动动作')
  if (chosen.size !== draft.actions.length || [...chosen].some(action => !quickInteractionActions(work).includes(action))) {
    throw new Error('该平台暂不支持此互动动作')
  }
  const actions = []
  if (chosen.has('first_comment')) {
    actions.push({ action: 'first_comment', params: { content: draft.content } })
    if (draft.pin) actions.push({ action: 'pin', params: { target_from_step: 1 } })
  }
  if (chosen.has('like')) actions.push({ action: 'like' })
  const name = [...`互动 · ${work.title || `作品 ${work.id}`}`].slice(0, interactionLimits.name).join('')
  return buildInteractionInput({ name, interval_seconds: 10, items: [{ work_id: String(work.id), actions }] }, requestKey)
}
