import { createApiClient } from "./http.js";
export function createWorkClient({
  base = "/api/v1",
  fetch = globalThis.fetch,
} = {}) {
  const api = createApiClient({ base, fetchImpl: fetch });
  return {
    list: (params) => api.get("/work", params),
    get: (id) => api.get(`/work/${id}`),
    readThumbnail: (id, { signal } = {}) => api.getBinary(`/work/${id}/thumbnail`, { signal }),
    refreshMetrics: (id) => api.post(`/work/${id}/metrics/refresh`, {}),
    summary: (params) => api.get("/work/summary", params),
  };
}
