import {downloadBadge} from '../transfer/downloadStatus.js'
import { downloadedFileName } from '../transfer/downloadFacts.js'

export function outputTitle(output) { return String(output?.name || '').trim() || '—' }
export function canQueueOutputDownload(state) { return ['not_downloaded', 'failed'].includes(state?.key) }
export function canDownloadOutput(output, state) { return output?.actions?.download === true && canQueueOutputDownload(state) }
export function outputDownloadState(tasks, outputId, fileFact, desktop, downloadStatus) {
  const ownTasks = (Array.isArray(tasks) ? tasks : []).filter((task) => task.asset_type === 'composite_output' && Number(task.asset_id) === Number(outputId) && task.execution_scope === 'local_agent' && task.purpose === 'user_download')
  const latest = ownTasks[0], fileName = downloadedFileName(ownTasks, outputId), presence = fileName ? fileFact?.presence : null
  if (desktop && (presence === 'present_current' || presence === 'present_elsewhere')) return { key: 'downloaded', label: '已下载', tone: 'success', fileName, localFile: fileFact }
  if (latest?.status === 'pending' || latest?.status === 'running') return { key: 'downloading', task:latest, label: '下载中', tone: 'info', fileName: null, localFile: null }
  if (!desktop && latest?.status === 'success') return { ...downloadBadge('downloaded'), fileName, localFile: null }
  if (latest?.status === 'failed') return { key: 'failed', label: '下载失败', tone: 'danger', reason: latest.error_message || '', fileName: null, localFile: null }
  return { ...downloadBadge(latest ? 'not_downloaded' : downloadStatus, presence), fileName:null, localFile:null }
}

export const publicationLabel = status => ({ unarranged: '未安排', arranged: '已安排', published: '已发布' })[status] || '—'
