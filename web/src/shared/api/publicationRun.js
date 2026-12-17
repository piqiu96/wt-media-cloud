import { invoke } from "@tauri-apps/api/core";
export const nativePublicationDesktop = () =>
  typeof window !== "undefined" && !!window.__TAURI_INTERNALS__;
function validPublicationId(value) {
  return typeof value === "string" && /^[1-9][0-9]*$/.test(value) &&
    BigInt(value) <= 18446744073709551615n;
}

export async function prepareManualPublication({
  task,
  userId,
  tauri = nativePublicationDesktop(),
  invokeImpl = invoke,
}) {
  if (!tauri) throw new Error("请在桌面安装版中手动发布");
  if (![userId, task?.id, task?.revision].every(validPublicationId)) {
    throw new Error("任务或登录身份已变化，请刷新后重试");
  }
  return invokeImpl("local_publication_manual", {
    args: { user_id: userId, publication_id: task.id, expected_revision: task.revision },
  });
}
