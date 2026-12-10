import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { beforeEach, expect, it, vi } from 'vitest'
import InteractionSavedGuide from '../../interaction/InteractionSavedGuide.vue'
import WorkInteractionDialog from './WorkInteractionDialog.vue'

const service = vi.hoisted(() => ({ me: vi.fn(), work: vi.fn(), task: vi.fn(), create: vi.fn(), control: vi.fn() }))
vi.mock('../../../shared/api/session.js', () => ({ createSessionClient: () => ({ me: service.me }) }))
vi.mock('../../../shared/api/work.js', () => ({ createWorkClient: () => ({ get: service.work }) }))
vi.mock('../../interaction/InteractionTask.js', async importOriginal => ({
  ...await importOriginal(),
  createInteractionTaskClient: () => ({ get: service.task, create: service.create, control: service.control }),
}))
vi.mock('../../../shared/ui/feedback/index.js', () => ({ feedback: { toast: { info: vi.fn(), error: vi.fn() } } }))

const actor = { id: '3', role: 'operator' }
const work = { id: '27', title: '游戏攻略', operator_id: '3', media_account_id: '17', platform: 'bilibili' }
const task = { id: '39', operator_id: '3', status: 'pending', revision: '1' }

async function setup(component, props) {
  let state
  const emit = vi.fn()
  await renderToString(createSSRApp({ setup() {
    state = component.setup(props, { emit, expose: () => {} })
    return () => null
  } }))
  return { state, emit }
}

beforeEach(() => {
  vi.resetAllMocks()
  service.me.mockResolvedValue(actor)
  service.work.mockResolvedValue(work)
  service.create.mockResolvedValue(task)
  service.task.mockResolvedValue(task)
})

it('retries the exact saved request after losing the first response and waits for explicit execution', async () => {
  const { state, emit } = await setup(WorkInteractionDialog, { actor, work, visible: true })
  state.draft.value.content = '攻略在这里。'
  state.draft.value.pin = true
  service.create.mockRejectedValueOnce(new Error('连接断开'))
  await state.save()
  expect(state.error.value).toContain('保存结果待确认')
  expect(state.saved.value).toBeNull()
  service.work.mockResolvedValue({ ...work, title: '作品标题已更新' })
  await state.save()
  expect(service.create.mock.calls[1]).toEqual(service.create.mock.calls[0])
  expect(state.saved.value).toEqual(task)
  expect(service.control).not.toHaveBeenCalled()
  expect(emit).not.toHaveBeenCalled()
  state.finish()
  expect(emit.mock.calls).toEqual([['update:visible', false], ['saved', task]])
})

it('rechecks the owner and revision after saving, and only starts the same pending task', async () => {
  const { state, emit } = await setup(InteractionSavedGuide, { actor, task })
  service.task.mockResolvedValueOnce({ ...task, revision: '2' })
  await state.start()
  expect(service.control).not.toHaveBeenCalled()
  expect(emit).not.toHaveBeenCalled()
  expect(state.error.value).toContain('任务已变化')

  const ready = await setup(InteractionSavedGuide, { actor, task })
  await ready.state.start()
  expect(service.control).toHaveBeenCalledExactlyOnceWith(task.id, 'start', task.revision)
  expect(ready.emit).toHaveBeenCalledExactlyOnceWith('close')
})
