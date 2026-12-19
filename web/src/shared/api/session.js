import { createApiClient, setSessionToken } from './http.js'
import { resetPublicationDraftSession } from './publicationDraft.js'

export function createSessionClient({ base = '/api/v1', fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ base, fetchImpl: fetch })
  return {
    async login(username, password, options = {}) {
      const data = await api.post('/auth/login', {
        username,
        password,
        replace_existing: !!options.replaceExisting,
        ...(options.replaceSessionId ? { replace_session_id: options.replaceSessionId } : {}),
      })
      // Packaged Desktop login returns { user, token }; store the token for the
      // X-Session-Token header. Cloud Web returns the user directly (cookie auth).
      if (data && data.token) {
        setSessionToken(data.token)
        return data.user
      }
      return data
    },
    async me() {
      return api.get('/auth/me')
    },
    async updateProfile(nickname, avatarId) {
      return api.patch('/auth/me', { nickname, avatar_id: avatarId })
    },
    async logout(userId) {
      try {
        return await api.post('/auth/logout')
      } finally {
        setSessionToken('')
        await resetPublicationDraftSession({ userId })
      }
    },
  }
}
