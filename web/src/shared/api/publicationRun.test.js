import { expect, it, vi } from "vitest";
import { prepareManualPublication } from "./publicationRun.js";

const task = {
  id: "9007199254740993",
  current_attempt_id: "9007199254740995",
  revision: "7",
};

it("prepares an exact task without requiring an earlier attempt", async () => {
  const invoke = vi.fn().mockResolvedValue({ attempt_id: "21" });
  const request = { task: { ...task, current_attempt_id: null }, userId: "9", tauri: true, invokeImpl: invoke };
  await expect(prepareManualPublication({ ...request, tauri: false })).rejects.toThrow("安装版");
  await expect(prepareManualPublication({ ...request, task: { ...task, revision: "0" } })).rejects.toThrow("任务");
  expect(invoke).not.toHaveBeenCalled();
  await prepareManualPublication(request);
  expect(invoke).toHaveBeenCalledExactlyOnceWith("local_publication_manual", {
    args: { user_id: "9", publication_id: task.id, expected_revision: "7" },
  });
});
