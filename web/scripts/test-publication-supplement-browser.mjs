import assert from "node:assert/strict";
import { chromium } from "playwright";
import { auditPageUI, isolatePublicationPage } from './lib/publicationBrowser.mjs';

const browser = await chromium.launch({ channel: process.env.WT_MEDIA_BROWSER_CHANNEL || "chrome" });
const base = process.env.WT_MEDIA_BROWSER_BASE_URL || "http://127.0.0.1:5173";
const publicLink = "https://mbd.baidu.com/newspage/data/videolanding?nid=sv_70001&share=1";
const receiptLink = "https://baijiahao.baidu.com/builder/preview/s?id=18001";
const labels = { published: "已公开", reviewing: "仍在审核", failed: "未发布" };
try {
  for (const [role, conclusion, receipt, status] of [
    ["operator", "published", ""],
    ["operator", "reviewing", "18001"],
    ["operator", "reviewing", ""],
    ["operator", "failed", ""],
    ["admin", "published", "18001"],
    ["operator", "failed", "18001", "scheduled"],
  ]) {
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    page.setDefaultTimeout(12000);
    const errors = [], posts = [];
    let current = {
      id: "21", revision: "7", operator_id: "9", category_id: "1", media_account_id: "11",
      composite_output_id: "41", platform: status === "scheduled" ? "bilibili" : "baidu",
      platform_account_uid: "123", current_attempt_id: "70",
      platform_submission_id: receipt, status: status ?? (role === "admin" ? "reviewing" : "uncertain"),
      allowed_actions: ["resolve"],
      content: status === "scheduled" ? { title: "补录走查" } : { description: "补录走查" },
      resources: { account_name: "本人账号" },
    };
    page.on("pageerror", error => errors.push(error.message));
    await isolatePublicationPage(page, base);
    await page.route("**/api/v1/**", async route => {
      const req = route.request(), path = new URL(req.url()).pathname;
      const send = data => route.fulfill({ json: { errcode: 0, message: "success", data, logid: "supplement" } });
      if (path === "/api/v1/auth/me") return send({ id: role === "admin" ? "99" : "9", role, status: "enabled", team_id: "7", category_ids: ["1"] });
      if (path === "/api/v1/categories") return send([{ id: "1", name: "游戏", enabled: true }]);
      if (path === "/api/v1/publication/21/resolve") {
        posts.push(req.postDataJSON());
        current = { ...current, status: conclusion, revision: "8", allowed_actions: [] };
        return send(current);
      }
      assert.equal(req.method(), "GET");
      if (path === "/api/v1/publication/21") return send(current);
      if (path === "/api/v1/publication") return send({ items: [current], total: 1 });
      return send([]);
    });
    await page.goto(base + "/publish");
    const row = page.locator("tbody tr").filter({ hasText: "补录走查" });
    await row.waitFor();
    if (current.status === "uncertain") {
      const geometry = await row.getByText("结果待确认", { exact: true }).evaluate(badge => {
        const status = badge.closest("td").getBoundingClientRect();
        const action = badge.closest("tr").lastElementChild.getBoundingClientRect();
        const bounds = badge.getBoundingClientRect();
        return { cell: status.width, visible: bounds.right <= Math.min(status.right, action.left) - 4 };
      });
      assert.ok(geometry.cell >= 139 && geometry.visible, JSON.stringify(geometry));
    }
    await row.getByRole("button", { name: "补录结果", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "补录结果", exact: true });
    await dialog.waitFor();
    const field = name => dialog.locator(`[aria-label="${name}"] input, input[aria-label="${name}"]`).first();
    const save = dialog.getByRole("button", { name: "保存", exact: true });
    assert.equal(await dialog.locator("form.resource-form").count(), 1);
    assert.equal(await dialog.getByRole("checkbox").count(), 0);
    assert.equal(await field("发布结果").inputValue(), labels.published);
    assert.equal(await field("发布结果").isDisabled(), role === "admin");
    if (role === "operator") {
      await dialog.locator('[aria-label="发布结果"]').click();
      const options = page.locator(".t-select-option:visible");
      await options.getByText(labels.published, { exact: true }).waitFor();
      assert.deepEqual((await options.allTextContents()).map(text => text.trim()), Object.values(labels));
      await options.getByText(labels[conclusion], { exact: true }).click();
    }
    const expected = { attempt_id: "70", expected_revision: "7", conclusion, evidence: { platform_uid: "123" } };
    if (conclusion === "published") {
      assert.equal(await dialog.locator(".t-form__item").count(), 4);
      await save.click();
      await dialog.getByText("请输入作品链接", { exact: true }).waitFor();
      assert.equal(posts.length, 0);
      await field("作品链接").fill(publicLink);
      assert.match(await field("发布时间").inputValue(), /^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/);
      await field("发布时间").fill("2026-11-25 12:00:00");
      await field("发布时间").press("Enter");
      await dialog.getByText("备注", { exact: true }).click();
      Object.assign(expected, { work_url: publicLink, published_at: "2026-11-25T04:00:00.000Z" });
    } else if (conclusion === "reviewing") {
      assert.equal(await dialog.locator(".t-form__item").count(), 3);
      const receiptField = field("稿件链接或回执 ID");
      if (receipt) {
        assert.equal(await receiptField.inputValue(), receipt);
        assert.equal(await receiptField.isEditable(), false);
        expected.platform_submission_id = receipt;
      } else {
        await receiptField.fill(receiptLink);
        expected.target_url = receiptLink;
      }
    } else {
      assert.equal(await dialog.locator(".t-form__item").count(), 2);
      await dialog.getByPlaceholder("简述未发布原因").fill("平台退回");
      expected.evidence.basis = "平台退回";
    }
    await auditPageUI(page, { name: `publication-supplement-${role}-${conclusion}${status ? `-${status}` : receipt ? "-receipt" : ""}` });
    await save.click();
    await dialog.waitFor({ state: "hidden" });
    assert.deepEqual(posts, [expected]);
    assert.deepEqual(errors, []);
    await page.close();
  }
  console.log("PASS 补录三种结果、旧回执只读、管理端补录、定时任务补录及状态列无裁切");
} finally {
  await browser.close();
}
