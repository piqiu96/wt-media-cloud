import { createRenderer, nextTick, ssrContextKey } from "vue";
import { beforeEach, afterEach, it, expect, vi } from "vitest";
const mocks = vi.hoisted(() => ({
  work: { list: vi.fn(), get: vi.fn(), summary: vi.fn(), metricSnapshots: vi.fn(), refreshSelectedMetrics: vi.fn(), setTags: vi.fn() },
  router: { push: vi.fn(), replace: vi.fn() },
  toast: { success: vi.fn(), info: vi.fn() },
  query: {},
}));
vi.mock("../../../shared/api/work.js", () => ({
  createWorkClient: () => mocks.work,
}));
vi.mock("../../../shared/ui/feedback/index.js", () => ({
  feedback: { toast: mocks.toast },
}));
vi.mock("vue-router", () => ({
  useRoute: () => ({ query: mocks.query }),
  useRouter: () => mocks.router,
}));
vi.mock("../../../shared/api/compose.js", () => ({
  createComposeClient: () => ({ listCategories: async () => [] }),
}));
vi.mock("../../../shared/api/mediaAccounts.js", () => ({
  createMediaAccountClient: () => ({ listPage: async () => ({ items: [] }) }),
}));
import WorkPage from "./WorkPage.vue";
let state, app;
const renderer = createRenderer({
  createComment: () => ({}),
  insert: () => {},
  remove: () => {},
  parentNode: () => null,
  nextSibling: () => null,
});
beforeEach(async () => {
  vi.clearAllMocks();
  mocks.work.metricSnapshots.mockResolvedValue({ items: [] });
  mocks.work.summary.mockResolvedValue({ all: 1, today: 1 });
  mocks.work.list.mockResolvedValue({ items: [], total: 0 });
  app = renderer.createApp({
    setup(p, c) {
      state = WorkPage.setup(p, c);
      return () => null;
    },
  });
  app.provide(ssrContextKey, {});
  app.mount({});
  await nextTick();
  await nextTick();
});
afterEach(() => app.unmount());
it("keeps the latest detail when an older request arrives late", async () => {
  let finish;
  mocks.work.get
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    )
    .mockResolvedValueOnce({ id: "2", title: "当前作品" });
  const old = state.openDetail({ id: "1" });
  await state.openDetail({ id: "2" });
  finish({ id: "1", title: "旧作品" });
  await old;
  expect(state.detail.value.id).toBe("2");
});
it("returning to list prevents a delayed detail from opening itself", async () => {
  let finish;
  mocks.work.get.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const pending = state.openDetail({ id: "1" });
  state.back();
  finish({ id: "1" });
  await pending;
  expect(state.detail.value).toBe(null);
});
it("queries the actual publication dates without requesting a summary", async () => {
  state.filters.value = {
    search: "三角洲",
    platform: "baidu",
    category_id: "1",
    media_account_id: "9",
    published_range: ["2026-11-20", "2026-11-20"],
  };
  await state.query();
  expect(mocks.work.list).toHaveBeenCalledWith(
    expect.objectContaining({
      published_from: "2026-11-19T16:00:00.000Z",
      published_before: "2026-11-20T16:00:00.000Z",
      media_account_id: "9",
      search: "三角洲",
    }),
  );
  expect(mocks.work.summary).not.toHaveBeenCalled();
});
it("opens the exact source task without changing the work record", () => {
  state.sourceTask({ publication_id: "9007199254740993" });
  expect(mocks.router.push).toHaveBeenCalledWith({
    path: "/publish",
    query: { publication_id: "9007199254740993" },
  });
  expect(mocks.work.get).not.toHaveBeenCalled();
});

it("retries the exact failed detail and clears a failed deep link on return", async () => {
  mocks.work.get
    .mockRejectedValueOnce(new Error("暂时无法读取指定作品"))
    .mockResolvedValueOnce({ id: "123" });
  await state.openDetail({ id: "123" });
  expect(state.detail.value).toBe(null);
  await state.retryDetail();
  expect(mocks.work.get.mock.calls).toEqual([["123"], ["123"]]);
  expect(state.detail.value.id).toBe("123");
  mocks.query.work_id = "123";
  state.back();
  expect(mocks.router.replace).toHaveBeenCalledWith({
    path: "/work",
    query: {},
  });
  delete mocks.query.work_id;
});
it("restores the list scroll position after returning from a shorter detail", async () => {
  const host = { scrollTop: 720 };
  state.pageRoot.value = { closest: () => host };
  mocks.work.get.mockResolvedValue({ id: "1" });
  await state.openDetail({ id: "1" });
  await nextTick();
  await nextTick();
  expect(host.scrollTop).toBe(0);
  state.back();
  await nextTick();
  await nextTick();
  expect(host.scrollTop).toBe(720);
});

it("distinguishes real zero, missing counters and unsupported platforms", () => {
  expect(
    state.metricValue({ platform: "bilibili", metrics: { view: 0 } }, "view"),
  ).toBe("0");
  expect(state.metricValue({ platform: "bilibili" }, "view")).toBe("—");
  expect(
    state.metricValue({ platform: "baidu", metrics: { view: 5 } }, "view"),
  ).toBe("5");
  expect(
    state.metricValue({ platform: "xiaohongshu", metrics: { view: 5 } }, "view"),
  ).toBe("—");
  expect(
    state.metricStatus({
      platform: "bilibili",
      metrics: { status: "failed", last_error: "identity_mismatch" },
    }),
  ).toContain("不匹配");
  expect(state.metricStatus({
    platform: "baidu",
    metrics: { status: "failed", last_error: "work_provenance_unavailable" },
  })).toBe("缺少原投稿记录，无法自动采集");
});
it("queues refresh without discarding counters and reports Cloud failure", async () => {
  const old = {
    view: 7,
    collected_at: "2026-11-27T00:00:00Z",
    status: "ready",
  };
  const row = { id: "16", platform: "bilibili", metrics: old };
  state.rows.value = [row];
  state.detail.value = row;
  mocks.work.refreshMetrics = vi
    .fn()
    .mockResolvedValue({ ...old, status: "queued" });
  await state.refreshMetrics(row);
  expect(state.rows.value[0].metrics.view).toBe(7);
  expect(state.detail.value.metrics.status).toBe("queued");
  expect(mocks.toast.info).toHaveBeenCalledWith("作品指标已更新");
  expect(mocks.toast.success).not.toHaveBeenCalled();
  mocks.work.refreshMetrics.mockRejectedValue(new Error("暂时无法更新"));
  await state.refreshMetrics(row);
  expect(state.detail.value.metrics.view).toBe(7);
  expect(state.error.value).toBe("暂时无法更新");
  expect(state.refreshing.value).toEqual([]);
});
it("polls the current work while rejecting a delayed previous detail", async () => {
  let finish;
  state.detail.value = { id: "16", platform: "bilibili" };
  mocks.work.get.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const pending = state.pollMetrics();
  state.back();
  finish({ id: "16", metrics: { view: 7 } });
  await pending;
  expect(state.detail.value).toBe(null);
});

it("preserves detail scroll when automatic or manual metrics refresh replaces the same work", async () => {
  const host = { scrollTop: 720 };
  state.pageRoot.value = { closest: () => host };
  state.detail.value = { id: "16", platform: "bilibili" };
  await nextTick();
  await nextTick();
  host.scrollTop = 360;
  mocks.work.get.mockResolvedValue({
    id: "16",
    platform: "bilibili",
    metrics: { view: 7 },
  });
  await state.pollMetrics();
  await nextTick();
  await nextTick();
  expect(host.scrollTop).toBe(360);
  mocks.work.refreshMetrics = vi
    .fn()
    .mockResolvedValue({ status: "queued", view: 7 });
  await state.refreshMetrics(state.detail.value);
  await nextTick();
  await nextTick();
  expect(host.scrollTop).toBe(360);
});

it("returns the latest detail counters and refresh status to the cached list", () => {
  state.rows.value = [
    { id: "16", platform: "bilibili", metrics: { view: 7, status: "queued" } },
  ];
  state.detail.value = {
    id: "16",
    platform: "bilibili",
    metrics: { view: 8, status: "ready" },
  };
  state.back();
  expect(state.rows.value[0].metrics).toEqual({ view: 8, status: "ready" });
});


it("queries independent work status, tags and metric sort", async () => {
  state.filters.value.work_status = "suspected_abnormal";
  state.filters.value.tag = "watch";
  state.filters.value.sort_by = "delta_view_24h";
  await state.query();
  expect(mocks.work.list).toHaveBeenLastCalledWith(expect.objectContaining({
    work_status: "suspected_abnormal", tag: "watch", sort_by: "delta_view_24h",
  }));
});

it("refreshes selected work IDs in a single request and retains selection on failure", async () => {
  state.selectedRows.value = ["1", "9007199254740993"];
  mocks.work.refreshSelectedMetrics.mockRejectedValueOnce(new Error("暂时无法更新"));
  await state.refreshSelection();
  expect(state.selectedRows.value).toEqual(["1", "9007199254740993"]);
  expect(state.error.value).toBe("暂时无法更新");
  mocks.work.refreshSelectedMetrics.mockResolvedValueOnce({ queued_work_ids: ["1", "9007199254740993"], skipped_work_ids: [] });
  await state.refreshSelection();
  expect(mocks.work.refreshSelectedMetrics).toHaveBeenLastCalledWith(["1", "9007199254740993"]);
  expect(mocks.toast.info).toHaveBeenCalledWith("任务已提交");
  expect(mocks.toast.success).not.toHaveBeenCalled();
  expect(state.selectedRows.value).toEqual([]);
});

it("reports skipped work separately from queued refreshes", async () => {
  state.selectedRows.value = ["1", "2"];
  mocks.work.refreshSelectedMetrics.mockResolvedValueOnce({ queued_work_ids: ["1"], skipped_work_ids: ["2"] });
  await state.refreshSelection();
  expect(mocks.toast.info).toHaveBeenLastCalledWith("已提交 1 条，跳过 1 条");
  state.selectedRows.value = ["2"];
  mocks.work.refreshSelectedMetrics.mockResolvedValueOnce({ queued_work_ids: [], skipped_work_ids: ["2"] });
  await state.refreshSelection();
  expect(mocks.toast.info).toHaveBeenLastCalledWith("未提交刷新，已跳过 1 条");
});

it("loads trends for the current work without displaying a previous response", async () => {
  let finish;
  mocks.work.get.mockImplementation(async (id) => ({ id, platform: "baidu" }));
  mocks.work.metricSnapshots.mockImplementationOnce(() => new Promise((resolve) => { finish = resolve; }));
  const trend = { collected_at: "2026-12-08T00:00:00Z", delta_view_1h: 7 };
  mocks.work.metricSnapshots.mockResolvedValueOnce({ items: [trend] });
  const previous = state.openDetail({ id: "1" });
  await nextTick();
  await state.openDetail({ id: "2" });
  finish({ items: [{ delta_view_1h: 99 }] });
  await previous;
  expect(state.metricSnapshots.value).toEqual([trend]);
});


it("edits the tags of the displayed work and preserves inputs when saving fails", async () => {
  state.detail.value = { id: "19", tags: [{ tag: "high_potential", source: "auto" }] };
  state.editTags();
  expect(state.tagInput.value).toEqual(["high_potential"]);
  state.tagInput.value = ["watch"];
  mocks.work.setTags.mockRejectedValueOnce(new Error("暂时无法保存标签"));
  await state.saveTags();
  expect(state.tagsVisible.value).toBe(true);
  expect(state.tagInput.value).toEqual(["watch"]);
  expect(state.tagError.value).toBe("暂时无法保存标签");
  mocks.work.setTags.mockResolvedValueOnce({ id: "19", tags: [{ tag: "watch", source: "manual" }] });
  await state.saveTags();
  expect(mocks.work.setTags).toHaveBeenLastCalledWith("19", ["watch"]);
  expect(state.tagsOf(state.detail.value)).toEqual(["重点关注"]);
  expect(state.tagsVisible.value).toBe(false);
});

it('limits both interaction entries to the work owner on a supported available work', () => {
  const work = { id: '9007199254740993', operator_id: '7', platform: 'bilibili', work_status: 'normal' };
  state.interactionActor.value = { id: 7, role: 'operator' };
  state.openInteraction(work);
  expect(state.interactionWork.value).toEqual(work);
  state.interactionWork.value = null;
  state.openInteraction({ ...work, operator_id: '8' });
  state.openInteraction({ ...work, work_status: 'unavailable' });
  state.openInteraction({ ...work, platform: 'xiaohongshu' });
  expect(state.interactionWork.value).toBe(null);
  state.interactionActor.value = { id: 7, role: 'admin' };
  state.openInteraction(work);
  expect(state.interactionWork.value).toBe(null);
});

it('only offers comment preview when the supported work has comment data', () => {
  const work = { platform: 'baidu' };
  expect(state.hasCommentPreview(work)).toBe(false);
  expect(state.hasCommentPreview({ ...work, comment_count: 0, unread_comment_count: 0 })).toBe(false);
  expect(state.hasCommentPreview({ ...work, comment_count: 5, unread_comment_count: 0 })).toBe(true);
  expect(state.hasCommentPreview({ ...work, has_pinned_comment: true })).toBe(true);
  expect(state.hasCommentPreview({ platform: 'xhs', comment_count: 5 })).toBe(false);
});

it('returns to the filtered list page when the interaction save guide closes', async () => {
  const work = { id: '9007199254740993', operator_id: '7', platform: 'baidu' };
  state.interactionActor.value = { id: '7', role: 'operator' };
  state.filters.value.search = '原筛选';
  await state.query();
  state.page.value = 2;
  state.pageSize.value = 20;
  state.detail.value = work;
  state.openInteraction(work);
  mocks.work.list.mockResolvedValueOnce({ items: [{ ...work, comment_count: 1 }], total: 25 });
  await state.onInteractionSaved();
  expect(mocks.work.list).toHaveBeenLastCalledWith(expect.objectContaining({
    search: '原筛选', page: 2, page_size: 20,
  }));
  expect(state.rows.value[0].comment_count).toBe(1);
  expect(state.detail.value).toBe(null);
  expect(state.interactionWork.value).toBe(null);
  expect(mocks.router.push).not.toHaveBeenCalled();
});

it('opens comment management filtered to the exact work and closes the preview', () => {
  state.commentPreviewWork.value = { id: '9007199254740993' };
  state.openCommentManagement();
  expect(mocks.router.push).toHaveBeenCalledWith({ path: '/comments', query: { work_id: '9007199254740993' } });
  expect(state.commentPreviewWork.value).toBe(null);
});
