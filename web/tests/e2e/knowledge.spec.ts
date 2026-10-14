import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { readFileSync } from "node:fs";
import { FIRST_ID } from "../../src/lib/demo/fixtures";

test("an Agent edits the draft while the public document stays on its published version", async ({
  page,
}) => {
  await page.goto("/workspace/ai");
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await page
    .getByRole("textbox", { name: "任务标题" })
    .fill("直接编辑知识文档");
  await page
    .getByRole("textbox", { name: "任务说明" })
    .fill("增加知识库协作的具体例子");
  await expect(page.getByLabel("结果提交方式", { exact: true })).toHaveValue(
    "edit",
  );
  await page.getByRole("button", { name: "确认分派" }).click();
  await page.getByRole("link", { name: "查看已分派任务" }).click();
  await page.getByRole("button", { name: /直接编辑知识文档/ }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存文档草稿新版本");
  await page.getByRole("button", { name: "使用资料", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText(
    "让知识流动，而不只是被存储",
  );
  await page.getByRole("link", { name: "查看文档／提案" }).click();
  await expect(page.getByText("已保存 v24", { exact: true })).toBeVisible();
  await expect(page.getByText(/Agent 直接编辑/)).toBeVisible();
  await expect(
    page.getByRole("textbox", { name: "Markdown 正文" }),
  ).toContainText("增加知识库协作");
  await page.getByRole("link", { name: "查看公开知识库", exact: true }).click();
  await page
    .getByRole("textbox", { name: "搜索文档", exact: true })
    .fill("让知识流动");
  await page
    .getByRole("link", { name: /让知识流动，而不只是被存储/ })
    .first()
    .click();
  await expect(
    page.getByText("增加知识库协作的具体例子", { exact: true }),
  ).toHaveCount(0);
});

test("conflicting work retains its diff and a retry remains part of the same task", async ({
  page,
}) => {
  await page.goto("/workspace/ai");
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await page.getByRole("textbox", { name: "任务标题" }).fill("冲突案例任务");
  await page
    .getByRole("textbox", { name: "任务说明" })
    .fill("保留 Agent 的生成结果");
  await page.getByRole("button", { name: "确认分派" }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("link", { name: "文档工作区", exact: true }).click();
  await page.locator(`a[href="/workspace/documents/${FIRST_ID}"]`).click();
  await expect(
    page.getByRole("status", { name: "正在加载", exact: true }),
  ).toBeVisible();
  await page.clock.runFor(400);
  await page
    .getByRole("textbox", { name: "文档标题" })
    .fill("用户先编辑的文档");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await page.clock.runFor(600);
  await expect(page.getByText("已保存 v24", { exact: true })).toBeVisible();
  await page.clock.runFor(2000);
  await page.getByRole("link", { name: "任务管理", exact: true }).click();
  await page.getByRole("button", { name: /冲突案例任务/ }).click();
  await expect(page.getByRole("dialog")).toContainText("未覆盖草稿");
  await page.getByRole("button", { name: "修改结果", exact: true }).click();
  await expect(page.getByRole("dialog").locator(".cm-mergeView")).toBeVisible();
  await page.getByRole("button", { name: "转为修改提案", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已转为修改提案");
  await page.getByRole("button", { name: "重试任务", exact: true }).click();
  await page.clock.runFor(2000);
  await expect(
    page.getByLabel("执行记录", { exact: true }).locator("option"),
  ).toHaveCount(2);
  await expect(page.getByLabel("执行记录", { exact: true })).toContainText(
    "第 2 次 · 执行成功",
  );
  await page.getByRole("link", { name: "查看文档／提案" }).click();
  await expect(
    page.getByRole("status", { name: "正在加载", exact: true }),
  ).toBeVisible();
  await page.clock.runFor(400);
  await expect(page.getByText("已保存 v25", { exact: true })).toBeVisible();
});

test("board columns and task details use the latest attempt", async ({
  page,
}) => {
  await page.goto("/workspace/ai/tasks");
  await page.getByRole("button", { name: "状态看板", exact: true }).click();
  await expect(
    page
      .getByRole("region", { name: "已结束", exact: true })
      .getByRole("button", { name: /整理文档协作案例/ }),
  ).toBeVisible();
  await page
    .getByRole("region", { name: "待处理", exact: true })
    .getByRole("button", { name: /核对论证与表达/ })
    .click();
  await page.getByRole("button", { name: "重试任务", exact: true }).click();
  await expect(
    page.getByLabel("执行记录", { exact: true }).locator("option"),
  ).toHaveCount(2);
  await expect(page.getByRole("dialog")).toContainText("已提交修改提案");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await expect(
    page
      .getByRole("region", { name: "已结束", exact: true })
      .getByRole("button", { name: /核对论证与表达/ }),
  ).toBeVisible();
  await page.getByRole("button", { name: "任务列表", exact: true }).click();
  await expect(
    page.getByRole("button", { name: /核对论证与表达/ }),
  ).toContainText("2 次执行");
});

test("schedules record overlap skips and pause future triggers without cancelling a run", async ({
  page,
}) => {
  await page.goto("/workspace/ai/tasks");
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  await page.getByRole("button", { name: "定时计划", exact: true }).click();
  await page.getByRole("button", { name: "模拟触发", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: "模拟触发", exact: true }).click();
  await page.getByRole("button", { name: "触发历史", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("同计划已有未结束执行");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: "暂停计划", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "模拟触发", exact: true }),
  ).toBeDisabled();
  await page.clock.runFor(2200);
  await page.getByRole("button", { name: "任务列表", exact: true }).click();
  await page.getByLabel("任务来源", { exact: true }).selectOption("schedule");
  await expect(
    page.getByRole("button", { name: /每日整理知识文档/ }),
  ).toContainText("执行成功");
});

test("weekly and one-time plans are editable and one-time triggers disable the plan", async ({
  page,
}) => {
  await page.goto("/workspace/ai/tasks");
  await page.getByRole("button", { name: "新建计划", exact: true }).click();
  await page.getByRole("textbox", { name: "计划名称" }).fill("每周校对计划");
  await page.getByLabel("重复方式", { exact: true }).selectOption("weekly");
  await page.getByLabel("执行星期", { exact: true }).selectOption("1");
  await page.getByRole("textbox", { name: "任务标题" }).fill("周一整理草稿");
  await page
    .getByRole("textbox", { name: "任务说明" })
    .fill("总结本周的知识笔记");
  await page.getByRole("button", { name: "保存计划", exact: true }).click();
  const card = page.locator("section").filter({
    has: page.getByRole("heading", { name: "每周校对计划", exact: true }),
  });
  await expect(card).toContainText("星期一 09:00");
  await card.getByRole("button", { name: "编辑计划" }).click();
  await page.getByLabel("重复方式", { exact: true }).selectOption("once");
  await page.getByLabel("执行日期", { exact: true }).fill("2027-12-01");
  await page.getByRole("button", { name: "保存计划", exact: true }).click();
  await card.getByRole("button", { name: "模拟触发" }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await expect(card.getByRole("button", { name: "模拟触发" })).toBeDisabled();
});

test("attachment tasks generate reviewable results and explicitly import them without sandbox settings", async ({
  page,
}) => {
  await page.goto("/workspace/ai/tasks");
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await page.getByLabel("任务标题", { exact: true }).fill("整理附件资料");
  await page.getByLabel("任务说明", { exact: true }).fill("生成整理结果附件");
  await page
    .getByLabel("负责 Agent", { exact: true })
    .selectOption("agent-writer");
  await page.getByLabel("任务类型", { exact: true }).selectOption("attachment");
  await page.getByLabel("生成附件名称", { exact: true }).fill("整理结果.md");
  await expect(page.getByLabel("命令沙箱", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "确认分派", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: /整理附件资料/ }).click();
  await expect(page.getByRole("dialog")).toContainText("已生成附件");
  await page.getByRole("button", { name: "修改结果", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("整理结果.md");
  await page.getByRole("button", { name: "导入附件", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "导入附件", exact: true }),
  ).toBeDisabled();
});

test("attachment replacements update the content shown by a published document", async ({
  page,
}) => {
  await page.goto(`/workspace/documents/${FIRST_ID}`);
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "让知识流动，而不只是被存储",
  );
  await page.getByRole("button", { name: "插入素材", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: /知识流动.png/ })
    .click();
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByText("已保存 v24", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "发布", exact: true }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "已发布当前" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "附件库", exact: true }).click();
  await page
    .locator('article[data-asset-id="asset-cover"]')
    .getByRole("button", { name: "管理附件", exact: true })
    .click();
  await page.getByLabel("选择覆盖文件").setInputFiles({
    name: "新版封面.png",
    mimeType: "image/png",
    buffer: readFileSync("public/demo-logo.png"),
  });
  await expect(page.getByRole("dialog")).toContainText("文件已覆盖");
  await expect(page.getByLabel("附件版本")).toHaveCount(0);
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("link", { name: "查看公开知识库", exact: true }).click();
  await page
    .getByRole("textbox", { name: "搜索文档", exact: true })
    .fill("让知识流动");
  await page
    .getByRole("link", { name: /让知识流动，而不只是被存储/ })
    .first()
    .click();
  await expect(
    page.getByRole("img", { name: "知识流动.png", exact: true }),
  ).toHaveAttribute("src", /^blob:/);
});

test("task board, schedules and task forms fit narrow screens and have accessible controls", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/workspace/ai/tasks");
  for (const name of ["任务列表", "状态看板", "定时计划"]) {
    await page.getByRole("button", { name, exact: true }).click();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth + 1,
      ),
    ).toBe(true);
    expect(
      (
        await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
          .analyze()
      ).violations,
    ).toEqual([]);
  }
  await page.getByRole("button", { name: "新建计划", exact: true }).click();
  expect(
    (
      await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze()
    ).violations,
  ).toEqual([]);
});

test("obsolete article and post preview routes are removed", async ({
  page,
}) => {
  expect((await page.goto("/workspace/articles"))?.status()).toBe(404);
  expect((await page.goto("/posts/knowledge-in-motion"))?.status()).toBe(404);
  expect((await page.goto("/docs/knowledge-in-motion"))?.status()).toBe(200);
});

test("explicit task publication updates the public snapshot and metadata", async ({
  page,
}) => {
  await page.goto("/workspace/ai/tasks");
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await page.getByLabel("任务标题", { exact: true }).fill("发布分类整理");
  await page.getByLabel("任务说明", { exact: true }).fill("整理分类与标签");
  await page
    .getByLabel("负责 Agent", { exact: true })
    .selectOption("agent-writer");
  await page.getByLabel("目标文档", { exact: true }).selectOption(FIRST_ID);
  await page.getByLabel("文档操作", { exact: true }).selectOption("metadata");
  await page.getByLabel("分类", { exact: true }).fill("知识协作");
  await page
    .getByLabel("标签（逗号分隔）", { exact: true })
    .fill("Agent,知识库");
  await page
    .getByLabel("结果提交方式", { exact: true })
    .selectOption("publish");
  await page.getByRole("button", { name: "确认分派", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: /发布分类整理/ }).click();
  await expect(page.getByRole("dialog")).toContainText("保存并发布");
  await page.getByRole("button", { name: "修改结果", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已发布 v24");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("link", { name: "查看公开知识库", exact: true }).click();
  await page
    .getByRole("textbox", { name: "搜索文档", exact: true })
    .fill("让知识流动");
  await page
    .getByRole("link", { name: /让知识流动，而不只是被存储/ })
    .first()
    .click();
  await expect(page).toHaveURL(/\/docs\/knowledge-in-motion$/);
  await expect(
    page.getByRole("main").getByText("知识协作", { exact: true }).first(),
  ).toBeVisible();
});
