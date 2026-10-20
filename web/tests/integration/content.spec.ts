import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { exerciseResponsiveUI } from "./ui-regression.flow";
async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("邮箱", { exact: true }).fill("owner@example.com");
  await page
    .getByLabel("密码", { exact: true })
    .fill("Test-owner-password-2026!");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/documents$/);
}
test("real HTTPS sessions: draft CAS, publication, proposal metadata, history and logout", async ({
  page,
  browser,
  baseURL,
}) => {
  await login(page);
  await page.setViewportSize({ width: 390, height: 844 });
  const navigationTrigger = page.getByRole("button", {
    name: "打开工作台导航",
  });
  await navigationTrigger.click();
  const navigation = page.getByRole("dialog", {
    name: "工作台导航",
    exact: true,
  });
  await expect(
    navigation.getByRole("link", { name: "文档工作区", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await page.screenshot({
    path: test.info().outputPath("mobile-navigation.png"),
  });
  const navigationAccessibility = await new AxeBuilder({ page })
    .include('[data-slot="sheet-content"]')
    .withTags(["wcag2a", "wcag2aa"])
    .analyze();
  expect(navigationAccessibility.violations).toEqual([]);
  await page.keyboard.press("Escape");
  await expect(navigation).toBeHidden();
  await expect(navigationTrigger).toBeFocused();
  await navigationTrigger.click();
  await navigation.getByRole("link", { name: "附件库", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/files$/);
  await expect(navigation).toBeHidden();
  await navigationTrigger.click();
  await navigation
    .getByRole("link", { name: "文档工作区", exact: true })
    .click();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: test.info().outputPath("mobile-workspace.png"),
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({
    path: test.info().outputPath("desktop-workspace.png"),
  });
  const cookies = await page.context().cookies();
  expect(
    cookies.find((cookie) => cookie.name === "__Host-kc_session"),
  ).toMatchObject({ httpOnly: true, secure: true, path: "/" });
  // Verify a real empty result independently of documents created by other integration cases.
  // 使用真实过滤空结果，不依赖其他集成用例是否已创建文档。
  await page
    .getByLabel("搜索标题或正文")
    .fill("no-match-empty-result-contract");
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await expect(
    page.getByText("暂无符合条件的文档。", { exact: true }),
  ).toBeVisible();
  await page.getByLabel("搜索标题或正文").fill("");
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await page.getByRole("link", { name: "新建文档" }).click();
  await page.getByLabel("标题", { exact: true }).fill("真实文档");
  await page.getByLabel("永久链接标识").fill("real-document");
  await page
    .getByRole("textbox", { name: "Markdown 正文" })
    .fill("公开正文 v1");
  await page.getByRole("button", { name: "预览", exact: true }).click();
  await expect(
    page.getByRole("region", { name: "草稿预览", exact: true }),
  ).toContainText("公开正文 v1");
  await page.getByRole("button", { name: "编辑", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Markdown 正文" })).toHaveText(
    "公开正文 v1",
  );
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/documents\/(?!new)[^/]+$/);
  const editorURL = page.url();
  await page.getByRole("button", { name: "并排", exact: true }).click();
  await expect(
    page.getByRole("region", { name: "草稿预览", exact: true }),
  ).toBeVisible();
  await page.screenshot({
    path: test.info().outputPath("desktop-document-editor.png"),
  });
  await page.getByRole("button", { name: "发布已保存版本" }).click();
  await expect(page.getByRole("status")).toHaveText("已发布保存的版本。");
  const publicBefore = await page.request.get("/docs/real-document");
  expect(publicBefore.status()).toBe(200);
  expect(await publicBefore.text()).toContain("公开正文 v1");
  const reading = await page.context().newPage();
  await reading.setViewportSize({ width: 390, height: 844 });
  await reading.goto("/");
  await reading.getByLabel("搜索公开知识").fill("no-match-public-ui-contract");
  await reading.getByRole("button", { name: "搜索", exact: true }).click();
  await expect(
    reading.getByText("暂无符合条件的公开文档。", { exact: true }),
  ).toBeVisible();
  await reading.getByRole("link", { name: "清除搜索", exact: true }).click();
  await reading.getByRole("link", { name: "真实文档", exact: true }).click();
  await expect(
    reading.getByRole("heading", { name: "真实文档", exact: true }),
  ).toBeVisible();
  expect(
    await reading.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await reading.screenshot({
    path: test.info().outputPath("mobile-public-reading.png"),
    fullPage: true,
  });
  await reading
    .getByRole("link", { name: "返回公开知识库", exact: true })
    .click();
  await expect(reading).toHaveURL(/\/$/);
  await reading.close();
  const secondContext = await browser.newContext({
    baseURL,
    ignoreHTTPSErrors: true,
  });
  const second = await secondContext.newPage();
  await login(second);
  await second.goto(editorURL);
  await expect(
    second.getByRole("textbox", { name: "Markdown 正文" }),
  ).toHaveText("公开正文 v1");
  await second
    .getByRole("textbox", { name: "Markdown 正文" })
    .fill("第二会话本地草稿");
  await page
    .getByRole("textbox", { name: "Markdown 正文" })
    .fill("第一会话私有草稿 v2");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText(
    "草稿已保存，公开快照未改变。",
  );
  await second.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(second.getByRole("main").getByRole("alert")).toContainText(
    "版本冲突",
  );
  await expect(
    second.getByRole("textbox", { name: "Markdown 正文" }),
  ).toHaveText("第二会话本地草稿");
  await second.setViewportSize({ width: 390, height: 844 });
  await second.screenshot({
    path: test.info().outputPath("mobile-document-conflict.png"),
  });
  await second.getByRole("button", { name: "打开工作台导航" }).click();
  second.once("dialog", (dialog) => dialog.dismiss());
  const guardedNavigation = second.getByRole("dialog", {
    name: "工作台导航",
    exact: true,
  });
  await guardedNavigation
    .getByRole("link", { name: "附件库", exact: true })
    .click();
  await expect(second).toHaveURL(editorURL);
  await expect(guardedNavigation).toBeVisible();
  await second.setViewportSize({ width: 1280, height: 800 });
  await expect(guardedNavigation).toBeHidden();
  await expect(
    second.getByRole("textbox", { name: "Markdown 正文" }),
  ).toHaveText("第二会话本地草稿");
  await expect(
    second
      .getByRole("navigation", { name: "工作台导航" })
      .getByRole("link", { name: "文档工作区", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  expect(
    await second.evaluate(
      () => document.documentElement.scrollHeight <= innerHeight,
    ),
  ).toBe(true);
  const publicAfter = await page.request.get("/docs/real-document");
  expect(await publicAfter.text()).not.toContain("第一会话私有草稿 v2");
  await page.getByRole("button", { name: "文档属性", exact: true }).click();
  await page.getByLabel("分类", { exact: true }).fill("审核分类");
  await page.getByLabel("标签（逗号分隔）").fill("真实标签");
  await page.getByRole("button", { name: "返回编辑", exact: true }).click();
  await page.getByRole("textbox", { name: "Markdown 正文" }).fill("提案正文");
  await page.getByRole("button", { name: "提交为提案" }).click();
  await expect(page.getByRole("status")).toHaveText(
    "提案已提交，未改变草稿或公开内容。",
  );
  // Explicitly abandon the proposal buffer before applying a server-side review.
  // 审核前显式丢弃本地提案缓冲，防止后台更新静默覆盖编辑。
  page.once("dialog", (dialog) => dialog.accept());
  await page.reload();
  await page.getByRole("button", { name: "历史与提案", exact: true }).click();
  await page
    .locator("details")
    .filter({ hasText: "待审核" })
    .locator("summary")
    .click();
  await expect(
    page.getByText("审核分类", { exact: false }).first(),
  ).toBeVisible();
  await page.getByRole("button", { name: "接受提案", exact: true }).click();
  await page
    .getByRole("dialog", { name: "历史与提案", exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: "文档属性", exact: true }).click();
  await expect(page.getByLabel("分类", { exact: true })).toHaveValue(
    "审核分类",
  );
  await expect(page.getByLabel("标签（逗号分隔）")).toHaveValue("真实标签");
  await page.getByRole("button", { name: "返回编辑", exact: true }).click();
  await page.getByRole("button", { name: "历史与提案", exact: true }).click();
  await page.getByRole("button", { name: "v1", exact: true }).click();
  await expect(
    page.getByText("历史 v1 · 编辑者", { exact: false }),
  ).toBeVisible();
  await page
    .getByRole("dialog", { name: "历史与提案", exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("button", { name: "撤回发布" }).click();
  await expect(page.getByRole("status")).toHaveText("已撤回公开发布。");
  expect((await page.request.get("/docs/real-document")).status()).toBe(404);
  await page.getByRole("button", { name: "退出登录" }).click();
  await expect(page).toHaveURL("/login");
  await page.goto(editorURL);
  await expect(
    page.getByRole("heading", { name: "请先登录", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("提案正文", { exact: true })).toHaveCount(0);
  await secondContext.close();
});
test("real organization and site writes are persisted, owner self-demotion stays forbidden", async ({
  page,
}) => {
  await login(page);
  await page.getByRole("link", { name: "组织管理", exact: true }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole("button", { name: "新建部门" }).click();
  await page.getByLabel("部门名称", { exact: true }).fill("研发部门");
  await page.getByRole("button", { name: "保存部门", exact: true }).click();
  await expect(
    page.getByText("研发部门 · 上级 根", { exact: false }),
  ).toBeVisible();
  await page.reload();
  await expect(
    page.getByText("研发部门 · 上级 根", { exact: false }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "保存角色和状态" }),
  ).toHaveCount(0);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({
    path: test.info().outputPath("desktop-organization.png"),
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole("link", { name: "部门", exact: true }).click();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: test.info().outputPath("mobile-organization.png"),
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole("link", { name: "站点设置", exact: true }).click();
  await page.getByLabel("站点标题").fill("真实知识站");
  await page.getByLabel("站点描述").fill("持久站点描述");
  await page.getByRole("button", { name: "保存站点" }).click();
  await expect(page.getByRole("status")).toHaveText("站点设置已保存。");
  await page.reload();
  await expect(page.getByLabel("站点标题")).toHaveValue("真实知识站");
  const response = await page.request.get("/");
  expect(await response.text()).toContain("真实知识站");
  await exerciseResponsiveUI(page);
});
