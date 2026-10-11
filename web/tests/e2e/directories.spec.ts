import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

async function browse(page: Page, name: string) {
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name, exact: true })
    .click();
}
async function close(page: Page, name: string) {
  await page
    .getByRole("dialog", { name, exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
}
async function newText(page: Page, name: string, body: string) {
  await page.getByRole("button", { name: "新建文件", exact: true }).click();
  await page.getByRole("textbox", { name: "文本文件名称" }).fill(name);
  await page.getByRole("textbox", { name: "Markdown 正文" }).fill(body);
  await page.getByRole("button", { name: "创建文本文件", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存");
}

test("directories navigate files and text editing overwrites content without attachment history", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await newText(page, "协作笔记.md", "# 第一版");
  await close(page, "编辑文本附件");
  const card = page.getByRole("button", { name: /协作笔记.md/ }).locator("..");
  await card.getByRole("button", { name: "文件操作菜单", exact: true }).click();
  await page
    .getByRole("menuitem", { name: "编辑文本附件", exact: true })
    .click();
  await page.getByRole("textbox", { name: "Markdown 正文" }).fill("# 第二版");
  await page.getByRole("button", { name: "保存文本内容", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存");
  await close(page, "编辑文本附件");
  await page.getByRole("button", { name: /协作笔记.md/ }).click();
  await expect(page.getByRole("dialog")).toContainText("第二版");
  await expect(page.getByLabel("附件版本")).toHaveCount(0);
  await close(page, "协作笔记.md");
  await card.getByRole("button", { name: "文件操作菜单", exact: true }).click();
  await page.getByRole("menuitem", { name: "重命名或移动文件" }).click();
  await page.getByRole("textbox", { name: "文件名称" }).fill("改名笔记.md");
  await page
    .getByLabel("所属文件夹", { exact: true })
    .selectOption("attachment");
  await page.getByRole("button", { name: "保存文件信息", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("操作已完成");
  await close(page, "管理文件");
  await browse(page, "attachment");
  await expect(page.getByRole("button", { name: /改名笔记.md/ })).toBeVisible();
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

test("nonempty directory deletion shows impact and removes the whole subtree", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await page.getByRole("button", { name: "新建文件夹", exact: true }).click();
  await page.getByRole("textbox", { name: "文件夹名称" }).fill("可删除目录");
  await page.getByRole("button", { name: "保存文件夹", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await browse(page, "可删除目录");
  await newText(page, "测试.txt", "可删除文本");
  await close(page, "编辑文本附件");
  await page.getByRole("button", { name: "管理文件夹", exact: true }).click();
  await page.getByRole("button", { name: "删除文件夹", exact: true }).click();
  await expect(
    page.getByRole("dialog", { name: "确认删除目录内容" }),
  ).toContainText("1 个目录、1 个文件");
  await expect(
    page.getByRole("dialog", { name: "确认删除目录内容" }),
  ).toContainText("测试.txt");
  await page
    .getByRole("button", { name: "确认删除全部目标", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page
      .getByRole("navigation", { name: "文件目录树" })
      .getByRole("button", { name: "可删除目录", exact: true }),
  ).toHaveCount(0);
});

test("directory names share a namespace and subtree moves are rejected", async ({
  page,
}) => {
  await page.goto("/workspace/files");
  await browse(page, "写作资料");
  await newText(page, "占位.md", "# 占位");
  await close(page, "编辑文本附件");
  await page.getByRole("button", { name: "新建文件夹", exact: true }).click();
  await page.getByRole("textbox", { name: "文件夹名称" }).fill("占位.md");
  await page.getByRole("button", { name: "保存文件夹", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("同名");
  await page.getByRole("textbox", { name: "文件夹名称" }).fill("子目录");
  await page.getByRole("button", { name: "保存文件夹", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "管理文件夹", exact: true }).click();
  await page
    .getByLabel("父文件夹", { exact: true })
    .selectOption({ label: "/documents/写作资料/子目录/" });
  await page.getByRole("button", { name: "保存文件夹", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("子文件夹");
});

test("retained sandbox directories link tasks, stay read-only and can be manually cleaned", async ({
  page,
}) => {
  page.on("dialog", (dialog) => dialog.accept());
  await page.goto("/workspace/ai/tasks");
  await page.getByRole("button", { name: "分派任务", exact: true }).click();
  await page.getByRole("textbox", { name: "任务标题" }).fill("保留目录任务");
  await page
    .getByRole("textbox", { name: "任务说明" })
    .fill("检查工作副本的生命周期");
  await page
    .getByLabel("工作目录保留策略", { exact: true })
    .selectOption("retain");
  await page.getByRole("button", { name: "确认分派", exact: true }).click();
  await page.getByRole("link", { name: "查看已分派任务" }).click();
  await page.getByRole("button", { name: /保留目录任务/ }).click();
  await expect(page.getByRole("dialog")).toContainText("已保存文档草稿新版本");
  await page.getByRole("button", { name: "工作副本", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已保留");
  await page
    .getByRole("link", { name: "在文件管理中打开", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "新建文件", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByText("受控工作副本（只读）", { exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "查看任务详情", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("保留目录任务");
  await page.getByRole("button", { name: "工作副本", exact: true }).click();
  await page.getByRole("button", { name: "清理工作目录", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已清理");
  await page.getByRole("button", { name: "修改结果", exact: true }).click();
  await expect(page.getByRole("dialog").locator(".cm-mergeView")).toBeVisible();
});

test("abnormal sandboxes stay available for inspection and narrow layouts remain accessible", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/workspace/files?folder=directory-run-failed");
  await expect(
    page.getByText("异常暂留", { exact: false }).first(),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "添加文件", exact: true }),
  ).toBeDisabled();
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
  await page.getByRole("button", { name: "打开目录", exact: true }).click();
  await page
    .getByRole("navigation", { name: "文件目录树" })
    .getByRole("button", { name: "documents", exact: true })
    .click();
  await page.getByRole("button", { name: "新建文件", exact: true }).click();
  await expect(
    page.getByRole("textbox", { name: "Markdown 正文" }),
  ).toBeVisible();
  expect(
    (
      await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze()
    ).violations,
  ).toEqual([]);
});
