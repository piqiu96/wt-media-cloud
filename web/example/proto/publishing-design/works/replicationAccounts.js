import { accountAvailability } from '../accountAvailability.js'
import { profileOf, uidOf } from '../batchExecutionSettings.js'

export function replicationAccounts(db, { ownerId, platform, category, referenceAccountId }) {
  const reference = db.accounts.find(account => account.id === referenceAccountId)
  return db.accounts.filter(account => account.ownerId === ownerId && profileOf(account) &&
    account.id !== referenceAccountId && (!reference || uidOf(account) !== uidOf(reference)) &&
    !accountAvailability(db, account, platform, category).reason)
}

export function validateReplicationAccounts(db, scope, ids, quantity) {
  if (!Array.isArray(ids) || ids.length !== quantity) throw Error(`请选择 ${quantity} 个不同的发布账号，每条成片分配一个。`)
  const eligible = new Map(replicationAccounts(db, scope).map(account => [account.id, account]))
  const accounts = ids.map(id => eligible.get(id))
  if (accounts.some(account => !account)) throw Error('请选择当前可用的本人同平台、同类目账号。参考作品的原发布账号不参与本次复刻发布。')
  if (new Set(accounts.map(uidOf)).size !== quantity) throw Error('同一个平台账号在一次复刻中只能发布一条成片。')
}
