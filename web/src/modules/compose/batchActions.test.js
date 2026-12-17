import { describe, expect, it } from 'vitest'
import { batchState, batchProgress, bulkResultMessage, taskActionEligible } from './batchActions.js'
describe('batch action scope and outcome',()=>{
  it('keeps completion separate from success',()=>{
    expect(batchProgress({pending:2,running:1,success:2,failed:3,cancelled:2})).toEqual({total:10,finished:7,percent:70})
  })
  it('protects hard failures and distinguishes requested stopping from terminal cancellation',()=>{
    expect(taskActionEligible({status:'failed',error_code:'aspect_mismatch'},'retry',true)).toBe(false)
    expect(taskActionEligible({status:'cancelled'},'retry',false)).toBe(false)
    expect(taskActionEligible({status:'running',cancel_requested:true},'cancel')).toBe(false)
    expect(taskActionEligible({status:'running'},'cancel')).toBe(true)
  })
  it('reports partial request acceptance without claiming all tasks were cancelled',()=>{
    expect(bulkResultMessage({accepted:2,skipped:1,failed:1},'cancel')).toBe('取消请求已受理 2 条，跳过 1 条，失败 1 条')
  })
})
it('derives six mutually exclusive states from child counts', () => {
  expect([{pending:1},{pending:1,success:1},{failed:1,success:1},{failed:1,cancelled:2},{success:2,cancelled:1},{cancelled:2}].map(batchState)).toEqual(['pending','running','partial_failed','failed','success','cancelled'])
})
