import { describe, expect, it } from 'vitest'
import { effectiveConfig, validateOverrides } from './taskOverrides.js'

const FIELDS = [
  { key: 'ad_start_min_seconds', label: '开始秒数', type: 'integer', minimum: 0, required: true },
  { key: 'ad_start_max_seconds', label: '结束秒数', type: 'integer', minimum: 1, required: true },
  { key: 'insert_seconds', label: '插入秒数', type: 'integer', minimum: 0, required: false },
]
const STRATEGY = { ad_start_min_seconds: 0, ad_start_max_seconds: 30 }

describe('effective config', () => {
  it('lets a filled override win over the strategy value', () => {
    expect(effectiveConfig(FIELDS, STRATEGY, { ad_start_max_seconds: 45 })).toEqual({ ad_start_min_seconds: 0, ad_start_max_seconds: 45 })
  })

  it('falls back to the strategy for a cleared field', () => {
    expect(effectiveConfig(FIELDS, STRATEGY, { ad_start_max_seconds: '' })).toEqual({ ad_start_min_seconds: 0, ad_start_max_seconds: 30 })
  })
})

describe('validation speaks Chinese and judges the effective value', () => {
  it('asks for a required field the strategy did not fill either', () => {
    expect(validateOverrides(FIELDS, {}, {})).toEqual({ ad_start_min_seconds: '请填写「开始秒数」', ad_start_max_seconds: '请填写「结束秒数」' })
  })

  it('does not ask for a required field the strategy already fills', () => {
    expect(validateOverrides(FIELDS, STRATEGY, {})).toEqual({})
  })

  it('rejects a value below the minimum, a non-number and a fraction', () => {
    expect(validateOverrides(FIELDS, STRATEGY, { ad_start_max_seconds: -5 }).ad_start_max_seconds).toBe('「结束秒数」不能小于 1')
    expect(validateOverrides(FIELDS, STRATEGY, { ad_start_max_seconds: 'abc' }).ad_start_max_seconds).toBe('「结束秒数」必须是数字')
    expect(validateOverrides(FIELDS, STRATEGY, { ad_start_max_seconds: 12.5 }).ad_start_max_seconds).toBe('「结束秒数」必须是整数')
  })

})
