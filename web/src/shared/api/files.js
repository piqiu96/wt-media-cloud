import { cloudResourceURL, createApiClient } from './http.js'

function resourcePath(file) {
  const path = file?.resource_path
  if (!/^\/api\/v1\/file-resources\/[a-f0-9]{64}$/.test(path)) throw new Error('文件链接无效')
  return path
}

export function createFilesClient({ base = '/api/v1', fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ base, fetchImpl: fetch })
  return {
    list(params) { return api.get('/files', params) },
    upload(name, file) {
      const body = new FormData()
      body.set('name', name)
      body.set('file', file)
      return api.post('/files', body)
    },
    rename(id, name) { return api.patch(`/files/${id}`, { name }) },
    delete(id) { return api.delete(`/files/${id}`) },
    publicURL(file) {
      let url
      try { url = new URL(file.public_url) } catch { throw new Error('文件链接无效') }
      if (url.protocol !== 'https:' || !url.hostname || url.username || url.password || url.search || url.hash) throw new Error('文件链接无效')
      return url.href
    },
    readImage(file, options) {
      return api.getBinary(`${resourcePath(file).slice('/api/v1'.length)}/image`, options)
    },
    resourceURL(file) {
      return cloudResourceURL(resourcePath(file), base)
    },
  }
}
