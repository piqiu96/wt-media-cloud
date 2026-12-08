import { createApiClient } from '../../shared/api/http.js'

export function createTemplateClient({ base = '/api/v1', fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ base, fetchImpl: fetch })
  return {
    list: (params) => api.get('/comment-template', params),
    create: (input) => api.post('/comment-template', input),
    update: (id, input) => api.put(`/comment-template/${id}`, input),
    delete: (id, revision) => api.delete(`/comment-template/${id}?${new URLSearchParams({ revision })}`),
    copyToPersonal: (id) => api.post(`/comment-template/${id}/copy-to-personal`, {}),
  }
}
