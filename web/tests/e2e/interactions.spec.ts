import { test, expect, type Page } from "@playwright/test";
import { FIRST_ID } from "../../src/lib/demo/fixtures";
import AxeBuilder from "@axe-core/playwright";

const editorPath = `/workspace/documents/${FIRST_ID}`;
test("browser-back and reload preserve input when leaving is cancelled", async ({
  page,
}) => {
  await page.goto("/workspace/documents");
  await page.locator(`a[href="${editorPath}"]`).click();
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "让知识流动，而不只是被存储",
  );
  await page
    .getByRole("textbox", { name: "文档标题" })
    .fill("浏览器后退也要保留");
  const firstDialog = page.waitForEvent("dialog", { timeout: 2500 });
  const back = page.goBack({ timeout: 2500 }).catch((error) => {
    if (!/ERR_ABORTED|Timeout/.test(String(error))) throw error;
  });
  const dialog = await firstDialog;
  expect(dialog.type()).toBe("confirm");
  await dialog.dismiss();
  await back;
  await expect(page).toHaveURL(new RegExp(FIRST_ID));
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "浏览器后退也要保留",
  );
  const reloadDialog = page.waitForEvent("dialog", { timeout: 2500 });
  const reload = page.reload({ timeout: 2500 }).catch((error) => {
    if (!/ERR_ABORTED|Timeout/.test(String(error))) throw error;
  });
  const warning = await reloadDialog;
  expect(warning.type()).toBe("beforeunload");
  await warning.dismiss();
  await reload;
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "浏览器后退也要保留",
  );
});
async function openEditor(page: Page) {
  await page.goto(editorPath);
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "让知识流动，而不只是被存储",
  );
  await expect(
    page.getByRole("textbox", { name: "Markdown 正文" }),
  ).toBeVisible();
}

test("a cancelled older document read cannot replace a later selection", async ({
  page,
}) => {
  await page.goto("/workspace/documents");
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  await page.locator(`a[href="${editorPath}"]`).click();
  await expect(page).toHaveURL(new RegExp(FIRST_ID));
  await page.getByRole("link", { name: "返回文档列表" }).click();
  const second = "30000000-0000-4000-8000-000000000002";
  await page.locator(`a[href="/workspace/documents/${second}"]`).click();
  await expect(page).toHaveURL(new RegExp(second));
  await page.clock.runFor(1000);
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "把一次技术讨论写成可复用的经验",
  );
  await page.clock.runFor(1000);
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "把一次技术讨论写成可复用的经验",
  );
});
test("mobile drawers, single-column differences and keyboard focus remain usable", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark" });
  await openEditor(page);
  await page.getByRole("button", { name: "展开辅助面板" }).click();
  await page.getByRole("tab", { name: "提案", exact: true }).click();
  await page
    .getByRole("button", { name: /查看差异与审核/ })
    .first()
    .click();
  await expect(page.getByLabel("提案版本差异")).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth + 1,
    ),
  ).toBe(false);
  const scan = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  expect(scan.violations.map((v) => v.id)).toEqual([]);
  await page
    .getByRole("dialog")
    .last()
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "打开导航" }).click();
  await expect(
    page.getByRole("dialog").getByRole("link", { name: "文档工作区" }),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByRole("textbox", { name: "文档标题" }).focus();
  expect(
    await page
      .getByRole("textbox", { name: "文档标题" })
      .evaluate((el) => getComputedStyle(el).outlineStyle),
  ).not.toBe("none");
});
test("code copying exposes an explicit success state", async ({
  page,
  context,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/docs/knowledge-in-motion");
  await page.getByRole("button", { name: "复制代码" }).click();
  await expect(page.getByRole("button", { name: "复制代码" })).toContainText(
    "已复制",
  );
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain(
    "type Document struct",
  );
});

test("search, category and pagination work across both indexes", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page.getByRole("navigation", { name: "分页" })).toContainText(
    "第 1 / 2 页",
  );
  await page.getByRole("button", { name: "下一页", exact: true }).click();
  await expect(page.getByRole("navigation", { name: "分页" })).toContainText(
    "第 2 / 2 页",
  );
  await page
    .getByRole("textbox", { name: "搜索文档", exact: true })
    .fill("技术讨论");
  await expect(page.getByRole("navigation", { name: "分页" })).toContainText(
    "共 1 篇",
  );
  await page
    .getByRole("textbox", { name: "搜索文档", exact: true })
    .fill("不存在的关键词");
  await expect(page.getByText("没有找到匹配的文档")).toBeVisible();
  await page.getByRole("link", { name: /创作空间/ }).click();
  await page.getByRole("button", { name: "下一页", exact: true }).click();
  await expect(page.getByRole("navigation", { name: "分页" })).toContainText(
    "第 2 / 4 页",
  );
  await page
    .getByRole("textbox", { name: "搜索工作区文档" })
    .fill("没有这个标题");
  await expect(page.getByText("没有找到这篇文档")).toBeVisible();
});
test("live preview is inert and toolbar inserts Markdown", async ({ page }) => {
  await openEditor(page);
  await page
    .getByRole("textbox", { name: "Markdown 正文" })
    .fill(
      "## 浏览器预览\n\n<script>window.unsafe=true</script>\n\n[危险](javascript:alert(1))",
    );
  await expect(page.getByRole("heading", { name: "浏览器预览" })).toBeVisible();
  expect(
    await page.evaluate(() => Reflect.get(window, "unsafe")),
  ).toBeUndefined();
  await page.getByRole("button", { name: "插入加粗" }).click();
  await expect(
    page.getByRole("textbox", { name: "Markdown 正文" }),
  ).toContainText("**");
  await expect(
    page.getByRole("button", { name: "发布", exact: true }),
  ).toBeDisabled();
});
test("saving preserves edits made while a write is pending", async ({
  page,
}) => {
  await openEditor(page);
  const body = page.getByRole("textbox", { name: "Markdown 正文" });
  await body.fill("submitted draft");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByText("正在保存操作…")).toBeVisible();
  await body.fill("typed during save");
  await expect(
    page.getByRole("status").filter({ hasText: "新增" }),
  ).toBeVisible();
  await expect(body).toHaveText("typed during save");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByText("已保存 v25", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "查看公开知识库" }).click();
  await page.getByRole("link", { name: /精选阅读/ }).click();
  await expect(page.getByText("已发布 v18", { exact: true })).toBeVisible();
  await expect(page.locator("article")).not.toContainText("typed during save");
});
test("conflicts and failures preserve input, cancelled navigation stays put", async ({
  page,
}) => {
  await openEditor(page);
  await page.getByRole("textbox", { name: "文档标题" }).fill("保留我的编辑");
  await page.getByLabel("演示场景", {exact:true}).selectOption("conflict");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(
    page.getByRole("alert").filter({ hasText: "版本" }),
  ).toContainText("版本");
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "保留我的编辑",
  );
  await page.getByLabel("演示场景", {exact:true}).selectOption("failure");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(
    page.getByRole("alert").filter({ hasText: "失败" }),
  ).toContainText("失败");
  page.once("dialog", (dialog) => dialog.dismiss());
  await page.getByRole("link", { name: "返回文档列表" }).click();
  await expect(page).toHaveURL(new RegExp(FIRST_ID));
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "保留我的编辑",
  );
});
test("reject needs a reason and persists review without changing the draft", async ({
  page,
}) => {
  await openEditor(page);
  await page.getByRole("tab", { name: "提案", exact: true }).click();
  await page
    .getByRole("button", { name: /查看差异与审核/ })
    .first()
    .click();
  await expect(page.getByLabel("提案版本差异")).toBeVisible();
  await page.getByRole("button", { name: "驳回提案", exact: true }).click();
  await expect(page.getByText("请填写驳回理由。")).toBeVisible();
  await page
    .getByRole("textbox", { name: "驳回理由" })
    .fill("需要一个具体例子");
  await page.getByRole("button", { name: "驳回提案", exact: true }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "已驳回" }),
  ).toBeVisible();
  await expect(page.getByText("已保存 v23", { exact: true })).toBeVisible();
  await page
    .getByRole("button", { name: /查看差异与审核/ })
    .first()
    .click();
  await expect(page.getByText("驳回理由：需要一个具体例子")).toBeVisible();
});
test("stale proposals cannot be accepted; fresh proposals create a new draft", async ({
  page,
}) => {
  await openEditor(page);
  await page.getByRole("tab", { name: "提案", exact: true }).click();
  await page
    .getByRole("button", { name: /查看差异与审核/ })
    .nth(1)
    .click();
  await page.getByRole("button", { name: "接受提案", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("基础版本");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page
    .getByRole("button", { name: /查看差异与审核/ })
    .first()
    .click();
  await page.getByRole("button", { name: "接受提案", exact: true }).click();
  await expect(page.getByText("已保存 v24", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "属性", exact: true }).click();
  await expect(page.getByText("公开版本 v18", { exact: false })).toBeVisible();
});
test("history is paginated and viewing it does not replace unsaved input", async ({
  page,
}) => {
  await openEditor(page);
  await page.getByRole("textbox", { name: "文档标题" }).fill("未保存的标题");
  await page.getByRole("tab", { name: "历史", exact: true }).click();
  for (let i = 0; i < 4; i++)
    await page.getByRole("button", { name: "历史下一页" }).click();
  await page.getByRole("button", { name: "查看版本 v1", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "版本 v1 · 只读历史" }),
  ).toBeVisible();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "未保存的标题",
  );
});
test("new documents are shared in memory, publish and withdraw affect the blog", async ({
  page,
}) => {
  await page.goto("/workspace/documents/new");
  await page
    .getByRole("textbox", { name: "文档标题" })
    .fill("浏览器创建的文档");
  await page.getByRole("textbox", { name: "链接名称" }).fill("browser-created");
  await page
    .getByRole("textbox", { name: "Markdown 正文" })
    .fill("new public document");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByText("已保存 v1", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "发布", exact: true }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "已发布当前" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "查看公开知识库" }).click();
  await page
    .getByRole("textbox", { name: "搜索文档", exact: true })
    .fill("浏览器创建");
  await page.getByRole("link", { name: /浏览器创建的文档/ }).click();
  await expect(
    page.getByText("new public document", { exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: /创作空间/ }).click();
  await page.getByRole("link", { name: /浏览器创建的文档/ }).click();
  await expect(page.getByRole("textbox", { name: "文档标题" })).toHaveValue(
    "浏览器创建的文档",
  );
  await page.getByRole("button", { name: "撤回公开发布" }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "已撤回" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "查看公开知识库" }).click();
  await page
    .getByRole("textbox", { name: "搜索文档", exact: true })
    .fill("浏览器创建");
  await expect(page.getByText("没有找到匹配的文档")).toBeVisible();
  await page.reload();
  await expect(page.getByRole("navigation", { name: "分页" })).toContainText(
    "共 16 篇",
  );
});
test("theme persists and empty, loading and forbidden cases are reviewable", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("button", { name: "切换主题" }).click();
  await page.getByRole("menuitem", { name: "深色", exact: true }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.reload();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.getByLabel("演示场景", {exact:true}).selectOption("empty");
  await expect(page.getByText("这里等待第一篇文档")).toBeVisible();
  await page.getByLabel("演示场景", {exact:true}).selectOption("loading");
  await expect(page.getByRole("status", { name: "正在加载" })).toBeVisible();
  await page.getByLabel("演示场景", {exact:true}).selectOption("forbidden");
  await expect(page.getByText("你暂时没有访问权限")).toBeVisible();
  await page.getByRole("button", { name: "返回正常场景" }).click();
  await expect(page.getByRole("navigation", { name: "分页" })).toBeVisible();
});
