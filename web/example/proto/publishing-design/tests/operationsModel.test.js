import { describe, expect, it } from 'vitest'
import { metricsForWork } from '../works/workMetrics.js'
import { declarationOptions, seed } from '../model.js'
import { confirmContent } from '../batchContentActions.js'
import { runBatchCommand, startReviewScope } from '../batchLifecycle.js'
import { operationURL, readOperationRoute, legacyOperationURL } from '../routes.js'
import { addExternalWork, approveReduced, captureMaterial, createInteraction, createReplication, ensureOperationsAccounts, initOperations, observeWork, setReplicationAccounts, simulatePublicResult, syncReplicationInteractions, synthesize, syncCommentInbox, commentSyncSettings, updateCommentSync, worksList } from '../works/operationsModel.js'
import { replicationAccounts } from '../works/replicationAccounts.js'

const actor = { id: 'chen', name: '陈小雨', role: '高级运营' }
const url = path => new URL(path, 'http://localhost')
function setup() {
  const db = seed()
  initOperations(db)
  ensureOperationsAccounts(db)
  return db
}

describe('作品、复刻和互动原型', () => {
  it('保留静态菜单、动态详情、查询参数并移除旧地址映射', () => {
    const detail = operationURL('replications', { replicationId: 1 })
    expect(readOperationRoute(url(detail))).toMatchObject({ page: 'replications', replicationId: 1, invalidDetail: false })
    expect(readOperationRoute(url(`${detail}/extra`))).toMatchObject({ page: 'replications', invalidDetail: true })
    const comments = operationURL('comments', { workId: 1, accountId: 21, replyStatus: 'unreplied' })
    expect(readOperationRoute(url(comments))).toMatchObject({ page: 'comments', workId: '1', accountId: '21', replyStatus: 'unreplied' })
    expect(legacyOperationURL(url('/example/proto/content-operations/index.html#interact/replies'))).toBeNull()
  })

  it('去重外部作品，晚入库保留基线及未知增长', () => {
    const db = setup()
    const form = { title: '示例', author: '', url: 'https://www.bilibili.com/video/BVdemo851?tracking=1', publishedAt: new Date(Date.now() - 5 * 86400000).toISOString() }
    const result = addExternalWork(db, form, actor)
    const work = worksList(db, actor).find(item => item.id === result.work.id)
    expect(work).toMatchObject({ active: true, growth: null })
    expect(work.latest).toBeUndefined()
    expect(addExternalWork(db, { ...form, url: form.url.split('?')[0] }, actor)).toMatchObject({ existing: true, work: { id: result.work.id } })
  })

  it('旧的录入占位读数不作为播放基线，未知发布时间可手动观察', () => {
    const db = setup()
    const { work } = addExternalWork(db, { title: '旧示例', author: '', url: 'https://www.bilibili.com/video/BVdemo852' }, actor)
    work.samples = [{ at: work.addedAt, views: 0, likes: 0, comments: 0 }]
    const current = () => worksList(db, actor).find(item => item.id === work.id)
    expect(current()).toMatchObject({ records: [], growth: null, observationState: '待确认发布时间' })
    observeWork(db, current(), 14)
    expect(current().observationState).toBe('观察中')
    observeWork(db, current(), 0)
    expect(current().observationState).toBe('已停止')
  })

  it.each([['百家号', 21], ['B站', 11]])('单平台 %s 降量后逐一配对，确认内容后才创建任务', (platform, interactionAccountId) => {
    const db = setup(), work = worksList(db, actor).find(row => row.source === 'external')
    const category = '三角洲行动'
    const publishAccountIds = replicationAccounts(db, { ownerId: actor.id, platform, category }).map(account => account.id).filter(id => id !== interactionAccountId)
    const task = createReplication(db, work, { name: '降量复刻', quantity: 5, platform, category, publishAccountIds, strategy: '默认', preview: false,
      after: { accountIds: [interactionAccountId], actions: ['点赞'], messages: {} } }, actor)
    captureMaterial(task, null)
    expect(task.status).toBe('素材待处理')
    captureMaterial(task, { type: '替代素材', name: '样例' })
    synthesize(db, task, 4)
    expect(task.status).toBe('合成待处理')
    expect(task.batchId).toBeUndefined()
    approveReduced(db, task, actor)
    const batch = db.batches.find(batch => batch.id === task.batchId)
    expect(batch.targets[0].count).toBe(5)
    expect(batch.candidates.map(row => row.accountId)).toEqual(publishAccountIds.slice(0, 4))
    expect(db.tasks.filter(row => row.batchId === batch.id)).toHaveLength(0)
    const unapproved = startReviewScope(db, batch)
    expect(() => runBatchCommand(db, batch, 'execute', { scope: unapproved.signature, partial: true })).toThrow('请补齐并确认')
    for (const row of batch.candidates) {
      row.declaration = declarationOptions(platform)[0].value
      expect(confirmContent(row, db).ok).toBe(true)
    }
    const ready = startReviewScope(db, batch)
    runBatchCommand(db, batch, 'execute', { scope: ready.signature, partial: true })
    const rows = db.tasks.filter(row => row.batchId === batch.id)
    expect(rows).toHaveLength(4)
    expect(task.approvedQuantity).toBe(4)
    const first = rows.find(row => batch.executionGroup.taskIds.includes(row.id))
    simulatePublicResult(db, batch, first, actor)
    syncReplicationInteractions(db)
    syncReplicationInteractions(db)
    syncCommentInbox(db, actor, { manual: true })
    expect(worksList(db, actor).find(item => item.id === first.workId)).toMatchObject({ source: 'internal', taskId: first.id, unreplied: 2 })
    expect(db.operations.interactions).toMatchObject([{ replicationId: task.id, workId: first.workId }])
    expect(rows.filter(row => row.status === '已发布')).toHaveLength(1)
  })

  it('自家作品同平台排除原账号，拒绝同一平台身份并在调整后重新核对', () => {
    const db = setup()
    const work = worksList(db, actor).find(row => row.demonstration)
    const config = { name: '复刻本人作品', quantity: 2, platform: work.platform, category: work.category, strategy: '默认' }
    const accounts = replicationAccounts(db, { ...config, ownerId: actor.id, referenceAccountId: work.accountId })
    const [first, second, third] = accounts.map(account => account.id)
    expect(() => createReplication(db, work, { ...config, publishAccountIds: [work.accountId, first] }, actor)).toThrow('原发布账号')
    expect(() => createReplication(db, work, { ...config, publishAccountIds: [first, first] }, actor)).toThrow('只能发布一条')
    const task = createReplication(db, work, { ...config, publishAccountIds: [first, second] }, actor)
    captureMaterial(task, { name: '示例' })
    synthesize(db, task, 1)
    approveReduced(db, task, actor)
    const batch = db.batches.find(entry => entry.id === task.batchId)
    batch.candidates[0].contentApproved = true
    setReplicationAccounts(db, task, [third], actor, work)
    expect(batch.candidates[0]).toMatchObject({ accountId: third, contentApproved: false })
  })

  it('升级原型内置旧账号的归属，演示作品仍可跟进评论', () => {
    const db = seed()
    delete db.accounts.find(account => account.id === 21).ownerId
    initOperations(db)
    ensureOperationsAccounts(db)
    expect(db.accounts.find(account => account.id === 21).ownerId).toBe('chen')
    expect(db.accounts.find(account => account.id === 7121).ownerId).toBe('chen')
  })

  it('多个作品分别生成独立任务，保留每个账号的定稿', () => {
    const db = setup(), works = worksList(db, actor).filter(work => work.platform === 'B站').slice(0, 2)
    const tasks = works.map((work, index) => createInteraction(db, work, { accountIds: [11, 7111], actions: ['点赞', '评论'], messages: { 11: '通用模板', 7111: `作品点评 ${index}` } }, actor.id))
    expect(tasks.map(task => task.id)).toEqual([1, 2])
    expect(tasks[1].results.find(result => result.accountId === 7111 && result.action === '评论').message).toBe('作品点评 1')
  })
  it('迁移旧任务 ID 并保留批次回链和后续自增编号', () => {
    const db = setup()
    db.operations.replications.push({ id: 'REP-old', createdAt: '2026-11-25T01:00:00Z' })
    db.operations.interactions.push({ id: 'INT-old', replicationId: 'REP-old', createdAt: '2026-11-25T02:00:00Z' })
    db.batches[0].replicationId = 'REP-old'
    initOperations(db)
    expect(db.operations.replications[0].id).toBe(1)
    expect(db.operations.interactions[0]).toMatchObject({ id: 1, replicationId: 1 })
    expect(db.batches[0].replicationId).toBe(1)
    const existing = Math.max(...worksList(db, actor).map(work => work.recordId))
    addExternalWork(db, { title: '新作品', author: '', url: 'https://www.bilibili.com/video/BVsequence' }, actor)
    expect(worksList(db, actor).find(work => work.platformId === 'BVsequence').recordId).toBe(existing + 1)
  })

  it('每日到点同步一次，手动同步随时可用且保留回复', () => {
    const db = setup(), now = time => Date.parse(`2026-11-25T${time}:00+08:00`)
    expect(syncCommentInbox(db, actor, { now: now('08:59') })).toBe(false)
    expect(syncCommentInbox(db, actor, { now: now('08:59'), manual: true })).toBe(true)
    expect(syncCommentInbox(db, actor, { now: now('09:00') })).toBe(true)
    expect(syncCommentInbox(db, actor, { now: now('09:05') })).toBe(false)
    expect(commentSyncSettings(db, actor.id).lastMode).toBe('定时')
    updateCommentSync(db, actor.id, { enabled: false })
    expect(syncCommentInbox(db, actor, { now: now('09:10'), manual: true })).toBe(true)
    expect(db.operations.comments.filter(comment => Boolean(comment.reply))).toHaveLength(1)
  })

  it('按平台和内容形态启用观察指标', () => {
    const keys = (platform, format) => metricsForWork({ platform, format }).map(field => field.key)
    expect(keys('B站', 'video')).toEqual(expect.arrayContaining(['views', 'favorites', 'coins']))
    expect(keys('小红书', 'article')).toEqual(['likes', 'favorites', 'comments'])
    expect(keys('百家号', 'article')).toContain('reads')
    expect(keys('百家号', 'article')).not.toContain('views')
  })

})
