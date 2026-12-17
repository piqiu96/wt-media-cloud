import { describe, expect, it } from 'vitest'
import { schemaFields } from './schemaFields.js'

const AS_STORED = {
  type: 'object',
  properties: {
    ad_start_max_seconds: { type: 'integer', title: '结束秒数', minimum: 1 },
    ad_start_min_seconds: { type: 'integer', title: '开始秒数', minimum: 0 },
  },
  required: ['ad_start_min_seconds', 'ad_start_max_seconds'],
}

describe('schema fields', () => {
  it('puts start before end no matter how the keys came back', () => {
    expect(schemaFields(AS_STORED).map((field) => field.key)).toEqual(['ad_start_min_seconds', 'ad_start_max_seconds'])
  })

  it('keeps parameters it does not know after the known ones, in schema order', () => {
    const schema = { properties: { zeta: {}, ad_start_min_seconds: {}, alpha: {}, ad_start_max_seconds: {} } }
    expect(schemaFields(schema).map((field) => field.key)).toEqual(['ad_start_min_seconds', 'ad_start_max_seconds', 'zeta', 'alpha'])
  })

  it('reads the label, type, minimum and required flag off the schema', () => {
    const [start, end] = schemaFields(AS_STORED)
    expect(start).toEqual({ key: 'ad_start_min_seconds', label: '开始秒数', type: 'integer', minimum: 0, required: true })
    expect(end.minimum).toBe(1)
    expect(end.required).toBe(true)
  })

  it('leaves out of required whatever the schema does not require', () => {
    const schema = { properties: { insert_seconds: { type: 'integer', title: '插入秒数' } } }
    expect(schemaFields(schema)).toEqual([{ key: 'insert_seconds', label: '插入秒数', type: 'integer', minimum: undefined, required: false }])
  })

  it('falls back to the key as the label and to string as the type', () => {
    expect(schemaFields({ properties: { note: {} } })[0]).toMatchObject({ label: 'note', type: 'string' })
  })

  it('is empty for a missing or shapeless schema', () => {
    expect(schemaFields(undefined)).toEqual([])
    expect(schemaFields({})).toEqual([])
    expect(schemaFields({ properties: null })).toEqual([])
  })
})

it('keeps URL, video and image controls distinct', () => {
 const fields = schemaFields({properties:{website:{type:'string', format:'uri'}, clip:{type:'integer',resource_type:'video'}, cover:{type:'integer',resource_type:'image'}}})
 expect(fields.map(field => field.resource_type)).toEqual([undefined,'video','image'])
})
