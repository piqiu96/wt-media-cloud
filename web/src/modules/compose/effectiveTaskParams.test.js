import { describe,it,expect } from 'vitest'
import { changedTaskParams } from './effectiveTaskParams.js'
describe('effective task params',()=>{
 it('shows final values only for opened, actually changed template parameters',()=>{
  const group={params:{start:0,end:90,locked:3,clip:'private'}}
  const fields=[{key:'start',label:'起点',editable:true},{key:'end',label:'终点',editable:true},{key:'locked',editable:false},{key:'clip',editable:true,resource_type:'video'}]
  expect(changedTaskParams(group,{start:0,end:45,locked:6,clip:'other'},fields)).toEqual([{key:'end',label:'终点',value:45}])
  expect(changedTaskParams(group,{},fields)).toEqual([])
 })
})
