import { createSSRApp } from "vue";
import { renderToString } from "vue/server-renderer";
import { expect, it, vi } from "vitest";
import Dialog from "./PublishingRecoveryDialog.vue";
async function mount(
  task = {
    id: "1",
    current_attempt_id: "7",
    revision: "2",
    status: "uncertain",
    platform_account_uid: "6572476037",
  }, extra = {},
) {
  let state;
  const emit = vi.fn();
  await renderToString(
    createSSRApp({
      setup() {
        state = Dialog.setup(
          { visible: true, task, busy: false, error: "", ...extra },
          { emit, expose: () => {} },
        );
        return () => null;
      },
    }),
  );
  return { state, emit };
}
it("saves a public work with just its link and time", async () => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-11-20T10:12:53Z"));
  try {
    const { state, emit } = await mount();
    expect(state.conclusion.value).toBe("published");
    expect(state.publishedTime.value).toBe("2026-11-20T18:12:53");
    state.submit();
    expect(emit).not.toHaveBeenCalled();
    state.workUrl.value = "https://www.bilibili.com/video/BV135WM6uE4A?share=1";
    state.submit();
    expect(emit).toHaveBeenCalledWith("submit", {
      attempt_id: "7", expected_revision: "2", conclusion: "published",
      work_url: state.workUrl.value, published_at: "2026-11-20T10:12:53.000Z",
      evidence: { platform_uid: "6572476037" },
    });
  } finally {
    vi.useRealTimers();
  }
});

it.each([
  ["1234567890123456789", { platform_submission_id: "1234567890123456789" }],
  ["https://baijiahao.baidu.com/builder/preview/s?id=123", { target_url: "https://baijiahao.baidu.com/builder/preview/s?id=123" }],
])("saves either kind of review input: %s", async (value, expected) => {
  const { state, emit } = await mount();
  state.conclusion.value = "reviewing";
  state.receipt.value = value;
  state.submit();
  expect(emit).toHaveBeenCalledWith("submit", expect.objectContaining(expected));
});

it("allows failure without notes or confirmation and omits uncertain from the choices", async () => {
  const { state, emit } = await mount();
  expect(state.conclusions.value.map(item => item.value)).toEqual(["published", "reviewing", "failed"]);
  state.conclusion.value = "failed";
  state.submit();
  expect(emit).toHaveBeenCalledWith("submit", expect.objectContaining({
    conclusion: "failed", evidence: { platform_uid: "6572476037" },
  }));
});

it("uses an existing receipt and restricts management to supplementing a public result", async () => {
  const task = { id: "1", current_attempt_id: "7", revision: "3", status: "reviewing", platform_account_uid: "9", platform_submission_id: "123" };
  const owner = await mount(task);
  expect(owner.state.receipt.value).toBe("123");
  owner.state.conclusion.value = "reviewing";
  owner.state.receipt.value = "999";
  owner.state.submit();
  expect(owner.emit).toHaveBeenCalledWith("submit", expect.objectContaining({ platform_submission_id: "123" }));
  const manager = await mount(task, { management: true });
  expect(manager.state.conclusions.value.map(item => item.value)).toEqual(["published"]);
  manager.state.conclusion.value = "failed";
  manager.state.submit();
  expect(manager.emit).not.toHaveBeenCalled();
});
