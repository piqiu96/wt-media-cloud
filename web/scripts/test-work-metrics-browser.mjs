import assert from "node:assert/strict";
import { chromium } from "playwright";
import { auditPageUI, isolateWorkPage, scrollWorkTableToRight } from "./lib/workWalkthrough.mjs";

const base = new URL(process.env.WT_MEDIA_BROWSER_BASE_URL || "http://127.0.0.1:5173");
assert(["127.0.0.1", "localhost"].includes(base.hostname), "Use an isolated local Vue server");
const workId = "9007199254740993";
const published = "2026-12-08T00:00:00Z";
const work = {
  id: workId, title: "百家号隔离作品", platform: "baidu", platform_work_id: "7",
  operator_id: "9", platform_account_uid: "11", media_account_id: "3", account_name: "作品原账号", category_id: "1",
  publication_id: "9", attempt_id: "1", composite_output_id: "5", published_at: published,
  first_observed_at: published, created_at: published, updated_at: "2026-12-08T00:30:00Z",
  work_status: "suspected_abnormal", tags: [{ tag: "watch", source: "manual" }],
  metrics: { status: "ready", view: 0, like: 4, delta_view_24h: 0, collected_at: published },
};
const account = {
  id: work.media_account_id, user_id: work.operator_id, team_id: "7", platform: work.platform,
  platform_name: work.account_name, platform_account_id: work.platform_account_uid, enabled: true,
  identification_status: "identified", category_ids: ["1"], platform_login_status: "normal",
};
const bilibiliWork = {
  ...work, id: "9007199254740995", title: "B 站隔离作品", platform: "bilibili",
  media_account_id: "4", account_name: "B 站原账号", platform_account_uid: "12",
};
const browser = await chromium.launch({
  channel: process.env.WT_MEDIA_BROWSER_CHANNEL || "chrome",
  headless: true,
});
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 900 }, permissions: ["clipboard-read", "clipboard-write"],
  });
  page.setDefaultTimeout(10000);
  const errors = [];
  const reads = [];
  const refreshes = [];
  const tagWrites = [];
  const interactionCreates = [], interactionStarts = [];
  const interactionTasks = new Map();
  const requests = [];
  let saveGate;
  let longList = false;
  page.on("pageerror", (error) => errors.push(error.message));
  await isolateWorkPage(page, base);
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.origin !== base.origin) return route.abort();
    const path = url.pathname;
    requests.push({ path, method: request.method() });
    const send = (data) => route.fulfill({ json: { errcode: 0, message: "success", data } });
    if (path === "/api/v1/auth/me") return send({
      id: "9", role: "operator", team_id: "7", status: "enabled", username: "operator", category_ids: ["1"],
    });
    if (path === "/api/v1/categories") return send([{ id: "1", name: "游戏", enabled: true }]);
    if (path === "/api/v1/media-accounts") return send({ items: [account], total: 1 });
    if (path === `/api/v1/media-accounts/${account.id}`) return send(account);
    if (path === "/api/v1/publication/platform-rules") return send({ revision: "1", platforms: [
      { platform: "baidu", name: "百家号", enabled: true },
      { platform: "bilibili", name: "B站", enabled: true },
      { platform: "xiaohongshu", name: "小红书", enabled: false },
    ] });
    if (path === "/api/v1/work" && request.method() === "GET") {
      reads.push(Object.fromEntries(url.searchParams));
      const items = longList ? Array.from({ length: 10 }, (_, i) => i === 7 ? work : {
        ...work, id: String(200 + i), title: `同类作品 ${i + 1}`,
      }) : [work];
      return send({ items, total: longList ? 20 : 1 });
    }
    if (path === "/api/v1/work/summary") return send({ all: 1, today: 1 });
    if (path === `/api/v1/work/${workId}`) return send(work);
    if (path === `/api/v1/work/${bilibiliWork.id}`) return send(bilibiliWork);
    if (path === `/api/v1/work/${workId}/tags` && request.method() === "PUT") {
      const body = request.postDataJSON();
      tagWrites.push(body);
      work.tags = body.tags.map((tag) => ({ tag, source: "manual" }));
      return send(work);
    }
    if (path === `/api/v1/work/${workId}/metric-snapshots`) return send({ items: [
      { collected_at: published, delta_view_1h: 0, delta_view_6h: 0, delta_view_24h: 0 },
      { collected_at: "2026-12-08T00:30:00Z", delta_view_1h: 12, delta_view_6h: 24, delta_view_24h: 48 },
    ] });
    if (path === "/api/v1/work/metrics/refresh" && request.method() === "POST") {
      refreshes.push(request.postDataJSON());
      return send(refreshes.length === 1
        ? { queued_work_ids: [], skipped_work_ids: [workId] }
        : { queued_work_ids: [workId], skipped_work_ids: [] });
    }
    if (path === "/api/v1/interaction-task" && request.method() === "POST") {
      const body = request.postDataJSON();
      interactionCreates.push(body);
      await saveGate;
      const original = body.items[0]?.work_id === bilibiliWork.id ? bilibiliWork : work;
      const id = String(80 + interactionCreates.length);
      const saved = { ...body, id, revision: 1, operator_id: original.operator_id, platform: original.platform,
        status: "pending", item_count: body.items.length, completed_count: 0, failed_count: 0,
        items: body.items.map((item, index) => ({ ...item, id: String(index + 1), status: "pending",
          media_account_id: original.media_account_id, work_title: original.title, account_name: original.account_name })),
      };
      interactionTasks.set(id, saved);
      return send(saved);
    }
    if (path === "/api/v1/interaction-task" && request.method() === "GET") {
      return send({ items: [...interactionTasks.values()], total: interactionTasks.size });
    }
    const taskPath = path.match(/^\/api\/v1\/interaction-task\/(\d+)(\/start)?$/);
    if (taskPath) {
      const saved = interactionTasks.get(taskPath[1]);
      assert.ok(saved, `unexpected interaction task ${taskPath[1]}`);
      if (request.method() === "GET" && !taskPath[2]) return send(saved);
      if (request.method() === "POST" && taskPath[2]) {
        interactionStarts.push({ id: saved.id, body: request.postDataJSON() });
        saved.status = "queued";
        saved.revision++;
        return send(saved);
      }
    }
    assert.equal(request.method(), "GET", `unexpected work mutation ${path}`);
    return send({ items: [], total: 0 });
  });
  await page.goto(new URL("/work", base).href);
  const row = page.getByRole("row").filter({ hasText: work.title });
  await row.getByText("疑似异常", { exact: true }).waitFor();
  await row.getByText("重点关注", { exact: true }).waitFor();
  assert.equal(await row.getByRole("button", { name: "刷新指标" }).count(), 0);
  assert.equal(reads.at(-1).page_size, "10");
  const platform = page.locator("label.wt-filter-field").filter({ hasText: "平台", visible: true }).first();
  await platform.locator(".t-select").click();
  await page.locator(".t-select-option").getByText("百家号", { exact: true }).waitFor();
  assert.equal(await page.locator(".t-select-option").getByText("小红书", { exact: true }).count(), 0);
  await page.keyboard.press("Escape");
  await page.locator(".t-select-option").getByText("百家号", { exact: true }).waitFor({ state: "hidden" });
  assert.equal(await page.getByText("今日已发布", { exact: true }).count(), 0);
  const advanced = page.getByRole("button", { name: /^高级筛选/ });
  assert.equal(await page.locator(".wt-advanced-filters").count(), 0);
  const query = page.getByRole("button", { name: "查询", exact: true });
  const reset = page.getByRole("button", { name: "重置", exact: true });
  const resetStyle = await reset.evaluate(node => {
    const style = getComputedStyle(node);
    return { background: style.backgroundColor, border: style.borderColor, width: style.borderWidth };
  });
  assert.equal(resetStyle.background, "rgb(242, 244, 247)");
  assert.ok(resetStyle.border === "rgba(0, 0, 0, 0)" || resetStyle.width === "0px" || resetStyle.border === resetStyle.background);
  const [queryBox, resetBox] = await Promise.all([query.boundingBox(), reset.boundingBox()]);
  assert.ok(Math.abs(queryBox.y + queryBox.height - resetBox.y - resetBox.height) <= 1);
  await row.getByRole("button", { name: new RegExp(`复制.*${workId}`) }).click();
  await row.getByText("已复制", { exact: true }).waitFor();
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), workId);
  const idValue = row.locator(".resource-id-value");
  assert.equal(await idValue.getAttribute("title"), workId);
  assert.equal(await idValue.evaluate(node => {
    const range = document.createRange(); range.selectNodeContents(node);
    return new Set([...range.getClientRects()].map(rect => Math.round(rect.top))).size;
  }), 1);
  await auditPageUI(page, { name: "作品列表" });
  const tableViewport = await scrollWorkTableToRight(page, row);
  const increment = row.getByText("24 小时播放增量", { exact: true });
  assert.equal(await increment.evaluate(node => {
    const range = document.createRange(); range.selectNodeContents(node);
    return range.getClientRects().length;
  }), 1);
  await auditPageUI(page, { name: "作品列表-横滑右端" });
  await tableViewport.evaluate(node => { node.scrollLeft = 0; });
  const select = async (label, value) => {
    const field = page.locator("label.wt-filter-field").filter({ has: page.getByText(label, { exact: true }), visible: true });
    if (!await field.count()) await advanced.click();
    await field.locator(".t-select").click();
    await page.locator(".t-select-option").filter({ hasText: value, visible: true }).click();
  };
  await select("作品状态", "疑似异常");
  await select("表现标签", "重点关注");
  await select("排序", "24 小时播放增量");
  if (!await page.locator(".wt-advanced-filters").count()) await advanced.click();
  await select("内容类目", "游戏");
  longList = true;
  await Promise.all([
    page.waitForResponse((response) => {
      const url = new URL(response.url());
      return url.pathname === "/api/v1/work" && url.searchParams.get("sort_by") === "delta_view_24h";
    }),
    page.getByRole("button", { name: "查询", exact: true }).click(),
  ]);
  assert.equal(reads.at(-1).work_status, "suspected_abnormal");
  assert.equal(reads.at(-1).tag, "watch");
  assert.equal(reads.at(-1).category_id, "1");
  await page.locator(".t-pagination__number").getByText("2", { exact: true }).click();
  await page.waitForFunction(() => document.querySelector('.t-pagination__number.t-is-current')?.textContent.trim() === "2");
  assert.equal(reads.at(-1).page, "2");
  await row.locator("label.t-checkbox").click();
  assert(await row.getByRole("checkbox").isChecked());
  await page.getByRole("button", { name: "批量刷新指标", exact: true }).click();
  const skippedNotice = page.getByText("未提交刷新，已跳过 1 条");
  await skippedNotice.waitFor();
  await skippedNotice.waitFor({ state: "hidden" });
  await row.locator("label.t-checkbox").click();
  await page.getByRole("button", { name: "批量刷新指标", exact: true }).click();
  const queuedNotice = page.getByText("任务已提交", { exact: true });
  await queuedNotice.waitFor();
  await queuedNotice.waitFor({ state: "hidden" });
  assert.deepEqual(refreshes, [{ work_ids: [workId] }, { work_ids: [workId] }]);
  const detailButton = row.getByRole("button", { name: "详情", exact: true });
  await detailButton.scrollIntoViewIfNeeded();
  const scrollBeforeDetail = await page.locator(".content-area").evaluate(node => node.scrollTop);
  assert.ok(scrollBeforeDetail > 0);
  await detailButton.click();
  const chart = page.getByRole("img", { name: /播放增量随采集时间/ });
  await chart.waitFor();
  const info = page.getByRole("region", { name: "作品信息", exact: true });
  assert.equal(await page.locator(".resource-detail-page .resource-section").first().getAttribute("aria-label"), "作品信息");
  assert.equal(await info.locator(".resource-descriptions").getAttribute("data-columns"), "2");
  for (const label of ["平台实际发布时间", "首次核实公开时间"]) {
    const value = info.getByText(label, { exact: true });
    assert.ok(await value.evaluate(node => node.scrollWidth <= node.clientWidth + 1 &&
      getComputedStyle(node).whiteSpace === "nowrap"), `${label} must remain fully readable on one line`);
  }
  for (const label of ["标题", "封面", "公开链接"]) {
    assert.equal(await info.getByText(label, { exact: true }).evaluate(node => node.nextElementSibling?.colSpan), 3);
  }
  const audit = info.locator(".resource-audit-strip");
  assert.deepEqual(await audit.locator("dt").allTextContents(), ["创建时间", "最近更新"]);
  assert.equal(await audit.evaluate(node => getComputedStyle(node).backgroundColor), "rgb(246, 248, 251)");
  assert.equal(await info.getByText("—", { exact: true }).count(), 2);
  const accountPreview = info.getByRole("button", { name: work.account_name, exact: true });
  assert.equal(await accountPreview.getAttribute("aria-haspopup"), "dialog");
  await accountPreview.click();
  const accountDialog = page.getByRole("dialog", { name: "账号信息", exact: true });
  await accountDialog.getByText(work.platform_account_uid, { exact: true }).waitFor();
  await auditPageUI(page, { name: "作品详情-原账号速览" });
  await accountDialog.getByRole("button", { name: /关闭/ }).first().click();
  await accountDialog.waitFor({ state: "hidden" });
  const comments = page.getByRole("region", { name: "作品评论", exact: true });
  await comments.getByText("—", { exact: true }).waitFor();
  assert.equal(await comments.getByRole("button", { name: "评论速览" }).count(), 0);
  await auditPageUI(page, { name: "作品详情" });
  await page.setViewportSize({ width: 390, height: 1000 });
  await page.waitForFunction(() => {
    const canvas = document.querySelector(".work-trend canvas");
    const width = canvas?.getBoundingClientRect().width || 0;
    return width > 0 && Math.abs(canvas.width - width * devicePixelRatio) <= 1;
  });
  await chart.scrollIntoViewIfNeeded();
  const chartBounds = await chart.boundingBox();
  assert(chartBounds && chartBounds.y >= 0 && chartBounds.y + chartBounds.height <= 1000);
  await auditPageUI(page, { name: "作品详情-窄屏趋势" });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByText("查看趋势数据", { exact: true }).click();
  for (const value of ["12", "24", "48"]) {
    assert.equal(await page.getByRole("cell", { name: value, exact: true }).count(), 1);
  }
  await page.getByRole("button", { name: "编辑标签", exact: true }).click();
  const editor = page.getByRole("dialog", { name: "编辑标签" });
  await auditPageUI(page, { name: "作品-编辑标签" });
  await editor.locator(".t-select").click();
  await page.locator(".t-select-option").filter({ hasText: "爆款", visible: true }).click();
  await editor.getByText("编辑标签", { exact: true }).click();
  await editor.getByRole("button", { name: "保存", exact: true }).click();
  await page.getByText("已保存作品标签").waitFor();
  assert.deepEqual(tagWrites, [{ tags: ["watch", "viral"] }]);
  await page.getByRole("button", { name: "返回", exact: true }).click();
  await row.waitFor();
  await page.waitForFunction(scroll => Math.abs(document.querySelector(".content-area").scrollTop - scroll) < 2, scrollBeforeDetail);
  assert.equal((await page.locator(".t-pagination__number.t-is-current").innerText()).trim(), "2");
  assert.ok(await page.locator(".wt-advanced-filters").isVisible());
  await page.waitForFunction(() => [...document.querySelectorAll(".wt-advanced-filters input")].some(el => el.value === "游戏"));

  const dialogue = page.getByRole("dialog", { name: "发起互动", exact: true });
  const guide = page.getByRole("dialog", { name: "互动任务已保存", exact: true });
  const action = (label) => dialogue.getByText(label, { exact: true });
  const saveInteraction = () => dialogue.getByRole("button", { name: "保存", exact: true }).click();
  async function assertOriginalAccount(original) {
    const accountInput = dialogue.getByRole("textbox", { name: "执行账号", exact: true });
    await accountInput.waitFor();
    assert.ok(await accountInput.isDisabled());
    assert.equal(await accountInput.inputValue(), original.account_name);
    assert.ok(await dialogue.getByRole("checkbox", { name: "发首评", exact: true }).isChecked());
  }
  function requireFreshReads(since, id, writePath) {
    const recent = requests.slice(since);
    const write = recent.findIndex(({ method, path }) => method === "POST" && path === writePath);
    assert.ok(write >= 0);
    assert.ok(recent.slice(0, write).some(({ method, path }) => method === "GET" && path === "/api/v1/auth/me"));
    assert.ok(recent.slice(0, write).some(({ method, path }) => method === "GET" && path === id));
  }
  await row.getByRole("button", { name: "发起互动", exact: true }).click();
  await assertOriginalAccount(work);
  assert.equal(Math.round(await dialogue.evaluate(node => Number.parseFloat(getComputedStyle(node).width))), 560);
  assert.equal(await dialogue.getByRole("checkbox", { name: /点赞|收藏/ }).count(), 0);
  const content = dialogue.getByRole("textbox", { name: "评论正文", exact: true });
  await content.fill("受控走查首评");
  await action("发送后同时置顶首评").click();
  await auditPageUI(page, { name: "作品-发起互动" });
  const beforeSave = requests.length;
  let releaseSave;
  saveGate = new Promise(resolve => { releaseSave = resolve; });
  const saving = page.waitForRequest(request => request.method() === "POST" &&
    new URL(request.url()).pathname === "/api/v1/interaction-task");
  try {
    await saveInteraction();
    await saving;
    await page.keyboard.press("Escape");
    assert.ok(await dialogue.isVisible(), "saving holds the dialog open");
  } finally {
    releaseSave();
  }
  await guide.getByRole("button", { name: "立即执行", exact: true }).waitFor();
  requireFreshReads(beforeSave, `/api/v1/work/${workId}`, "/api/v1/interaction-task");
  assert.equal(interactionCreates.length, 1);
  assert.equal(interactionCreates[0].items.length, 1);
  assert.equal(interactionCreates[0].items[0].work_id, workId);
  assert.deepEqual(interactionCreates[0].items[0].actions.map(step => [step.action, step.params]), [
    ["first_comment", { content: "受控走查首评" }], ["pin", { target_from_step: 1 }],
  ]);
  assert.equal(interactionTasks.get("81").status, "pending");
  assert.deepEqual(interactionStarts, []);
  await auditPageUI(page, { name: "作品-互动保存引导" });
  await guide.getByRole("button", { name: "关闭互动任务已保存", exact: true }).click();
  await guide.waitFor({ state: "hidden" });
  assert.equal(new URL(page.url()).pathname, "/work");
  assert.equal(new URL(page.url()).searchParams.has("work_id"), false);
  assert.equal(interactionTasks.get("81").status, "pending");
  assert.deepEqual(interactionStarts, []);

  await page.goto(new URL(`/work?work_id=${bilibiliWork.id}`, base).href);
  await page.locator(".resource-detail-page__footer").getByRole("button", { name: "发起互动", exact: true }).click();
  await assertOriginalAccount(bilibiliWork);
  assert.equal(await dialogue.getByRole("checkbox", { name: "收藏", exact: true }).count(), 0);
  await action("发首评").click();
  await action("点赞").click();
  assert.equal(await content.count(), 0);
  await auditPageUI(page, { name: "作品-详情发起互动" });
  await saveInteraction();
  await guide.getByRole("button", { name: "立即执行", exact: true }).waitFor();
  assert.equal(interactionCreates.length, 2);
  assert.equal(interactionCreates[1].items.length, 1);
  assert.equal(interactionCreates[1].items[0].work_id, bilibiliWork.id);
  assert.deepEqual(interactionCreates[1].items[0].actions.map(step => step.action), ["like"]);
  assert.deepEqual(interactionStarts, []);
  const beforeStart = requests.length;
  await guide.getByRole("button", { name: "立即执行", exact: true }).click();
  await page.waitForURL(url => url.pathname === "/work" && !url.searchParams.has("work_id"));
  await guide.waitFor({ state: "hidden" });
  requireFreshReads(beforeStart, "/api/v1/interaction-task/82", "/api/v1/interaction-task/82/start");
  assert.deepEqual(interactionStarts, [{ id: "82", body: { revision: 1 } }]);
  assert.equal(interactionTasks.get("81").status, "pending");
  assert.equal(interactionTasks.get("82").status, "queued");
  assert.deepEqual(errors, []);
  console.log("Works: sticky-table scrolling, exact-ID copy and refresh, details and list return, interaction save-only and explicit queueing passed");
} finally {
  await browser.close();
}
