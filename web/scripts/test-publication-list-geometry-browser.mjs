// Production opt-in list geometry, checked through browser layout (not CSS source snapshots).
import assert from "node:assert/strict";
import { chromium } from "playwright";
import { auditPageUI, isolatePublicationPage } from './lib/publicationBrowser.mjs';
const browser = await chromium.launch({
  channel: process.env.WT_MEDIA_BROWSER_CHANNEL || "chrome",
  headless: true,
});
const base = process.env.WT_MEDIA_BROWSER_BASE_URL || "http://127.0.0.1:5173";
const auditFailures = [];
async function audit(page, name) {
  try {
    await auditPageUI(page, { name });
  } catch (error) {
    auditFailures.push(error);
  }
}
try {
  for (const [width, categoryFailure] of [
    [1440, false],
    [1024, false],
    [1440, true],
  ]) {
    for (const kind of categoryFailure ? ["batches"] : ["plans", "batches"]) {
      const page = await browser.newPage({ viewport: { width, height: 1000 } }),
        errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      const batch = {
        id: "2",
        revision: "1",
        name: "几何批次",
        plan_id: "3",
        plan_name: "几何计划",
        operator_id: "9",
        platform: "baidu",
        targets: [{ category_id: "4", target_count: 1 }],
        candidate_count: 1,
        configuration_status: "ready",
        execution_status: "not_started",
        allowed_actions: ["edit", "stop"],
        execution: { verification_required_count: 0, task_counts: {} },
      };
      const startedBatch = {
        ...batch,
        id: "5",
        name: "已启动批次",
        execution_status: "running",
        execution: {
          first_started_at: "2026-11-25T04:00:00Z",
          published_count: 0,
          verification_required_count: 1,
          task_counts: { failed: 1 },
        },
      };
      const plan = {
        id: "3",
        revision: "1",
        name: "几何计划",
        status: "not_started",
        progress: "preparing",
        owner_id: "9",
        goals: [{ platform: "baidu", category_id: "4", target_count: 1 }],
        published_count: 0,
        batch_count: 1,
        processed_batch_count: 0,
        date_start: "2026-11-25",
        date_end: "2026-11-26",
        updated_at: "2026-11-25T04:00:00Z",
        allowed_actions: ["edit", "cancel"],
      };
      const categoryRequests = [];
      await isolatePublicationPage(page, base);
      await page.route("**/api/v1/**", async (route) => {
        const r = route.request(),
          p = new URL(r.url()).pathname;
        assert.equal(r.method(), "GET");
        const send = (data) =>
          route.fulfill({
            json: { errcode: 0, message: "success", data, logid: "geometry" },
          });
        if (p === "/api/v1/auth/me")
          return send({
            id: "9",
            username: "operator",
            role: "operator",
            team_id: "7",
            status: "enabled",
            category_ids: ["4"],
          });
        if (p === "/api/v1/publication/platform-rules")
          return send({ revision: "1", platforms: [{ platform: "baidu", name: "百家号", enabled: true }] });
        if (p === "/api/v1/categories") {
          categoryRequests.push(
            Object.fromEntries(new URL(r.url()).searchParams),
          );
          if (categoryFailure)
            return route.fulfill({
              status: 503,
              json: { errcode: 18001, message: "类目字典读取失败，请重试" },
            });
          return send([{ id: "4", name: "三角洲行动", enabled: true }]);
        }
        if (p === "/api/v1/publication-plan")
          return send({ items: [plan], total: 1 });
        if (p === "/api/v1/publication-batch")
          return send({ items: [batch, startedBatch], total: 2 });
        return send({ items: [], total: 0 });
      });
      await page.goto(base + "/publish-" + kind);
      const name = kind === "plans" ? "几何计划" : "几何批次";
      const row = page
        .locator(".resource-data-table .t-table__body tr")
        .filter({ hasText: name });
      await row.waitFor();
      if (kind === "batches") {
        assert.equal(await page.getByRole("columnheader", { name: "待处理", exact: true }).count(), 0);
        await row.getByText("—", { exact: true }).waitFor();
        assert.equal(await row.getByText(/条候选.*条任务/).count(), 0);
        const started = page.getByRole("row").filter({ hasText: startedBatch.name });
        const exception = started.getByText("2 项异常", { exact: true });
        await exception.waitFor();
        assert.equal(await exception.locator("xpath=ancestor::td").locator(".resource-status-badge").count(), 1);
        await started.getByText("0 / 1", { exact: true }).waitFor();
        await page.waitForFunction(() =>
          Array.from(document.querySelectorAll("button")).some(
            (button) =>
              button.textContent.trim() === "查询" && !button.disabled,
          ),
        );
        assert.equal(
          categoryRequests.length,
          1,
          "first direct batch-list visit must load category labels",
        );
        assert.equal(categoryRequests[0].scope, "all");
        if (categoryFailure) {
          await page
            .getByText("类目字典读取失败，请重试", { exact: false })
            .waitFor();
          assert.match(
            await row.locator("td").nth(4).innerText(),
            /原类目暂不可用 1/,
          );
          assert.equal(
            await row.getByText("三角洲行动 1", { exact: true }).count(),
            0,
          );
        } else {
          assert.match(
            await row.locator("td").nth(4).innerText(),
            /三角洲行动 1/,
          );
          assert.equal(
            await row.getByText("原类目暂不可用 1", { exact: true }).count(),
            0,
          );
        }
        await audit(page, `publication-batch-list-${width}${categoryFailure ? "-category-error" : ""}`);
      }
      const card = page.locator(".resource-card").first(),
        filter = card.locator(".resource-filter-bar"),
        fields = filter.locator(".wt-filter-field");
      const [search, ordinary] = await Promise.all([
        fields.nth(0).boundingBox(),
        fields.nth(1).boundingBox(),
      ]);
      if (kind === "plans") {
        const fieldBottoms = await fields.evaluateAll(items => items.map(field => field.getBoundingClientRect().bottom));
        const query = await filter.getByRole("button", { name: "查询", exact: true }).boundingBox();
        assert.ok(fieldBottoms.every(bottom => Math.abs(bottom - query.y - query.height) < 2),
          `${kind}/${width}: filters and search action must align in one row`);
        await audit(page, `publication-plan-list-${width}`);
      } else {
        assert.ok(search.width > ordinary.width + 20,
          `${kind}/${width}: search must be wider than ordinary filters (${search.width}/${ordinary.width})`);
      }
      assert.equal(
        await filter.evaluate((e) => getComputedStyle(e).borderBottomWidth),
        "0px",
        `${kind}/${width}: filter must not add an extra divider`,
      );
      const table = card.locator(".t-table__content").first();
      const [outer, tableBox] = await Promise.all([
        card.boundingBox(),
        table.boundingBox(),
      ]);
      const heading = await page.locator(".resource-page-header").boundingBox();
      let firstBlock = outer;
      if (categoryFailure) {
        const alert = page.locator(".publication-batches > .resource-page-layout__content > .feedback-alert");
        assert.equal(await alert.count(), 1, "the list has one page-level alert");
        await alert.getByRole("button", { name: "重试", exact: true }).waitFor();
        firstBlock = await alert.boundingBox();
        assert.ok(Math.abs(outer.y - firstBlock.y - firstBlock.height - 16) < 2,
          "the list card starts one block gap after the alert");
      }
      assert.ok(
        Math.abs(firstBlock.y - heading.y - heading.height - 20) < 2,
        `${kind}/${width}: page heading gap must not be doubled`,
      );
      assert.ok(
        Math.abs(tableBox.x - (outer.x + 1)) < 2,
        `${kind}/${width}: table left edge must meet card border`,
      );
      assert.ok(
        Math.abs(tableBox.x + tableBox.width - (outer.x + outer.width - 1)) < 2,
        `${kind}/${width}: table right edge must meet card border`,
      );
      const overflow = await table.evaluate(element => element.scrollWidth - element.clientWidth);
      if (width === 1024) assert.ok(overflow > 0, `${kind}/${width}: table must retain horizontal scrolling`);
      if (overflow > 0) {
        const operation = row.locator(".t-table__cell--fixed-right").last();
        const before = await operation.boundingBox();
        const idBefore = await row.locator("td").first().boundingBox();
        const shift = await table.evaluate(element => {
          const before = element.scrollLeft;
          element.scrollLeft = element.scrollWidth;
          return element.scrollLeft - before;
        });
        const after = await operation.boundingBox();
        const idAfter = await row.locator("td").first().boundingBox();
        assert.ok(shift > 0 && Math.abs(idBefore.x - idAfter.x - shift) < 2,
          `${kind}/${width}: content columns must move with horizontal scrolling`);
        assert.ok(Math.abs(before.x - after.x) < 2,
          `${kind}/${width}: right operations must remain fixed`);
        if (kind === "batches" && !categoryFailure) {
          const badges = card.locator(".t-table__body .resource-status-badge");
          assert.equal(await badges.count(), 2);
          assert.ok(await badges.evaluateAll(nodes => nodes.every(node => {
            const rect = node.getBoundingClientRect();
            const cell = node.closest("td");
            const middle = (rect.top + rect.bottom) / 2;
            return rect.width > 2 && [rect.left + 1, rect.right - 1].every(x =>
              cell.contains(document.elementFromPoint(x, middle)));
          })), "both batch status badges must be fully visible at the right scroll limit");
          await audit(page, `publication-batch-list-${width}-right-edge`);
        }
      }
      assert.equal(
        await page.evaluate(
          () => document.documentElement.scrollWidth > innerWidth,
        ),
        false,
      );
      assert.deepEqual(errors, []);
      await page.close();
    }
  }
  if (auditFailures.length) throw new Error(auditFailures.map(error => error.message).join("\n"));
  console.log(
    "Publication list geometry: plan/batch at 1440/1024, wider search, flush card/table, no extra divider, horizontal scroll and fixed operations PASS",
  );
} finally {
  await browser.close();
}
