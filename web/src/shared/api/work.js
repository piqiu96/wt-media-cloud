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
    refreshSelectedMetrics: (workIds) => api.post("/work/metrics/refresh", { work_ids: workIds }),
    setTags: (id, tags) => api.put(`/work/${id}/tags`, { tags }),
    metricSnapshots: (id) => api.get(`/work/${id}/metric-snapshots`),
    summary: (params) => api.get("/work/summary", params),
  };
}
