// Exercises the production Cloud UI with isolated synthetic responses.
import assert from "node:assert/strict";
import { chromium } from "playwright";
import { auditPageUI, createFixtureCoverPng, isolatePublicationPage } from './lib/publicationBrowser.mjs';

const base = process.env.WT_MEDIA_BROWSER_BASE_URL || "http://127.0.0.1:5173";
const browser = await chromium.launch({ channel: process.env.WT_MEDIA_BROWSER_CHANNEL || "chrome", headless: true });
const page = await browser.newPage({ viewport: { width: Number(process.env.WT_MEDIA_VIEWPORT_WIDTH) || 1440, height: 1000 } });
const exceptions = [];
page.on("pageerror", error => exceptions.push(error.message));
const recordedCalls = [];
let saved;
let savedKey;
const actor = { id: "71", role: "operator", team_id: "3", category_ids: ["12","13"], status: "enabled", username: "test" };
const category = { id: "12", name: "合成测试类目", enabled: true };
const secondCategory={id:"13",name:"第二测试类目",enabled:true};
const account = { id: "9007199254740993", name: "由我发布", platform: "baidu", category_ids: ["12"], eligible: true };
const alternateAccount={...account,id:"9007199254741001",name:"由我发布备用"};
const outputs = [
  { composite_output_id: "9007199254740995", id: 1, name: "合成测试成片 A", material_title: "原素材标题 A",
    thumbnail: { file_id: "907", width: 1280, height: 720, resource_path: "/api/v1/file-resources/" + "a".repeat(64) } },
  { composite_output_id: "9007199254740997", id: 2, name: "合成测试成片 B", material_title: "原素材标题 B" },
].map(item => ({ ...item, category_id: "12", team_id: "3", occupied: false, platforms: ["baidu"], video: { status: "ready" }, media: {duration_ms:30000} }));
const spareOutput={...outputs[1],id:3,composite_output_id:"9007199254741011",name:"替换后的测试成片 C"};
const now = "2026-11-25T10:00:00Z";
const libraryCover = { id: "904", file_id: "905", name: "合成现成封面", width: 1280, height: 720,
  metadata: { width: 1280, height: 720 }, category_ids: [category.id],
  resource_path: "/api/v1/file-resources/" + "c".repeat(64) };
const coverPng = await createFixtureCoverPng(page);
const portraitPath = "/api/v1/file-resources/" + "d".repeat(64);
const cropRequests = [];

function readiness(input) {
  const included = input.config.candidates;
  return {
    ready: false, issues: included.map(row => ({ code: "content_required", row_key: row.row_key, message: "请补充封面" })),
    shortfalls: input.targets.map(item => ({ ...item, candidate_count: included.length, shortfall: item.target_count - included.length })),
  };
}
function batch(input, revision) {
  const { name, platform, targets, config, execution_setting } = input;
  return { id: "9007199254740999", revision, name, platform, targets, config, execution_setting,
    candidate_count: config.candidates.length, configuration_status: "incomplete", execution_status: "not_started",
    allowed_actions: ["edit"], operator_id: "71", team_id: "3", updated_at: now, readiness: readiness(input) };
}
function packet(data) {return { errcode: 0, message: "success", data, logid: "test" };}

await isolatePublicationPage(page, base);
await page.route("**/api/v1/**", async route => {
  const request = route.request();
  const url = new URL(request.url());
  const params = url.searchParams;
  const resource = url.pathname;
  const method = request.method();
  function send(data) { return route.fulfill({ json: packet(data) }); }
  if (resource === portraitPath && cropRequests.length) {
    return route.fulfill({ contentType: "image/jpeg", body: cropRequests.at(-1).bytes });
  }
  if (resource.includes("/file-resources/") || resource.endsWith("/thumbnail")) {
    return route.fulfill({ contentType: "image/png", body: coverPng });
  }
  if (resource === "/api/v1/files/publication-cover-crop" && method === "POST") {
    const form = await new Response(request.postDataBuffer(), { headers: { "content-type": request.headers()["content-type"] } }).formData();
    cropRequests.push({ slot: form.get("slot"), bytes: Buffer.from(await form.get("file").arrayBuffer()) });
    return send({ id: "910", resource_path: portraitPath, metadata: { width: 540, height: 720, format: "jpeg" } });
  }
  const input = request.postDataJSON();
  recordedCalls.push({ resource, method, params, input });
  switch (resource) {
    case "/api/v1/auth/me": return send(actor);
    case "/api/v1/categories": return send([category,secondCategory]);
    case "/api/v1/publication/platform-rules": return send({revision:"1",platforms:[{platform:"baidu",name:"百家号",enabled:true}]});
    case "/api/v1/publication/copy-styles": return send({default_style:'concise',styles:[{key:'concise',label:'简洁直述',guide:'用短句写清素材看点。'}]});
    case "/api/v1/publication/account": return send({ items: [account,alternateAccount], total: 2 });
    case "/api/v1/publication/resource": await new Promise(resolve=>setTimeout(resolve,300)); return send({ availability: "available", available_output_count: 2,
      eligible_account_count: 2, account_count: 2, unknown_output_count: 0, as_of: now });
    case "/api/v1/publication/output": {
      const selected = params.get("output_ids")?.split(",");
      const items = selected ? [...outputs,spareOutput].filter(row => selected.includes(row.composite_output_id)) : [...outputs,spareOutput];
      return send({ items, total: items.length });
    }
    case "/api/v1/publication-batch/allocate":
      assert.equal(input.accounts[0].media_account_id, account.id);
      assert.deepEqual(input.output_ids, outputs.map(item => item.composite_output_id));
      return send({ config: { candidates: outputs.map((item, index) => ({
        category_id: "12", media_account_id: account.id, composite_output_id: item.composite_output_id,
        row_key: `candidate-${index}`, input_revision: "1", field_revisions: {}, order: index, content: {},
      })) }, shortfalls: [] });
    case "/api/v1/image-asset": return send({ items: [libraryCover], total: 1 });
    case "/api/v1/publication-batch/validate": return send(readiness(input));
    case "/api/v1/publication/generate": {
      const fields = input.items[0].field_revisions;
      const body = `event: item_result\ndata: ${JSON.stringify({
        row_key: input.items[0].row_key, input_revision: "300", field_revisions: fields,
        result: { content: { description: "迟到的文案" }, field_revisions: fields },
      })}\n\nevent: done\ndata: {"total":1,"success":1,"failed":0}\n\n`;
      return route.fulfill({ status: 200, contentType: "text/event-stream", body });
    }
    case "/api/v1/publication-batch":
      if (method === "POST") {
        savedKey = input.request_key;
        saved = batch(input, "1");
        return route.abort("failed");
      }
      if (params.has("request_key")) assert.equal(params.get("request_key"), savedKey);
      return send({ items: saved ? [saved] : [], total: saved ? 1 : 0, page: 1, page_size: 10 });
    case "/api/v1/publication-batch/9007199254740999": return send(saved);
    case "/api/v1/publication-batch/9007199254740999/configuration":
      assert.equal(input.expected_revision, "1");
      saved = batch(input, "2");
      return send(saved);
    case "/api/v1/publication-batch/9007199254740999/record":
      return send({ items: [{ id: "audit-1", actor_id: "71", event: "publication_batch_created", created_at: now }], total: 1 });
    default: return send([]);
  }
});

const button = (name) => page.getByRole("button", { name, exact: true });
const heading = name => page.getByRole("heading", { name, exact: true });
const input = label => page.locator(`[aria-label="${label}"] input, input[aria-label="${label}"]`).first();
const tableRows = () => page.locator("tbody tr");
const next = async () => {
  await button("下一步").click();
};
try {
  await page.goto(new URL("/publish-batches", base).href);
  await heading("发布批次").waitFor();
  await button("新增批次").click();
  await input("批次名称").fill("浏览器批次");
  await page.locator(".batch-category-chip").filter({hasText:category.name}).click();
  assert.equal(await page.getByRole("checkbox", {name:category.name,exact:true}).isChecked(),true);
  await page.locator('.batch-category-chip').filter({hasText:secondCategory.name}).click();
  await input(`${secondCategory.name}发布目标`).waitFor();
  await page.locator('.batch-category-chip').filter({hasText:secondCategory.name}).click();
  await input(`${secondCategory.name}发布目标`).waitFor({state:'hidden'});
  await input(`${category.name}发布目标`).fill("2");
  await input('均摊总条数').fill('2');
  const quantityControl = page.locator('.batch-goal-field .t-input-number');
  assert.equal(await quantityControl.locator("button").count(), 0, 'number fields have no stepper buttons');
  await input('均摊总条数').press('Tab');
  assert.equal(await input('均摊总条数').inputValue(),'2');
  assert.equal(await input(`${category.name}发布目标`).inputValue(),'2');
  assert.equal(await page.locator('.batch-section').count(),3,'resource preparation retains the prototype three-section frame');

  await button("单号上限设置").click();
  await button("载入可用资源").click();
  assert.ok(
    Math.abs(
      (
        await page
          .locator(".batch-resource-row .t-input-number")
          .last()
          .boundingBox()
      ).width - 240,
    ) < 2,
  );
  await input("本批上限").fill("2");
  await button("完成").click();
  await button("自动配对").click();
  await page.getByText("已配对 2 条候选", { exact: true }).waitFor();
  const rowAccount=()=>page.locator('[aria-label="第1条发布账号"]').first();
  await rowAccount().click();
  await page.locator('.t-select-option:visible').getByText(alternateAccount.name,{exact:true}).click();
  await page.locator('.t-select-option:visible').first().waitFor({state:'hidden'});
  assert.equal(await input('第1条发布账号').inputValue(),alternateAccount.name,'inline account selection must update the original matching row');
  await rowAccount().click();
  await page.locator('.t-select-option:visible').getByText(account.name,{exact:true}).click();
  await page.waitForFunction(name=>[...document.querySelectorAll('[aria-label="第1条发布账号"] input, input[aria-label="第1条发布账号"]')].some(input=>input.value===name),account.name);
  assert.equal(await input('第1条发布账号').inputValue(),account.name);

  await next();

  const contentTable = page.getByRole("region", { name: "内容配置" });
  await contentTable.getByText("成片 ID：9007199254740995 · 时长：30.0 秒",{exact:true}).waitFor();
  const autoRow = contentTable.getByRole("row").filter({ hasText: outputs[0].name });
  await autoRow.getByText(outputs[0].material_title, { exact: true }).waitFor();
  await autoRow.getByRole("button", { name: /^预览横版封面/ }).waitFor();
  await autoRow.getByRole("button", { name: /^预览竖版封面/ }).waitFor();
  assert.deepEqual(cropRequests.map(crop => crop.slot), ["baidu-portrait"]);
  await auditPageUI(page, { name: "publication-batch-prefilled-content" });
  for (const title of ["发布内容", "发布账号", "发布成片", "配置状态"])
    await contentTable
      .getByRole("columnheader", { name: title, exact: true })
      .waitFor();
  await page.locator('[aria-label="筛选候选类目"]').click();
  await page
    .locator(".t-select-option:visible")
    .getByText(category.name, { exact: true })
    .click();
  await page.locator('[aria-label="筛选候选状态"]').click();
  await page
    .locator(".t-select-option:visible")
    .getByText("待完善", { exact: true })
    .click();
  await button("查询").click();
  assert.equal(await contentTable.locator("tbody tr").count(), 2);
  await button("重置").click();
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    ),
    false,
  );
  await contentTable.getByRole("button", { name: /^另 \d+ 项$/ }).first().click();
  await page.locator(".batch-content-issues:visible").first().waitFor();
  await page
    .locator(
      '[aria-label="搜索候选内容"] input,input[aria-label="搜索候选内容"]',
    )
    .first()
    .fill(outputs[0].name);
  await button("查询").click();
  assert.equal(await contentTable.locator("tbody tr").count(), 1);
  await contentTable.locator("tbody tr .t-checkbox").first().click();
  await button("重置").click();
  assert.equal(await contentTable.locator("tbody tr").count(), 2);
  await page.getByText("已选 1 条", { exact: true }).waitFor();
  await page
    .locator(
      '[aria-label="搜索候选内容"] input,input[aria-label="搜索候选内容"]',
    )
    .first()
    .fill(outputs[1].name);
  await button("查询").click();
  await contentTable.locator("tbody tr .t-checkbox").first().click();
  await page.getByText("已选 2 条", { exact: true }).waitFor();
  assert.equal(await contentTable.locator('.batch-content-more').count(),0,'confirmed resource mapping has no content-stage mutation actions');
  await button("重置").click();
  await button("取消选择").click();

  const firstRow = tableRows().filter({ hasText: outputs[0].name });
  await firstRow.locator(".t-checkbox").click();
  await button("批量 AI 生成文案").click();
  const copyPrompt = page.locator(".publication-copy-prompt");
  const guideInput = copyPrompt.locator("textarea");
  await page.waitForFunction(() => document.querySelector(".publication-copy-prompt textarea")?.value === "用短句写清素材看点。");
  await guideInput.fill("本次运营手工补充的要求");
  const resetGuide = copyPrompt.getByRole("button", { name: "重置", exact: true });
  await resetGuide.click();
  assert.equal(await guideInput.inputValue(), "用短句写清素材看点。");
  assert.equal(await resetGuide.count(), 0);

  await button("生成文案").click();
  await page.getByText("生成结果与请求的行或版本不一致", { exact: true }).waitFor();
  assert.equal(await page.getByText("迟到的文案", { exact: true }).count(), 0);
  await page.keyboard.press("Escape");
  await firstRow.getByRole("button", { name: "编辑" }).click();
  await page.locator('[aria-label="发布文案"] textarea, textarea[aria-label="发布文案"]').fill("手动保留文案");
  const drawer = page.getByRole("dialog", { name: "编辑发布内容", exact: true });
  const coverPanel = drawer.getByTestId("publication-cover-panel");
  const horizontal = coverPanel.getByTestId("publication-cover-horizontal");
  await horizontal.getByRole("button", { name: "从图片库更换", exact: true }).click();
  const imagePicker = page.getByRole("dialog", { name: "选择发布封面", exact: true });
  await imagePicker.getByRole("button", { name: new RegExp(libraryCover.name) }).click();
  await imagePicker.waitFor({ state: "hidden" });
  await horizontal.getByRole("img").waitFor();
  await auditPageUI(page, { name: "publication-batch-drawer-cover" });
  await drawer.getByRole("button", { name: "保存并下一条", exact: true }).click();
  await drawer.getByText(outputs[1].name, { exact: true }).waitFor();
  await drawer.getByRole("button", { name: "取消", exact: true }).click();
  await firstRow.getByText("手动保留文案", { exact: true }).waitFor();
  await next();
  await input("异常任务上限").fill("5");
  await button("上一步").click();
  assert.equal(await button("一键全部确认").count(), 0, "incomplete rows must not offer bulk confirmation");
  await next();
  await heading("配置摘要").waitFor();
  const settings = await page.locator(".batch-settings-grid > label").all();
  const widths = await Promise.all(settings.map(async setting =>
    (await setting.locator(".t-input-number, .t-input").first().boundingBox()).width));
  assert.equal(widths.length, 4);
  assert.ok(Math.max(...widths) - Math.min(...widths) < 2, `Execution settings must be equal width: ${widths}`);
  assert.equal(await page.locator(".batch-editor table").count(), 0);
  await button("保存草稿").click();
  await heading("发布批次").waitFor();
  const savedRow = page.getByRole("row").filter({ hasText: "浏览器批次" });
  await savedRow.getByRole("button", { name: "详情", exact: true }).click();
  await heading("浏览器批次").waitFor();
  await page.getByText("正式发布任务", { exact: true }).waitFor();
  assert.equal(await page.getByText("批次尚未开始，正式发布任务 0 条。", { exact: true }).count(), 0);
  assert.equal(saved.config.candidates[0].content.description, "手动保留文案");
  assert.equal(saved.config.candidates[0].content.cover_file_id, libraryCover.file_id);
  assert.equal(saved.config.candidates[0].content.portrait_cover_file_id, "910");
  assert.equal(saved.targets[0].target_count, 2);
  const originalRowKey = saved.config.candidates[0].row_key;
  assert.equal(recordedCalls.filter(call => call.method === "POST" && call.resource === "/api/v1/publication-batch").length, 1);
  assert.equal(recordedCalls.some(call => call.resource === "/api/v1/publication-batch" && call.params.get("request_key") === savedKey), true);
  await auditPageUI(page, { name: "publication-batch-saved-detail" });

  await page.getByText("操作记录", { exact: true }).click();
  await tableRows().getByText("保存批次", { exact: true }).waitFor();
  await button("返回").click();
  await heading("发布批次").waitFor();
  await input("搜索批次").fill("浏览器");
  await button("查询").click();
  await button("编辑").click();
  await heading("编辑批次 · 浏览器批次").waitFor();
  await tableRows().filter({hasText:outputs[1].name}).getByRole("button",{name:"更换成片",exact:true}).click();
  await page.getByRole('dialog',{name:'选择成片',exact:true}).getByRole('row').filter({hasText:spareOutput.name}).getByRole('button',{name:'选择',exact:true}).click();
  await tableRows().filter({hasText:spareOutput.name}).getByRole('button',{name:'移出',exact:true}).click();
  await page.locator(".resource-feedback-dialog").getByRole("button", { name: "移除" }).click();
  await next();
  await next();
  await page.getByText(`${category.name}缺少 1 条候选`, { exact: true }).waitFor();
  await button("保存草稿").click();
  await heading("发布批次").waitFor();
  assert.equal(saved.config.candidates.length, 1);
  assert.equal(saved.config.manual_pairs.some(pair=>pair.composite_output_id===spareOutput.composite_output_id),false,"removing a replaced row must clear its current manual pair");
  assert.equal(saved.config.candidates[0].row_key, originalRowKey);
  assert.equal(saved.targets[0].target_count, 2);
  assert.equal(saved.revision, "2");
  assert.equal(new URL(page.url()).searchParams.get("search"), "浏览器");
  assert.deepEqual(exceptions, []);
  assert.equal(recordedCalls.some(call => call.method === "POST" && call.resource === "/api/v1/publication"), false);
  console.log("Publication batch browser checks passed");
} finally {
  await browser.close();
}
