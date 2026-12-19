import { beforeEach, expect, it, vi } from "vitest";
import {
  createPublicationDraftClient,
  resetPublicationDraftSession,
} from "./publicationDraft.js";

beforeEach(async () => {
  await resetPublicationDraftSession({ tauri: false });
});
it("isolates Web input by user without invoking Desktop", async () => {
  const invokeImpl = vi.fn();
  const first = createPublicationDraftClient({
    userId: "9",
    tauri: false,
    invokeImpl,
  });
  await first.get();
  first.remember({ description: "人工稿" });
  expect(
    (await createPublicationDraftClient({ userId: "9", tauri: false }).get())
      .payload.description,
  ).toBe("人工稿");
  expect(
    (await createPublicationDraftClient({ userId: "10", tauri: false }).get())
      .payload,
  ).toBeNull();
  await resetPublicationDraftSession({ tauri: false });
  expect(
    (await createPublicationDraftClient({ userId: "9", tauri: false }).get())
      .payload,
  ).toBeNull();
  expect(invokeImpl).not.toHaveBeenCalled();
});
it("explicitly saves Desktop input using its revision and clears only after confirmed success", async () => {
  const invokeImpl = vi
    .fn()
    .mockResolvedValueOnce({
      payload: null,
      revision: "4",
      saved_at: null,
      schema_version: 1,
    })
    .mockResolvedValueOnce({
      payload: { description: "人工稿" },
      revision: "5",
      saved_at: "now",
      schema_version: 1,
    })
    .mockResolvedValueOnce({
      payload: null,
      revision: "6",
      saved_at: "later",
      schema_version: 1,
    });
  const client = createPublicationDraftClient({
    userId: "9",
    tauri: true,
    invokeImpl,
  });
  await client.get();
  client.remember({ description: "人工稿" });
  expect(invokeImpl).toHaveBeenCalledTimes(1);
  await client.save({ description: "人工稿" });
  expect(invokeImpl).toHaveBeenNthCalledWith(
    2,
    "local_publication_draft_save",
    {
      args: {
        user_id: "9",
        expected_revision: "4",
        payload: { description: "人工稿" },
      },
    },
  );
  await client.clear();
  expect(invokeImpl).toHaveBeenNthCalledWith(
    3,
    "local_publication_draft_clear",
    { args: { user_id: "9", expected_revision: "5" } },
  );
});
it("preserves current input after a conflict and never resends with a guessed revision", async () => {
  const invokeImpl = vi
    .fn()
    .mockResolvedValueOnce({ payload: null, revision: "1", schema_version: 1 })
    .mockRejectedValueOnce({ code: "draft_revision_conflict" });
  const client = createPublicationDraftClient({
    userId: "9",
    tauri: true,
    invokeImpl,
  });
  await client.get();
  await expect(client.save({ description: "保留我" })).rejects.toMatchObject({
    code: "draft_revision_conflict",
  });
  expect((await client.get()).payload.description).toBe("保留我");
  expect(invokeImpl).toHaveBeenCalledTimes(2);
});
it("rejects a previous session response after logout", async () => {
  let finish;
  const invokeImpl = vi.fn(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const client = createPublicationDraftClient({
    userId: "9",
    tauri: true,
    invokeImpl,
  });
  const pending = client.get();
  await resetPublicationDraftSession({ tauri: false });
  finish({
    payload: { description: "旧账号" },
    revision: "1",
    schema_version: 1,
  });
  await expect(pending).rejects.toMatchObject({
    code: "draft_identity_required",
  });
});

it("isolates batch input from task input and clears only its own module", async () => {
  const task = createPublicationDraftClient({ userId: "9", tauri: false });
  const batch = createPublicationDraftClient({
    userId: "9",
    draftType: "batch",
    tauri: false,
  });
  await task.get();
  await batch.get();
  task.remember({ description: "独立任务" });
  batch.remember({ request_key: "original-batch", config: { candidates: [] } });
  expect((await task.get()).payload).toEqual({ description: "独立任务" });
  expect((await batch.get()).payload.request_key).toBe("original-batch");
  await batch.clear();
  expect((await task.get()).payload.description).toBe("独立任务");
  const plan = createPublicationDraftClient({
    userId: "9",
    draftType: "plan",
    tauri: false,
  });
  await plan.get();
  plan.remember({ name: "计划输入" });
  await batch.clear();
  expect((await plan.get()).payload).toEqual({ name: "计划输入" });
});

it("passes batch type through the controlled native bridge", async () => {
  const invokeImpl = vi.fn(async () => ({
    payload: null,
    revision: "0",
    schema_version: 1,
  }));
  const batch = createPublicationDraftClient({
    userId: "9",
    draftType: "batch",
    tauri: true,
    invokeImpl,
  });
  await batch.get();
  expect(invokeImpl).toHaveBeenCalledWith("local_publication_draft_get", {
    args: { user_id: "9", draft_type: "batch" },
  });
});

it("keeps plan input on native recovery dismiss and uses the read revision on explicit restart", async () => {
  const { readPlanDraftChoice } =
    await import("../../modules/publication/planPreparation.js");
  let revision = "5";
  const payload = {
    form: { name: "原计划" },
    pending: { request_key: "original-create" },
  };
  const invokeImpl = vi.fn(async (command, { args }) => {
    expect(args.draft_type).toBe("plan");
    if (command === "local_publication_draft_get")
      return { payload, revision: "5", schema_version: 1 };
    expect(args.expected_revision).toBe("5");
    if (revision !== "5") throw { code: "draft_revision_conflict" };
    return { payload: null, revision: "6", schema_version: 1 };
  });
  const client = createPublicationDraftClient({
    userId: "9",
    draftType: "plan",
    tauri: true,
    invokeImpl,
  });
  expect(await readPlanDraftChoice(client, async () => null)).toBe(null);
  expect(
    invokeImpl.mock.calls.every(
      ([command]) => command === "local_publication_draft_get",
    ),
  ).toBe(true);
  expect((await client.get()).payload.pending.request_key).toBe(
    "original-create",
  );
  revision = "6";
  await expect(
    readPlanDraftChoice(client, async () => "restart"),
  ).rejects.toMatchObject({ code: "draft_revision_conflict" });
  expect((await client.get()).payload).toEqual(payload);
  revision = "5";
  expect(
    (await readPlanDraftChoice(client, async () => "restart")).payload,
  ).toBe(null);
});

it("persists coordinates, falls back on quota errors and clears only this user", async () => {
  const data = new Map();
  const storage = { getItem: key => data.get(key), setItem: (key, value) => data.set(key, value), removeItem: key => data.delete(key) };
  vi.stubGlobal("localStorage", storage);
  try {
    const client = createPublicationDraftClient({ userId: "8", tauri: false });
    const key = "wt_pub_draft:8:task";
    data.set("wt_pub_draft:9:task", "other");
    await client.get();
    const payload = { cover_crop: { source_file_id: "4", x: 0, y: 1 } };
    await client.save(payload);
    expect(JSON.parse(data.get(key))).toMatchObject({ revision: "1", schema_version: 1, payload });
    storage.setItem = () => { throw new DOMException("full", "QuotaExceededError"); };
    await client.save({ title: "new" });
    expect((await client.get({ reload: true })).payload.title).toBe("new");
    expect(client.persistent).toBe(false);
    await resetPublicationDraftSession({ tauri: false });
    expect(data.has(key)).toBe(false);
    expect(data.get("wt_pub_draft:9:task")).toBe("other");
  } finally { vi.unstubAllGlobals(); }
});
