import { describe, expect, it } from 'vitest'
import { groupOverridePayload, validateTaskGroup } from './taskGroupOverrides.js'
const fields=[{key:'ad_start_min_seconds',label:'开始',type:'integer',minimum:0,required:true,editable:true},{key:'ad_start_max_seconds',label:'结束',type:'integer',minimum:1,maximum:50,required:true,editable:true},{key:'fixed',type:'integer'},{key:'guide_video_url',type:'string',editable:false}]
const group={key:'a',params:{ad_start_min_seconds:0,ad_start_max_seconds:30,fixed:3,guide_video_url:'secret'}}
describe('inherited task group parameters',()=>{
  it('excludes fixed values and guide URLs even if supplied by an altered client draft',()=>{
    expect(groupOverridePayload([group],{a:{ad_start_min_seconds:0,ad_start_max_seconds:40,fixed:999,guide_video_url:'override'}},fields)).toEqual([{key:'a',params:{ad_start_max_seconds:40}}])
  })
  it('checks cross-field constraints, cleared required values, and upper bounds',()=>{
    expect(validateTaskGroup(group,{...group.params,ad_start_max_seconds:0},fields)).toHaveProperty('ad_start_max_seconds')
    expect(validateTaskGroup(group,{...group.params,ad_start_max_seconds:51},fields).ad_start_max_seconds).toContain('50')
    expect(validateTaskGroup(group,{...group.params,ad_start_min_seconds:null},fields)).toHaveProperty('ad_start_min_seconds')
  })
})
