import { describe,it,expect } from 'vitest'
import { settingFields,initialParams,validateSettings } from './strategySettings.js'
import { validateTaskGroup } from './taskGroupOverrides.js'

describe('dynamic composition defaults and bounds',()=>{
 const schema={properties:{max_duration_seconds:{type:'number',minimum:1,maximum_from_strategy:true,editable:true}},required:['max_duration_seconds']}
 const fields=settingFields(schema,{max_duration_seconds:180})
 it('prefills deployment defaults rather than lower bounds',()=>expect(initialParams(fields)).toEqual({max_duration_seconds:180}))
 it('rejects increasing the strategy cap',()=>{
  const group={params:{max_duration_seconds:180}}
  expect(validateTaskGroup(group,{...group.params,max_duration_seconds:100},fields)).toEqual({})
  expect(validateTaskGroup(group,{...group.params,max_duration_seconds:200},fields)).toHaveProperty('max_duration_seconds')
 })
 it('accepts HTTPS links for ordinary URI parameters',()=>{
  const fields=[{key:'website',format:'uri',type:'string',required:true,label:'开头'}]
  const group={key:'one',name:'成片',platforms:['baidu'],copies:1,params:{website:'https://example.org/article'}}
  expect(validateSettings([group],fields)).toEqual({})
  expect(validateSettings([{...group,params:{website:'file:///tmp/video.mp4'}}],fields)).toHaveProperty('one')
 })
})
