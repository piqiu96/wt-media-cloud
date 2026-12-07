import assert from "node:assert/strict";
import { chromium } from "playwright";

const base = new URL(process.env.WT_MEDIA_BROWSER_BASE_URL || "http://127.0.0.1:5173");
assert(["127.0.0.1", "localhost"].includes(base.hostname), "Use an isolated local Vue server");
const workId = "9007199254740993";
const published = "2026-12-08T00:00:00Z";
const work = {
  id: workId, title: "百家号隔离作品", platform: "baidu", platform_work_id: "7",
  platform_account_uid: "11", media_account_id: "3", category_id: "1",
  publication_id: "9", attempt_id: "1", composite_output_id: "5", published_at: published,
  work_status: "suspected_abnormal", tags: [{ tag: "watch", source: "manual" }],
  metrics: { status: "ready", view: 0, like: 4, delta_view_24h: 0, collected_at: published },
};
const browser = await chromium.launch({
  channel: process.env.WT_MEDIA_BROWSER_CHANNEL || "chrome",
  headless: true,
});
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
  page.setDefaultTimeout(10000);
  const errors = [];
  const reads = [];
  const refreshes = [];
  const tagWrites = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/*", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.origin !== base.origin) return route.abort();
    const path = url.pathname;
    if (!path.startsWith("/api/v1/")) return route.continue();
    const send = (data) => route.fulfill({ json: { errcode: 0, message: "success", data } });
    if (path === "/api/v1/auth/me") return send({
      id: "9", role: "operator", team_id: "7", status: "enabled", username: "operator", category_ids: ["1"],
    });
    if (path === "/api/v1/categories") return send([{ id: "1", name: "游戏", enabled: true }]);
    if (path === "/api/v1/work") {
      reads.push(Object.fromEntries(url.searchParams));
      return send({ items: [work], total: 1 });
    }
    if (path === "/api/v1/work/summary") return send({ all: 1, today: 1 });
    if (path === `/api/v1/work/${workId}`) return send(work);
    if (path === `/api/v1/work/${workId}/tags` && request.method() === "PUT") {
      const body = request.postDataJSON();
      tagWrites.push(body);
      work.tags = body.tags.map((tag) => ({ tag, source: "manual" }));
      return send(work);
    }
    if (path === `/api/v1/work/${workId}/metric-snapshots`) return send({ items: [
      { collected_at: published, delta_view_1h: 0, delta_view_6h: 0, delta_view_24h: 0 },
      { collected_at: "2026-12-08T00:30:00Z", delta_view_1h: 12, delta_view_6h: 12, delta_view_24h: 12 },
    ] });
    if (path === "/api/v1/work/metrics/refresh" && request.method() === "POST") {
      refreshes.push(request.postDataJSON());
      return send({ queued_work_ids: [workId], skipped_work_ids: [] });
    }
    return send({ items: [], total: 0 });
  });
  await page.goto(new URL("/work", base).href);
  const row = page.getByRole("row").filter({ hasText: work.title });
  await row.getByText("疑似异常", { exact: true }).waitFor();
  await row.getByText("重点关注", { exact: true }).waitFor();
  assert.equal(await row.getByRole("button", { name: "刷新指标" }).count(), 0);
  const select = async (label, value) => {
    await page.locator("label.wt-filter-field").filter({ hasText: label, visible: true }).locator(".t-select").click();
    await page.locator(".t-select-option").filter({ hasText: value, visible: true }).click();
  };
  await select("作品状态", "疑似异常");
  await select("表现标签", "重点关注");
  await select("排序", "24 小时播放增量");
  await Promise.all([
    page.waitForResponse((response) => {
      const url = new URL(response.url());
      return url.pathname === "/api/v1/work" && url.searchParams.get("sort_by") === "delta_view_24h";
    }),
    page.getByRole("button", { name: "查询", exact: true }).click(),
  ]);
  assert.equal(reads.at(-1).work_status, "suspected_abnormal");
  assert.equal(reads.at(-1).tag, "watch");
  await row.locator("label.t-checkbox").click();
  assert(await row.getByRole("checkbox").isChecked());
  await page.getByRole("button", { name: "批量刷新指标", exact: true }).click();
  await page.getByText("已请求更新，负责人登录桌面端后自动获取").waitFor();
  assert.deepEqual(refreshes, [{ work_ids: [workId] }]);
  await row.getByRole("button", { name: "详情", exact: true }).click();
  await page.getByRole("img", { name: /播放增量随采集时间/ }).waitFor();
  await page.getByText("查看趋势数据", { exact: true }).click();
  assert.equal(await page.getByRole("cell", { name: "12", exact: true }).count(), 3);
  await page.getByRole("button", { name: "编辑标签", exact: true }).click();
  const editor = page.getByRole("dialog", { name: "编辑标签" });
  await editor.locator(".t-select").click();
  await page.locator(".t-select-option").filter({ hasText: "爆款", visible: true }).click();
  await editor.getByText("编辑标签", { exact: true }).click();
  await editor.getByRole("button", { name: "保存", exact: true }).click();
  await page.getByText("已保存作品标签").waitFor();
  assert.deepEqual(tagWrites, [{ tags: ["watch", "viral"] }]);
  await page.getByRole("button", { name: "返回", exact: true }).click();
  await row.waitFor();
  assert.deepEqual(errors, []);
  console.log("Works: status and tag filtering, 24h sorting, exact-ID batch refresh, detail trend and tag editing passed");
} finally {
  await browser.close();
}
