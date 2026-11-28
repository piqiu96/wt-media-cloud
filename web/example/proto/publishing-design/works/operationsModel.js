import { formatDateTime } from '../../../../src/shared/utils/datetime.js'
import { defaults, picture, platforms } from '../model.js'
import { publicWork, verifyResult } from '../taskActions.js'
import { taskContent, taskTitle } from '../taskExperience.js'
import { claimTask, nextId, setResult } from '../relationships.js'
import { batchState, rowsFor, trustedPublicTask } from '../batchLifecycle.js'
import { initCandidate } from '../content.js'
import { validateReplicationAccounts } from './replicationAccounts.js'
import { preparationRecord, previewExecutionSettings } from '../preparationPreview.js'
import { reconcileExecutionGroup } from '../batchExecutionSettings.js'
import { batchCreationDraft } from '../creationDrafts.js'
import { exampleMetrics } from './workMetrics.js'

const day = 86400000
const timestamp = () => new Date().toISOString()
export const interactionActions = ['点赞', '收藏', '评论']
export const interactionPlatforms = ['B站', '百家号']
export const dateText = value => value ? formatDateTime(value, { timeZone: 'Asia/Shanghai' }) : '—'

export function nextOperationId(db, kind) {
  const sequences = db.operations.sequences ||= {}
  return sequences[kind] = (sequences[kind] || 0) + 1
}

export function ensureWorkNumbers(db) {
  const numbers = db.operations.workNumbers ||= {}
  const records = [db.operations.ownDemo, ...(db.works || []), ...db.operations.external].filter(Boolean)
  for (const work of records) {
    const key = `${work.platform}:${work.platformId}`
    numbers[key] ||= nextOperationId(db, 'works')
  }
}

function migrateOperationIds(db) {
  const operations = db.operations
  const sequences = operations.sequences ||= {}
  const migrated = new Map()
  for (const kind of ['replications', 'interactions', 'comments']) {
    const rows = operations[kind]
    for (const row of rows) if (Number.isSafeInteger(row.id)) sequences[kind] = Math.max(sequences[kind] || 0, row.id)
    for (const row of rows.slice().sort((a, b) => Date.parse(a.createdAt || a.receivedAt) - Date.parse(b.createdAt || b.receivedAt))) {
      if (Number.isSafeInteger(row.id)) continue
      const previous = row.id
      row.id = nextOperationId(db, kind)
      if (kind === 'replications') migrated.set(previous, row.id)
    }
  }
  const references = [...db.batches.flatMap(batch => [batch, batch.draft]), ...db.assets, ...operations.interactions]
  for (const record of references) if (migrated.has(record?.replicationId)) record.replicationId = migrated.get(record.replicationId)
}

export const matchesWorkRoute = (work, id) => id != null && (String(work.recordId) === String(id) || String(work.id) === String(id))

function samples(publishedAt, age, count) {
  if (age < 1) return []
  const anchor = Date.parse(publishedAt)
  return [...new Set([1, 3, Math.min(age, 7)].filter(n => n <= age))].map((n, index) => ({
    at: new Date(anchor + n * day).toISOString(), views: count * (index + 1),
    likes: Math.floor(count / 13) * (index + 1), favorites: Math.floor(count / 23) * (index + 1), coins: Math.floor(count / 41) * (index + 1), comments: Math.floor(count / 68) * (index + 1),
  }))
}

function ensureMetricExamples(db, now) {
  const bilibiliExamples = ['W-DEMO-EXT', 'W-DEMO-LATE', 'W-DEMO-OLD']
  for (const work of db.operations.external.filter(work => bilibiliExamples.includes(work.id))) {
    const snapshots = [...(work.samples || []), ...(db.operations.observation[work.id]?.samples || [])]
    for (const snapshot of snapshots) {
      if (!Number.isFinite(snapshot.views)) continue
      snapshot.favorites ??= Math.floor(snapshot.views / 23)
      snapshot.coins ??= Math.floor(snapshot.views / 41)
    }
  }
  if (db.operations.external.some(work => work.id === 'W-DEMO-XHS-NOTE')) return
  db.operations.external.push({
    id: 'W-DEMO-XHS-NOTE', source: 'external', demoLink: true, platform: '小红书', format: 'article',
    platformId: '664d162e0010000010000001', title: '三角洲配装图鉴', author: '配装备忘录', category: '三角洲行动',
    cover: picture(5), publishedAt: new Date(now - day).toISOString(), addedAt: new Date(now - day).toISOString(),
    samples: [{ at: new Date(now).toISOString(), likes: 380, favorites: 235, comments: 42 }],
  })
}

export function initOperations(db, now = Date.now()) {
  if (db.operations) {
    migrateOperationIds(db)
    ensureMetricExamples(db, now)
    ensureWorkNumbers(db)
    return
  }
  const published = age => new Date(now - age * day).toISOString()
  const ownAccount = db.accounts.find(account => account.id === 21)
  const own = { id: 'W-DEMO-OWN', platform: '百家号', platformId: 'demo20261125', url: 'https://baijiahao.baidu.com/s?id=demo20261125', accountId: ownAccount?.id, sourceTaskIds: [], demonstration: true }
  const external = [
    { id: 'W-DEMO-EXT', platform: 'B站', platformId: 'BV1demo0025', title: '三角洲零失误撤离路线', age: 2, count: 3600 },
    { id: 'W-DEMO-LATE', platform: 'B站', platformId: 'BV1demo0026', title: '三角洲低成本配装实测', age: 5, count: 8300, late: true },
    { id: 'W-DEMO-OLD', platform: 'B站', platformId: 'BV1demo0027', title: '新手近战操作复盘', age: 20, count: 4300, late: true },
  ].map(({ age, count, late, ...row }, index) => ({
    ...row, demoLink: true, url: `https://www.bilibili.com/video/${row.platformId}`, author: '战术观察站', source: 'external',
    category: '三角洲行动', cover: picture(index + 1), publishedAt: published(age), addedAt: late || age > 7 ? new Date(now).toISOString() : published(age),
    samples: late ? [{ at: new Date(now).toISOString(), views: count, likes: 430, favorites: 190, coins: 76, comments: 68 }] : samples(published(age), age, count),
  }))
  db.operations = {
    external, replications: [], interactions: [], observation: {
      [own.id]: { samples: samples(published(1), 1, 2400) },
    }, ownDemo: { ...own, title: '三角洲单人撤离实战', publishedAt: published(1), cover: picture(0), category: '三角洲行动' },
    comments: [],
  }
  db.operations.comments = demoComments(db, own.id, own.accountId)
  ensureMetricExamples(db, now)
  ensureWorkNumbers(db)
}

export function demoComments(db, workId, accountId) {
  return [
    { id: nextOperationId(db, 'comments'), workId, accountId, author: '树下等风', text: '第二段走的是什么路线？', receivedAt: timestamp() },
    { id: nextOperationId(db, 'comments'), workId, accountId, author: '木子', text: '这套配装大概多少钱？', receivedAt: timestamp() },
    { id: nextOperationId(db, 'comments'), workId, accountId, author: '远山', text: '这段很精彩。', receivedAt: timestamp(), reply: '谢谢！', repliedAt: timestamp() },
  ]
}

export function ensureOperationsAccounts(db) {
  // Older workbench snapshots predate ownership on the built-in demo accounts.
  const builtIn = db.accounts.filter(account => {
    const offset = account.id - platforms.indexOf(account.platform) * 10
    return offset >= 1 && offset <= 3 && account.window === 40 + account.id && !account.sourceAccountId
  })
  for (const account of builtIn) account.ownerId ||= account.id % 10 === 2 ? 'lin' : 'chen'
  const accounts = builtIn.filter(account => account.enabled)
  for (const account of accounts) {
    for (let index = 0; index < 5; index++) {
      const id = index === 0 ? 7100 + account.id : 7200 + account.id * 10 + index
      if (db.accounts.some(item => item.id === id)) continue
      const suffix = index === 0 ? '复刻演示' : `复刻发布演示 ${index + 1}`
      db.accounts.push({ ...account, id, name: `${account.name} · ${suffix}`, window: id, profileId: id, platformUid: `demo-interaction-${id}`, operationsDemo: true })
    }
  }
}

export const canSeeTask = (item, actor) => Boolean(item && (actor.role !== '运营' || item.ownerId === actor.id))
export const canEditTask = (item, actor) => item?.ownerId === actor.id && actor.role !== '管理员'
export const accountName = (db, id) => db.accounts.find(account => account.id === id)?.name || '—'
export const isOwnWork = work => work.source === 'internal'
export const canSeeWork = (db, work, actor) => !isOwnWork(work) || actor.role !== '运营' || db.accounts.some(a => a.id === work.accountId && a.ownerId === actor.id)
export const commentCounts = (db, workId) => {
  const comments = db.operations.comments.filter(comment => comment.workId === workId)
  return { total: comments.length, unreplied: comments.filter(comment => !comment.reply).length }
}

export function worksList(db, actor, now = Date.now()) {
  const internal = [...(db.works || []), db.operations.ownDemo].filter(Boolean).flatMap(entity => {
    const task = db.tasks.find(row => entity.sourceTaskIds?.includes(row.id) && trustedPublicTask(db, row))
    if (!task && !entity.demonstration) return []
    const row = task ? {
      title: taskTitle(task), publishedAt: task.publicAt, cover: taskContent(task).cover,
      category: task.category, taskId: task.id, sourceAssetId: task.assetId,
      sourceMaterialId: db.assets.find(asset => asset.id === task.assetId)?.materialId,
    } : entity
    return [{ ...entity, ...row, demoLink: entity.demonstration || entity.demoLink, source: 'internal', author: accountName(db, entity.accountId), addedAt: row.publishedAt }]
  })
  const visibleInternal = internal.filter(work => canSeeWork(db, work, actor))
  const keys = new Set(visibleInternal.map(work => `${work.platform}:${work.platformId}`))
  return [...visibleInternal, ...db.operations.external.filter(work => !keys.has(`${work.platform}:${work.platformId}`))]
    .map(work => {
      const data = db.operations.observation[work.id] || {}
      const stored = data.samples || work.samples || []
      const records = stored.filter((record, index) => !(index === 0 && !isOwnWork(work) && !work.demoLink &&
        Math.abs(Date.parse(record.at) - Date.parse(work.addedAt)) < 1000 &&
        record.views === 0 && record.likes === 0 && record.comments === 0))
      const deadline = Date.parse(work.publishedAt) + 7 * day
      const active = data.manualUntil ? Date.parse(data.manualUntil) > now : !data.stopped && deadline > now
      const observationUntil = data.manualUntil || (Number.isFinite(deadline) ? new Date(deadline).toISOString() : null)
      const observationState = active ? '观察中' : data.stopped ? '已停止' : observationUntil ? '已到期' : '待确认发布时间'
      const latest = records.at(-1), cutoff = latest && Date.parse(latest.at) - day
      const previous = records.find(record => Date.parse(record.at) === cutoff)
      return { ...work, format: work.format || 'video', recordId: db.operations.workNumbers[`${work.platform}:${work.platformId}`], records, latest, growth: Number.isFinite(previous?.views) && Number.isFinite(latest?.views) ? latest.views - previous.views : null, active, observationUntil, observationState, ...commentCounts(db, work.id) }
    })
}

// The preview produces only the current simulated observation, never missing history.
export function refreshOperationsSamples(db, actor, { now = Date.now() } = {}) {
  const works = worksList(db, actor, now)
  for (const work of works.filter(work => work.active)) {
    const elapsed = now - Date.parse(work.publishedAt)
    const interval = elapsed < day && work.platform === '小红书' ? 6 * 3600000 : day
    const lastAt = Date.parse(work.latest?.at)
    if (Number.isFinite(lastAt) && now - lastAt < interval) continue
    const at = new Date(now).toISOString()
    const data = db.operations.observation[work.id] ||= { samples: work.records }
    data.samples = [...work.records, { at, ...exampleMetrics(work, work.latest) }]
  }
}

export function commentSyncSettings(db, actorId) {
  return db.operations.commentSync?.[actorId] || { enabled: true, time: '09:00', lastAt: null, lastMode: null, scheduledDate: null }
}

export function updateCommentSync(db, actorId, config) {
  const entries = db.operations.commentSync ||= {}
  return entries[actorId] = { ...commentSyncSettings(db, actorId), ...config }
}

export function syncCommentInbox(db, actor, { now = Date.now(), manual = false } = {}) {
  if (actor.role === '管理员') return false
  const settings = commentSyncSettings(db, actor.id)
  const local = new Date(now + 8 * 3600000).toISOString()
  const date = local.slice(0, 10), time = local.slice(11, 16)
  if (!manual && (!settings.enabled || time < settings.time || settings.scheduledDate === date)) return false
  const eligible = worksList(db, actor, now).filter(work => isOwnWork(work) && db.accounts.some(account => account.id === work.accountId && account.ownerId === actor.id))
  for (const work of eligible) {
    if (!db.operations.comments.some(comment => comment.workId === work.id)) db.operations.comments.push(...demoComments(db, work.id, work.accountId))
  }
  updateCommentSync(db, actor.id, { lastAt: new Date(now).toISOString(), lastMode: manual ? '手动' : '定时', scheduledDate: manual ? settings.scheduledDate : date })
  return true
}

export function addExternalWork(db, form, actor) {
  let parsed, platform
  for (const candidate of platforms) {
    try { parsed = publicWork(candidate, form.url.trim()); platform = candidate; break } catch { /* try the next supported platform */ }
  }
  if (!parsed) throw Error('请输入 B站、百家号或小红书的完整公开作品链接。')
  const existing = worksList(db, actor).find(work => work.platform === platform && work.platformId === parsed.id)
  if (existing) return { work: existing, existing: true }
  const input = form.publishedAt
  const time = input && Date.parse(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(input) ? `${input}+08:00` : input)
  if (input && !Number.isFinite(time)) throw Error('请输入有效的实际发布时间。')
  if (time > Date.now()) throw Error('实际发布时间不能晚于当前时间。')
  const publishedAt = input ? new Date(time).toISOString() : null
  if (!form.title.trim()) throw Error('请输入作品标题。')
  const work = { id: crypto.randomUUID(), source: 'external', platform, platformId: parsed.id, url: parsed.url,
    title: form.title.trim(), author: form.author.trim(), format: form.format === 'article' ? 'article' : 'video', category: form.category || '三角洲行动', publishedAt, addedAt: timestamp(),
    samples: [],
  }
  db.operations.external.unshift(work)
  ensureWorkNumbers(db)
  return { work, existing: false }
}

export function observeWork(db, work, days, now = Date.now()) {
  const data = db.operations.observation[work.id] ||= { samples: work.records || [] }
  data.manualUntil = days ? new Date(now + days * day).toISOString() : null
  data.stopped = !days
}

export function createInteraction(db, work, config, ownerId, source = '手动创建', replicationId = null) {
  const accounts = config.accountIds.map(id => db.accounts.find(account => account.id === id))
  if (!work || !interactionPlatforms.includes(work.platform) || !accounts.length || !config.actions.length ||
      accounts.some(account => !account?.enabled || account.platform !== work.platform || account.ownerId !== ownerId)) throw Error('请为每条作品选择可用的本人同平台账号及互动动作。')
  if (config.actions.includes('评论') && accounts.some(account => !config.messages?.[account.id]?.trim())) throw Error('请填写每个评论账号的最终文案。')
  const task = { id: nextOperationId(db, 'interactions'), workId: work.id, title: work.title, platform: work.platform, ownerId,
    source, replicationId, createdAt: timestamp(), paused: false, results: accounts.flatMap(account => config.actions.map(action => ({
      accountId: account.id, action, message: action === '评论' ? config.messages[account.id].trim() : '', state: '待执行',
    }))),
  }
  return task
}

export function interactionState(task) {
  if (task.paused) return '已暂停'
  if (task.results.every(result => result.state === '成功')) return '已完成'
  if (task.results.some(result => ['失败', '待核对'].includes(result.state))) return '需处理'
  if (task.results.some(result => result.state === '成功')) return '部分完成'
  return '待执行'
}

export function createReplication(db, work, config, actor) {
  if (!work || !config.name.trim() || !Number.isInteger(config.quantity) || config.quantity < 1 || config.quantity > 30 ||
      !platforms.includes(config.platform) || !config.category || !config.strategy) throw Error('请填写任务名称、合成策略、目标数量和发布类目。')
  const referenceAccountId = isOwnWork(work) && work.platform === config.platform ? work.accountId : null
  validateReplicationAccounts(db, { ownerId: actor.id, platform: config.platform, category: config.category, referenceAccountId }, config.publishAccountIds, config.quantity)
  if (config.after?.accountIds.some(id => config.publishAccountIds.includes(id))) throw Error('请选择独立的发布后互动账号。')
  const replication = { id: nextOperationId(db, 'replications'), workId: work.id, name: config.name.trim(), workTitle: work.title,
    ownerId: actor.id, category: config.category, platform: config.platform, publishAccountIds: [...config.publishAccountIds],
    referenceAccountId, strategy: config.strategy, strategyId: config.strategyId,
    quantity: config.quantity, declaration: config.declaration || '', preview: config.preview, after: config.after, createdAt: timestamp(),
    status: !isOwnWork(work) ? '待抓取' : work.sourceAssetId ? '待合成' : '素材待处理',
    material: isOwnWork(work) && work.sourceAssetId ? { type: '原发布关联素材', name: work.title, assetId: work.sourceAssetId, materialId: work.sourceMaterialId } : null, outputIds: [], history: [],
  }
  db.operations.replications.unshift(replication)
  return replication
}

function record(task, status, text) {
  task.status = status
  task.history.push({ time: timestamp(), text })
}

export function captureMaterial(task, material) {
  task.material = material
  record(task, material ? '待合成' : '素材待处理', material ? `已确认素材：${material.name}` : '未能取得可用源视频，可以重试或补素材。')
}

export function synthesize(db, task, count) {
  const number = Math.min(count, task.quantity - task.outputIds.length)
  for (let i = 0; i < number; i++) {
    const id = nextId(db), index = task.outputIds.length + 1
    const asset = { id, title: `复刻成片 ${index} · ${[...task.workTitle].slice(0, 9).join('')}`, category: task.category,
      duration: '00:49', ready: true, fileAvailable: true, quality: '普通', cover: picture(index), ownerId: task.ownerId, replicationId: task.id }
    db.assets.push(asset)
    task.outputIds.push(id)
  }
  record(task, task.outputIds.length === task.quantity ? task.preview ? '待预览' : '成片就绪' : '合成待处理', `生成 ${number} 条，已就绪 ${task.outputIds.length} / ${task.quantity} 条。`)
}

export function releaseReplication(db, task, actor) {
  if (task.batchId || !task.outputIds.length || !['成片就绪', '待预览'].includes(task.status)) return
  const assets = task.outputIds.map(id => db.assets.find(asset => asset.id === id))
  if (!task.publishAccountIds || task.publishAccountIds.length < assets.length) return
  const accountIds = task.publishAccountIds.slice(0, assets.length)
  const state = { ...batchCreationDraft(), step: 2, name: task.name, platforms: [task.platform], categories: [task.category],
    assets: [...task.outputIds], sourceAssetIds: [...task.outputIds], desiredQuantity: task.quantity,
    targets: [{ category: task.category, count: task.quantity }], executionSettings: { ...previewExecutionSettings(), exceptionLimit: 1 },
    replicationId: task.id, rows: assets.map((asset, index) => initCandidate({
      ...defaults(task.platform, { ...asset, title: task.workTitle }, db), key: `replication-${asset.id}`,
      platform: task.platform, accountId: accountIds[index], category: asset.category, assetId: asset.id, declaration: task.declaration,
      contentApproved: false, coverApproved: false,
    })),
  }
  const batch = preparationRecord(state, { id: nextId(db), actor, executionReview: true })
  batch.replicationId = task.id
  db.batches.unshift(batch)
  task.batchId = batch.id
  task.approvedQuantity = assets.length
  record(task, '待发布配置', `已保存 ${assets.length} 条候选，请核对发布内容。原定 ${task.quantity} 条。`)
}

export function setReplicationAccounts(db, task, accountIds, actor, reference) {
  const batch = db.batches.find(item => item.id === task.batchId)
  if (!canEditTask(task, actor) || (batch && (batch.firstStartedAt || batch.control === '已取消'))) throw Error('当前复刻的发布账号已锁定。')
  const referenceAccountId = reference?.platform === task.platform && isOwnWork(reference) ? reference.accountId : task.referenceAccountId
  const quantity = batch?.candidates.length || task.approvedQuantity || task.quantity
  validateReplicationAccounts(db, { ...task, referenceAccountId }, accountIds, quantity)
  if (task.after?.accountIds.some(id => accountIds.includes(id))) throw Error('请选择与预设互动账号不同的发布账号。')
  const legacy = !Array.isArray(task.publishAccountIds)
  task.publishAccountIds = [...accountIds]
  task.referenceAccountId = referenceAccountId
  if (batch) {
    batch.candidates.forEach((row, index) => {
      if (!legacy && row.accountId === accountIds[index]) return
      Object.assign(row, { accountId: accountIds[index], contentApproved: false, coverApproved: false })
    })
    batch.draft ||= {}
    batch.draft.rows = batch.candidates.map(row => ({ ...row }))
    batch.version = (batch.version || 0) + 1
    batch.updatedAt = timestamp()
  }
  record(task, task.status, `已更新 ${quantity} 个独立发布账号。`)
}

export function approveReduced(db, task, actor) {
  task.approvedQuantity = task.outputIds.length
  record(task, task.preview ? '待预览' : '成片就绪', `运营确认降量至 ${task.outputIds.length} 条。`)
  if (!task.preview) releaseReplication(db, task, actor)
}

export function simulatePublicResult(db, batch, task, actor) {
  const row = rowsFor(db, batch).find(item => item.id === task.id)
  if (!row || trustedPublicTask(db, row)) return
  if (row.status === '排队中' && !claimTask(db, row)) throw Error('此条任务仍在排队，请等待当前执行组。')
  if (row.status === '执行中') setResult(row, '平台审核中', { evidence: '演示投稿回执' })
  const url = { '百家号': `https://baijiahao.baidu.com/s?id=demo${row.id}`, 'B站': `https://www.bilibili.com/video/BVdemo${row.id}`, '小红书': `https://www.xiaohongshu.com/explore/${row.id.toString(16).padStart(24, '0')}` }[row.platform]
  verifyResult(db, row, { status: '已发布', url, publicAt: timestamp(), attempt: row.attemptHistory?.at(-1)?.number }, actor.name)
  const work = db.works.find(work => work.id === row.workId)
  if (work) work.demoLink = true
  reconcileExecutionGroup(db, batch)
}

export function replicationState(db, task) {
  const batch = db.batches.find(batch => batch.id === task.batchId)
  if (!batch) return task.status
  if (!batch.firstStartedAt) return '待发布配置'
  const rows = rowsFor(db, batch)
  if (!rows.length || !rows.every(row => ['已发布', '已放弃', '已取消', '执行失败'].includes(row.status)) ||
      (rows.some(row => row.status === '执行失败') && batchState(db, batch) !== '已结束')) return '发布中'
  if (task.after) {
    const interactions = db.operations.interactions.filter(item => item.replicationId === task.id)
    if (rows.some(row => trustedPublicTask(db, row) && !interactions.some(item => item.workId === row.workId))) return '互动待处理'
    if (interactions.some(item => interactionState(item) !== '已完成')) return '互动中'
  }
  return rows.every(row => trustedPublicTask(db, row)) ? '已完成' : '部分完成'
}

export function syncReplicationInteractions(db) {
  ensureWorkNumbers(db)
  for (const task of db.operations.replications) {
    if (!task.batchId) continue
    for (const row of db.tasks.filter(row => row.batchId === task.batchId && trustedPublicTask(db, row))) {
      if (!task.after || db.operations.interactions.some(item => item.replicationId === task.id && item.workId === row.workId)) continue
      const accountIds = task.after.accountIds.filter(id => id !== row.accountId && db.accounts.some(a => a.id === id && a.enabled && a.ownerId === task.ownerId && a.platform === row.platform))
      const work = { id: row.workId, title: taskTitle(row), platform: row.platform }
      if (!accountIds.length) continue
      const config = { ...task.after, accountIds }
      const interaction = createInteraction(db, work, config, task.ownerId, '爆款复刻', task.id)
      db.operations.interactions.unshift(interaction)
    }
  }
}

export function statusTone(status) {
  if (['成功', '已完成', '已发布'].includes(status)) return 'success'
  if (status === '失败') return 'danger'
  if (['待核对', '需处理', '已暂停', '部分完成'].includes(status) || status?.endsWith('待处理')) return 'warning'
  if (status?.endsWith('中')) return 'info'
  return 'neutral'
}
