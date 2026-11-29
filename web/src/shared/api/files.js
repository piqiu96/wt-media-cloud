import { cloudResourceURL, createApiClient } from './http.js'

function resourcePath(file) {
  const path = file?.resource_path
  const legacy = /^\/api\/v1\/file-resources\/[a-f0-9]{64}$/
  const protectedCover = /^\/api\/v1\/file-access\/[1-9]\d*\/[1-9]\d*\/[a-f0-9]{64}$/
  if (!legacy.test(path) && !protectedCover.test(path)) throw new Error('文件链接无效')
  return path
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
    listVideos(params) { return api.get('/video-library', params) },
    registerVideo(fileId) { return api.post('/video-library', { file_id: Number(fileId) }) },
    unregisterVideo(fileId) { return api.delete(`/video-library/${fileId}`) },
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
      let url
      try { url = new URL(file.public_url) } catch { throw new Error('文件链接无效') }
      if (url.protocol !== 'https:' || !url.hostname || url.username || url.password || url.search || url.hash) throw new Error('文件链接无效')
      return url.href
    },
    readThumbnail(id, { asset = false, signal } = {}) {
      const key = String(id)
      if (!/^[1-9]\d*$/.test(key)) throw new Error('无效的缩略图 ID')
      return api.getBinary(`/${asset ? 'image-asset' : 'files'}/${key}/thumbnail`, { signal })
    },
    readImage(file, options) {
      return api.getBinary(`${resourcePath(file).slice('/api/v1'.length)}/image`, options)
    },
    resourceURL(file) {
      return cloudResourceURL(resourcePath(file), base)
    },
  }
}
