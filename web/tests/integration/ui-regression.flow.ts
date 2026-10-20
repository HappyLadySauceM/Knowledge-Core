import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

// Share the authenticated real backend case; do not add logins or weaken its rate limit.
// 复用已认证的真实后端用例，不新增登录或放宽登录限流。
export async function exerciseResponsiveUI(page: Page) {
  const orgs = (await (await page.request.get("/api/v1/organizations")).json())
    .data;
  const prefix = `/api/v1/organizations/${orgs[0].id}`;
  const token = (await (await page.request.get("/api/v1/auth/csrf")).json())
    .data.token;
  const headers = { Origin: new URL(page.url()).origin, "X-CSRF-Token": token };
  const me = (await (await page.request.get("/api/v1/users/me")).json()).data;
  const groupResponse = await page.request.post(prefix + "/groups", {
    headers,
    data: {
      name: "界面长群名 " + "reading-room-".repeat(6),
      participants: [{ id: me.id, kind: "human" }],
    },
  });
  expect(groupResponse.status()).toBe(200);
  const group = (await groupResponse.json()).data;
  expect(
    (
      await page.request.post(`${prefix}/groups/${group.id}/messages`, {
        headers,
        data: {
          body: "真实长消息阅读与换行。".repeat(40),
          references: [],
          mentions: [],
        },
      })
    ).status(),
  ).toBe(200);
  const created = await page.request.post(prefix + "/articles", {
    headers,
    data: {
      title: "长标题阅读验收 " + "reading-layout-".repeat(8),
      slug: "ui-responsive-reading",
      body:
        "# 阅读与长内容\n\n" +
        "这是一段真实发布的阅读验收正文。".repeat(10) +
        "\n\n| 列一 | 列二 | 列三 |\n| --- | --- | --- |\n| 长内容 | " +
        "unbroken".repeat(24) +
        " | 正文 |\n\n```text\n" +
        "long-code-".repeat(30) +
        "\n```",
      category: "界面验收",
      tags: ["长内容"],
      visibility: "organization",
    },
  });
  expect(created.status()).toBe(201);
  const article = (await created.json()).data;
  expect(
    (
      await page.request.post(`${prefix}/articles/${article.id}/publish`, {
        headers,
        data: { expected_revision: article.revision },
      })
    ).status(),
  ).toBe(200);
  const routes = [
    ["public", "/"],
    ["reading", "/docs/ui-responsive-reading"],
    ["documents", "/workspace/documents"],
    ["editor", `/workspace/documents/${article.id}`],
    ["chat", "/workspace/ai"],
    ["tasks", "/workspace/ai/tasks"],
    ["knowledge", "/workspace/knowledge"],
    ["agents", "/workspace/ai/agents"],
    ["files", "/workspace/files"],
    ["organization", "/workspace/organization"],
    ["site", "/workspace/settings/site"],
  ];
  for (const variant of [
    { width: 1280, height: 800, theme: "light", label: "desktop-light" },
    { width: 360, height: 800, theme: "dark", label: "mobile-dark" },
  ]) {
    await page.setViewportSize({
      width: variant.width,
      height: variant.height,
    });
    await page.goto("/workspace/documents");
    await page.getByRole("button", { name: "切换主题", exact: true }).click();
    await page
      .getByRole("menuitem", {
        name: variant.theme === "dark" ? "深色" : "浅色",
        exact: true,
      })
      .click();
    await expect(page.locator("html")).toHaveClass(new RegExp(variant.theme));
    for (const [name, path] of routes) {
      await page.goto(path);
      await expect(
        page.getByRole("heading", { level: 1 }).first(),
      ).toBeVisible();
      if (name === "chat") {
        if (variant.width < 1024)
          await page
            .getByRole("button", { name: "群聊列表", exact: true })
            .click();
        await page
          .locator('[aria-label="可读群聊"]')
          .getByRole("button", { name: /^界面长群名/ })
          .click();
        await expect(
          page.getByRole("textbox", { name: "消息", exact: true }),
        ).toBeVisible();
      }
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
        `${variant.label} ${name} page width`,
      ).toBe(true);
      if (name === "reading") {
        const code = page.getByRole("region", { name: "代码块", exact: true });
        await code.focus();
        await code.press("ArrowRight");
        await expect
          .poll(() => code.evaluate((node) => node.scrollLeft))
          .toBeGreaterThan(0);
        if (variant.width < 512) {
          const table = page.getByRole("region", {
            name: "表格横向滚动",
            exact: true,
          });
          await table.focus();
          await table.press("ArrowRight");
          await expect
            .poll(() => table.evaluate((node) => node.scrollLeft))
            .toBeGreaterThan(0);
        }
        await page.screenshot({
          path: test.info().outputPath(`${variant.label}-reading-scroll.png`),
        });
        await page.evaluate(() => window.scrollTo(0, 0));
      }
      if (["reading", "editor", "chat"].includes(name)) {
        const result = await new AxeBuilder({ page }).analyze();
        expect(
          result.violations.filter(
            (v) => v.impact === "serious" || v.impact === "critical",
          ),
          `${variant.label} ${name} accessibility`,
        ).toEqual([]);
      }
      await page.screenshot({
        path: test.info().outputPath(`${variant.label}-${name}.png`),
      });
    }
  }
  await page.getByRole("button", { name: "切换主题", exact: true }).click();
  await page.getByRole("menuitem", { name: "跟随系统", exact: true }).click();
  await page.setViewportSize({ width: 1440, height: 1000 });
  const anonymous = await page
    .context()
    .browser()!
    .newContext({
      ignoreHTTPSErrors: true,
      viewport: { width: 360, height: 800 },
      colorScheme: "dark",
      reducedMotion: "reduce",
    });
  try {
    const login = await anonymous.newPage();
    const siteResponse = login.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === "/api/v1/blog/site" &&
        response.status() === 200,
    );
    await login.goto(new URL("/login", page.url()).href);
    await expect(login.getByLabel("邮箱", { exact: true })).toBeVisible();
    const site = (await (await siteResponse).json()).data;
    await expect(login.locator("html")).toHaveClass(/dark/);
    await expect
      .poll(() =>
        login.evaluate(() =>
          document.documentElement.style.getPropertyValue("--primary"),
        ),
      )
      .toBe(site.brand_color);
    expect(
      await login.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    const accessibility = await new AxeBuilder({ page: login }).analyze();
    expect(
      accessibility.violations.filter(
        (v) => v.impact === "serious" || v.impact === "critical",
      ),
    ).toEqual([]);
    await login.screenshot({
      path: test.info().outputPath("mobile-dark-login.png"),
    });
  } finally {
    await anonymous.close();
  }
  const current = (
    await (await page.request.get(`${prefix}/articles/${article.id}`)).json()
  ).data;
  expect(
    (
      await page.request.post(`${prefix}/articles/${article.id}/unpublish`, {
        headers,
        data: { expected_version: current.version },
      })
    ).status(),
  ).toBe(200);
}
