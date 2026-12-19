import { cloudResourceURL, createApiClient } from './http.js'

const VIDEO_RESOURCE_RE = /^\/api\/v1\/file-resources\/[a-f0-9]{64}$/

function validHttpsURL(raw) {
  if (typeof raw !== 'string' || !raw) return ''
  let url
  try { url = new URL(raw) } catch { return '' }
  if (url.protocol !== 'https:' || !url.hostname || url.username || url.password || url.search || url.hash) return ''
  return url.href
}

function resourceTarget(file) {
  const path = file?.resource_path
  const direct = validHttpsURL(path)
  if (direct) return { kind: 'direct', value: direct }
  if (typeof path === 'string' && VIDEO_RESOURCE_RE.test(path)) {
    return { kind: 'cloud', value: path }
  }
  const fallbackPublic = validHttpsURL(file?.public_url)
  if (fallbackPublic) return { kind: 'direct', value: fallbackPublic }
  throw new Error('文件链接无效')
}

export function createFilesClient({ base = '/api/v1', fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ base, fetchImpl: fetch })
  return {
    list(params) { return api.get('/files', params) },
    get(id) { return api.get(`/files/${id}`) },
    savePublicationCrop(draftKey, slot, blob) {
      const body = new FormData()
      body.set('draft_key', draftKey)
      body.set('slot', slot)
      body.set('file', blob, 'publication-cover.jpeg')
      return api.post('/files/publication-cover-crop', body)
    },
    listTeams() { return api.get('/operation-teams') },
    listVideos(params) { return api.get('/video-library', params) },
    uploadVideo(name, file, teamId) {
      const body = new FormData()
      body.set('name', name)
      body.set('file', file)
      if (teamId) body.set('team_id', String(teamId))
      return api.post('/video-library', body)
    },
    deleteVideo(fileId) { return api.delete(`/video-library/${fileId}`) },
    upload(name, file) {
      const body = new FormData()
      body.set('name', name)
      body.set('file', file)
      return api.post('/files', body)
    },
    rename(id, name) { return api.patch(`/files/${id}`, { name }) },
    usage(id) { return api.get(`/files/${id}/usage`) },
    delete(id) { return api.delete(`/files/${id}`) },
    publicURL(file) {
      const href = validHttpsURL(file?.public_url)
      if (!href) throw new Error('文件链接无效')
      return href
    },
    async readImage(file, { signal } = {}) {
      const target = resourceTarget(file)
      if (target.kind !== 'direct') throw new Error('图片链接无效')
      // Simple CORS GET with zero custom headers avoids triggering OPTIONS preflight on OSS Nginx.
      const options = {
        method: 'GET',
        mode: 'cors',
        credentials: 'omit',
        signal,
      }
      let response
      try {
        response = await fetch(target.value, options)
      } catch (error) {
        if (!(error instanceof TypeError) || signal?.aborted) throw error
        response = await fetch(target.value, { ...options, cache: 'reload' })
      }
      if (!response.ok) throw new Error(`图片读取失败（${response.status}）`)
      return response.arrayBuffer()
    },
    resourceURL(file) {
      const target = resourceTarget(file)
      return target.kind === 'direct' ? target.value : cloudResourceURL(target.value, base)
    },
  }
}
