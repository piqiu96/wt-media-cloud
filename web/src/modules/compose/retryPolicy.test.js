import { expect, it } from 'vitest'
import { isRetryableTask, selectionDisabled } from './retryPolicy.js'
it('limits selection and retry to actionable tasks', () => {
  for (const status of ['cancelled', 'success', 'running', 'pending']) expect(isRetryableTask({status,error_code:'storage_error'})).toBe(false)
  for (const error_code of ['aspect_mismatch','template_unavailable','input_missing','input_invalid']) expect(selectionDisabled({status:'failed',error_code})).toBeTruthy()
  for (const error_code of ['storage_error','worker_interrupted','task_timeout','execution_failed']) expect(isRetryableTask({status:'failed',error_code})).toBe(true)
  expect(selectionDisabled({status:'running',cancel_requested:true})).toBe('已请求取消')
})
