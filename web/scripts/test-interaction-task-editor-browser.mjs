import assert from "node:assert/strict";
import { chromium } from "playwright";

const base = process.env.WT_MEDIA_BROWSER_BASE_URL || "http://127.0.0.1:5173";
const browser = await chromium.launch({ channel: process.env.WT_MEDIA_BROWSER_CHANNEL || "chrome" });
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
  const errors = [], writes = [];
  page.on("pageerror", error => errors.push(error.message));
  const actor = { id: "9", role: "operator", status: "enabled", team_id: "7", category_ids: ["1"] };
  const work = { id: "15", title: "互动走查作品", platform: "baidu", operator_id: actor.id };
  let task = { id: "21", revision: "1", name: "互动走查任务", interval_seconds: 10, platform: "baidu", operator_id: actor.id, status: "pending",
    items: [{ work_id: work.id, actions: [{ action: "first_comment", params: { content: "原评论" } }] }] };
  await page.route("**/api/v1/**", async route => {
    const req = route.request(), path = new URL(req.url()).pathname;
    const send = data => route.fulfill({ json: { errcode: 0, message: "success", data, logid: "interaction-editor" } });
    if (path === "/api/v1/auth/me") return send(actor);
    if (path === "/api/v1/work") return send({ items: [work], total: 1 });
    if (path === "/api/v1/work/15") return send(work);
    if (path === "/api/v1/interaction-task") return send({ items: [task], total: 1 });
    if (path === "/api/v1/interaction-task/21") {
      if (req.method() === "PUT") {
        const body = req.postDataJSON();
        writes.push(body);
        task = { ...task, ...body, revision: "2" };
      }
      return send(task);
    }
    assert.equal(req.method(), "GET");
    return send([]);
  });
  await page.goto(base + "/interact");
  const button = (scope, name) => scope.getByRole("button", { name, exact: true });
  await button(page, "新增").click();
  const create = page.getByRole("dialog", { name: "新增互动任务", exact: true });
  await create.waitFor();
  assert.equal(await create.locator("form.resource-form").count(), 1);
  assert.equal(await create.locator(".wt-filter-field, .t-input-number button").count(), 0);
  const basics = await create.locator(".interaction-task-basics .t-form__label").evaluateAll(fields => fields.map(field => field.getBoundingClientRect().top));
  assert.equal(basics.length, 2);
  assert.equal(basics[0], basics[1]);
  await button(create, "+ 添加明细").click();
  const detail = create.locator(".interaction-task-item").first();
  await button(detail, "+ 添加步骤").click();
  const firstStep = detail.locator(".interaction-task-step").first();
  const surfaces = await firstStep.evaluate(step => [
    getComputedStyle(step).backgroundColor,
    getComputedStyle(step.closest(".interaction-task-item")).backgroundColor,
  ]);
  assert.notEqual(surfaces[0], surfaces[1]);
  const template = button(firstStep, "选用评论模板");
  const templateRow = await template.evaluate(el => {
    const label = el.closest(".interaction-task-label");
    const text = document.createRange();
    text.selectNode(label.firstChild);
    const caption = text.getBoundingClientRect(), button = el.getBoundingClientRect();
    return caption.right < button.left && caption.top < button.bottom && caption.bottom > button.top;
  });
  assert.equal(templateRow, true);
  for (const [action, selectors] of [
    [template, ["t-button--theme-primary", "t-button--variant-text"]],
    [button(firstStep, "删除"), ["t-button--theme-danger", "t-button--variant-text"]],
    [button(detail, "+ 添加步骤"), ["t-button--theme-primary", "t-button--variant-text"]],
  ]) {
    const styles = await action.evaluate((el, classes) => ({ correct: classes.every(name => el.classList.contains(name)), background: getComputedStyle(el).backgroundColor }), selectors);
    assert.deepEqual(styles, { correct: true, background: "rgba(0, 0, 0, 0)" });
  }
  assert.equal(await button(create, "+ 添加明细").evaluate(el => getComputedStyle(el).borderTopStyle), "dashed");
  await button(create, "取消").click();
  await create.waitFor({ state: "hidden" });
  await button(page, "编辑").click();
  const edit = page.getByRole("dialog", { name: "编辑互动任务", exact: true });
  const interval = edit.locator('.t-input-number input');
  await interval.fill("12");
  await interval.press("Tab");
  await button(edit, "保存").click();
  await edit.waitFor({ state: "hidden" });
  assert.equal(writes.length, 1);
  assert.equal(writes[0].interval_seconds, 12);
  assert.equal(writes[0].items[0].actions[0].params.content, "原评论");
  await page.reload();
  await button(page, "编辑").click();
  assert.equal(await interval.inputValue(), "12");
  assert.deepEqual(errors, []);
  console.log("PASS 互动任务新增与编辑抽屉、明细和步骤层级、数字输入和按钮样式、保存回读");
} finally {
  await browser.close();
}
