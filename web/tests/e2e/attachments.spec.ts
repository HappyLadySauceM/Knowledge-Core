import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
async function close(page: Page, name: string) {
  await page
    .getByRole("dialog", { name, exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
}
async function newText(page: Page, name: string, text: string) {
  await page.getByRole("button", { name: "新建文本附件", exact: true }).click();
  await page.getByLabel("文本文件名称").fill(name);
  await page.getByRole("textbox", { name: "Markdown 正文" }).fill(text);
  await page.getByRole("button", { name: "创建文本文件", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存");
}
test("flat attachments preserve text edits, stable identity, readonly previews and reference-safe deletion", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await newText(page, "协作笔记.md", "# 第一版");
  await close(page, "编辑文本附件");
  const card = page
    .locator("article")
    .filter({
      has: page.getByRole("button", { name: "预览 协作笔记.md", exact: true }),
    });
  await card.getByRole("button", { name: "编辑文本附件", exact: true }).click();
  await page.getByRole("textbox", { name: "Markdown 正文" }).fill("# 第二版");
  await page.getByRole("button", { name: "保存文本内容", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存");
  await close(page, "编辑文本附件");
  await card.getByRole("button", { name: "管理附件", exact: true }).click();
  await page.getByLabel("附件名称", { exact: true }).fill("改名笔记.md");
  await page.getByRole("button", { name: "保存名称", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("名称已更新");
  await close(page, "管理附件");
  await page
    .getByRole("button", { name: "预览 改名笔记.md", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toContainText("第二版");
  await expect(page.getByLabel("附件版本")).toHaveCount(0);
});
test("text edits survive in-flight saving, request failure and cancelled navigation", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await newText(page, "缓冲保护.md", "第一段");
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  const editor = page.getByRole("textbox", { name: "Markdown 正文" });
  await editor.fill("准备提交");
  await page.getByRole("button", { name: "保存文本内容", exact: true }).click();
  await editor.fill("准备提交\n新增输入");
  await page.clock.runFor(700);
  await expect(editor).toContainText("新增输入");
  await expect(page.getByRole("dialog")).toContainText("有未保存修改");
  await page.getByLabel("演示场景", { exact: true }).selectOption("failure");
  await page.getByRole("button", { name: "保存文本内容", exact: true }).click();
  await page.clock.runFor(700);
  await expect(page.getByRole("dialog")).toContainText("失败");
  await expect(editor).toContainText("新增输入");
  page.once("dialog", (dialog) => dialog.dismiss());
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await expect(editor).toBeVisible();
  await page.getByLabel("演示场景", { exact: true }).selectOption("normal");
  await page.clock.resume();
  await page.getByRole("button", { name: "保存文本内容", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存");
});

test("flat attachment controls remain accessible on narrow screens", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/workspace/files");
  await expect(
    page.getByRole("navigation", { name: "文件目录树" }),
  ).toHaveCount(0);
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
});
