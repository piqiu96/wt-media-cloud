import { expect, it } from 'vitest'
import { buildWorkInteractionInput, quickInteractionActions } from './workInteraction.js'

const work = { id: '9007199254740993', operator_id: '3', media_account_id: '17', title: '新作', platform: 'bilibili' }
const actor = { id: 3, role: 'operator' }

it('keeps the exact work ID and pins only the comment produced by the same task', () => {
  const input = buildWorkInteractionInput(work, actor, {
    actions: ['like', 'first_comment'], content: ' 游戏攻略见简介。 ', pin: true, media_account_id: '99',
  }, 'same-key')
  expect(input).toEqual({
    name: '互动 · 新作', interval_seconds: 10, request_key: 'same-key', items: [{ work_id: work.id, actions: [
      { step: 1, action: 'first_comment', params: { content: '游戏攻略见简介。' } },
      { step: 2, action: 'pin', params: { target_from_step: 1 } },
      { step: 3, action: 'like' },
    ] }],
  })
})

it('accepts an original-account like without a comment and rejects forged or unavailable actions', () => {
  expect(buildWorkInteractionInput(work, actor, { actions: ['like'], pin: true }, 'key').items[0].actions)
    .toEqual([{ step: 1, action: 'like' }])
  expect(quickInteractionActions({ ...work, platform: 'baidu' })).toEqual(['first_comment'])
  expect(() => buildWorkInteractionInput({ ...work, platform: 'baidu' }, actor, { actions: ['like'] }, 'key')).toThrow('暂不支持')
  expect(() => buildWorkInteractionInput(work, actor, { actions: ['favorite'] }, 'key')).toThrow('暂不支持')
  expect(() => buildWorkInteractionInput(work, actor, { actions: ['like', 'like'] }, 'key')).toThrow('暂不支持')
})

it('rejects foreign works, administrators and a changed original account', () => {
  expect(() => buildWorkInteractionInput(work, { ...actor, id: 6 }, { actions: ['like'] }, 'key')).toThrow('所属运营')
  expect(() => buildWorkInteractionInput(work, { ...actor, role: 'admin' }, { actions: ['like'] }, 'key')).toThrow('无权发起')
  expect(() => buildWorkInteractionInput({ ...work, media_account_id: '18' }, actor, { actions: ['like'] }, 'key', work)).toThrow('发布账号已变化')
})
