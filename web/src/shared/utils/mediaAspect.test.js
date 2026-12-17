import { expect, it } from 'vitest'
import { aspectLabel, classifyAspect, STRATEGY_ASPECTS } from './mediaAspect'
it('classifies actual dimensions and labels each media kind', () => {
  expect([[4,3],[3,4],[3,3],[0,3]].map(pair => classifyAspect(...pair))).toEqual(['landscape','portrait','square',''])
  expect(STRATEGY_ASPECTS.map(item => aspectLabel(item.value))).toEqual(['横屏','竖屏'])
  expect(aspectLabel('square', 'image')).toBe('方图')
})
