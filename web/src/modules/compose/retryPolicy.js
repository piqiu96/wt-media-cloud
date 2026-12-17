const recoverable = new Set(['storage_error', 'worker_interrupted', 'task_timeout', 'execution_failed', 'input_preparation_failed'])
export function isRetryableTask(task) {
  return task?.status === 'failed' && recoverable.has(task.error_code)
}
export function selectionDisabled(task) {
  if (task.status === 'running' && task.cancel_requested) return '已请求取消'
  if (['pending','running'].includes(task.status) || isRetryableTask(task)) return ''
  return {success:'已完成，无法取消或重试', cancelled:'已取消，无法重试'}[task.status] || '失败原因不可恢复，请检查素材和策略'
}
export function taskCheckProps({row}) {
  const title = selectionDisabled(row)
  return {disabled:Boolean(title), title}
}
