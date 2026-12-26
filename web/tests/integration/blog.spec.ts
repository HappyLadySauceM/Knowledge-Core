import { agentFlow } from "./ai-flow";
import { test, expect, type Page } from "@playwright/test";
async function login(p: Page, identifier = "owner@example.com") {
  await p.goto("/admin/posts/new");
  await expect(p).toHaveURL(/login\?next=/);
  await expect(p.getByText("控制台")).toHaveCount(0);
  await p.getByLabel("用户名或邮箱").fill(identifier);
  await p.getByLabel("密码", { exact: true }).fill("Test-owner-password-2026!");
  await p.getByRole("button", { name: "登录", exact: true }).click();
  await expect(p).toHaveURL(/admin\/posts\/new/);
}

test("首页脚本加载前后 Hero 与正文位置保持稳定", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const scripts = Promise.withResolvers<void>();
  await page.route("**/_next/static/**/*.js*", async (route) => {
    await scripts.promise;
    await route.continue();
  });
  const stage = page.locator(".home-stage");
  const content = page.locator(".with-hero");
  const hero = page.locator(".home-hero");
  try {
    await page.goto("/", { waitUntil: "commit" });
    await expect(hero).toBeVisible();
    await expect(content).toBeAttached();
    await expect(stage).not.toHaveAttribute("data-ready", "");
    await expect(hero).toHaveCSS("position", "fixed");
    expect(await content.evaluate((el) => el.getBoundingClientRect().top)).toBe(
      0,
    );
  } finally {
    scripts.resolve();
  }
  await expect(stage).toHaveAttribute("data-ready", "");
  await expect(hero).toBeVisible();
  expect(await content.evaluate((el) => el.getBoundingClientRect().top)).toBe(
    0,
  );
});

test("首页整屏翻页与文章滚动互不占位", async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 680 });
  await page.goto("/");
  const hero = page.locator(".home-hero");
  const feed = page.locator("#feed");
  const stage = page.locator(".home-stage[data-ready]");
  await expect(stage).toBeVisible();
  await expect(hero).toBeVisible();
  await expect(feed).toHaveJSProperty("inert", true);
  await page.mouse.move(520, 360);
  await page.mouse.wheel(0, 96);
  await expect(stage.locator(".home-fragments")).toBeVisible();
  const [welcome, featured] = await stage
    .locator(".mosaic > *")
    .evaluateAll((items) =>
      items.map(
        (item) => item.getAnimations()[0]?.effect?.getTiming().delay ?? 0,
      ),
    );
  expect(featured - welcome).toBeGreaterThanOrEqual(90);
  await page.keyboard.press("Shift");
  await expect(hero).toBeHidden();
  await expect(feed).toHaveJSProperty("inert", false);
  await expect(page.locator("html")).toHaveCSS("overscroll-behavior-y", "auto");
  await expect(stage.locator("header")).toHaveCSS("opacity", "1");
  await expect(stage.locator("canvas, [data-forming]")).toHaveCount(0);
  expect(await page.evaluate(() => scrollY)).toBe(0);
  expect(await feed.evaluate((el) => el.getBoundingClientRect().top)).toBe(
    await stage
      .locator("header")
      .evaluate((el) => el.getBoundingClientRect().height),
  );

  await page.mouse.wheel(0, 300);
  await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(0);
  await page.mouse.wheel(0, -900);
  await page.waitForFunction(() => scrollY === 0);
  await page.mouse.wheel(0, -40);
  await page.evaluate(
    () =>
      new Promise((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(resolve)),
      ),
  );
  await expect(stage).not.toHaveAttribute("data-turning", "");
  await expect(hero).toBeHidden();
  await page.keyboard.press("PageUp");
  await expect(hero).toBeVisible();
  await expect(stage).not.toHaveAttribute("data-turning", "");
  await expect(feed).toHaveJSProperty("inert", true);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.keyboard.press("PageDown");
  await expect(hero).toBeHidden();
  await expect(stage.locator("canvas")).toHaveCount(0);
  await page.reload();
  await expect(stage).toBeVisible();
  await expect(hero).toBeVisible();
  await page.locator(".wordmark").click();
  await expect(hero).toBeHidden();
});

test("首页侧栏统计进入视口时聚合标签和数值", async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 320 });
  await page.goto("/");
  const stage = page.locator(".home-stage[data-ready]");
  await stage.locator(".hero-down").click();
  await expect(stage.locator(".home-hero")).toBeHidden();
  const stats = stage.locator('section[aria-label="站点统计"]');
  const fields = stats.locator("dt, dd");
  const rows = stats.locator(".site-counts > div");
  const original = await fields.allTextContents();
  await stats.evaluate((el) =>
    scrollBy(0, el.getBoundingClientRect().top - innerHeight + 11),
  );
  await expect(stats.locator(":scope > canvas")).toBeVisible();
  await expect(stats.locator(":scope > canvas")).toHaveCount(0);
  await expect(stats.locator(".site-counts > [data-queued]")).toHaveCount(3);

  for (let index = 0; index < 3; index++) {
    const row = rows.nth(index);
    await row.evaluate((el) =>
      scrollBy(0, el.getBoundingClientRect().bottom - innerHeight + 4),
    );
    await expect(row.locator("canvas")).toBeVisible();
    await expect(row.locator("dt")).toHaveCSS("clip-path", /inset/);
    await expect(row.locator("dd")).toHaveCSS("clip-path", /inset/);
    await expect(stats.locator(".site-counts > [data-queued]")).toHaveCount(
      2 - index,
    );
  }
  await expect(stats.locator("canvas, [data-forming]")).toHaveCount(0);
  await expect(fields).toHaveText(original);
  await expect(fields.last()).toHaveCSS("clip-path", "none");

  await page.evaluate(() => scrollTo(0, 0));
  await page.waitForFunction(() => scrollY === 0);
  await page.keyboard.press("PageUp");
  await expect(stage).not.toHaveAttribute("data-docked", "");
  await expect(stage).not.toHaveAttribute("data-turning", "");
  await stage.locator(".hero-down").click();
  await expect(stage.locator(".home-hero")).toBeHidden();
  await expect(stats).toHaveAttribute("data-queued", "");
  await expect(stats.locator(".site-counts > [data-queued]")).toHaveCount(3);
  await stats.scrollIntoViewIfNeeded();
  await expect(stats.locator(".site-counts canvas")).toHaveCount(3);
  await expect(stats.locator("canvas, [data-forming]")).toHaveCount(0);
  await expect(fields).toHaveText(original);
});

test("首页侧栏统计随 Hero 下滑依次聚合卡片与三行数值", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1800 });
  await page.goto("/");
  const stage = page.locator(".home-stage[data-ready]");
  const stats = stage.locator('section[aria-label="站点统计"]');
  await expect(stage).toBeVisible();
  await page.mouse.move(420, 240);
  await page.mouse.wheel(0, 96);
  await expect(stage.locator(".home-fragments")).toBeVisible();
  await expect(stats).toBeInViewport({ ratio: 1 });
  await expect(stats.locator(":scope > canvas")).toHaveCount(1);
  await expect(stats.locator(".site-counts canvas")).toHaveCount(3);
  const delays = await stats.evaluate((panel) =>
    [panel, ...panel.querySelectorAll(".site-counts > div")].map(
      (item) => item.getAnimations()[0]?.effect?.getTiming().delay ?? 0,
    ),
  );
  for (let i = 1; i < delays.length; i++)
    expect(delays[i]).toBeGreaterThan(delays[i - 1]);
  await expect(stage.locator(".home-hero")).toBeHidden();
  await expect(stats.locator("dt").first()).toHaveCSS("clip-path", /inset/);
  await expect(stats.locator("dd").last()).toHaveCSS("clip-path", /inset/);
  await expect(
    stats.locator("canvas, [data-queued], [data-forming]"),
  ).toHaveCount(0);
  await expect(stats.locator("dd").last()).toHaveCSS("clip-path", "none");
});

test("正文中段连续滚动和反向滚动均由浏览器处理", async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 400 });
  await page.goto("/");
  await page.mouse.move(420, 240);
  await expect(page.locator(".home-stage[data-ready]")).toBeVisible();
  await page.mouse.wheel(0, 96);
  await expect(page.locator(".home-hero")).toBeHidden();
  const position = () => page.evaluate(() => scrollY);
  for (const x of [420, 1040, 8]) {
    await page.mouse.move(x, 240);
    const start = await position();
    await page.mouse.wheel(0, 90);
    await expect.poll(position).toBeGreaterThan(start);
    const middle = await position();
    await page.mouse.wheel(0, -60);
    await expect.poll(position).toBeLessThan(middle);
    expect(await position()).toBeGreaterThan(0);
    await expect(page.locator(".home-hero")).toBeHidden();
  }
});

test("内容页到顶后需要两次独立上滚，离开顶部后重新计数", async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 680 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.clock.install();
  await page.goto("/");
  await page.locator(".home-stage[data-ready] .hero-down").click();
  const hero = page.locator(".home-hero");
  const up = () =>
    page.locator("#feed").dispatchEvent("wheel", { deltaY: -90 });
  await up();
  await up();
  await expect(hero).toBeHidden();
  await page.mouse.wheel(0, 200);
  await page.waitForFunction(() => scrollY > 0);
  await page.mouse.wheel(0, -600);
  await page.waitForFunction(() => scrollY === 0);
  await page.clock.fastForward(250);
  await up();
  await expect(hero).toBeHidden();
  await page.clock.fastForward(80);
  await up();
  await expect(hero).toBeVisible();
  await page.locator(".hero-down").click();
  const tick = () =>
    page.locator("#feed").dispatchEvent("wheel", { deltaMode: 1, deltaY: -3 });
  await tick();
  await expect(hero).toBeHidden();
  await tick();
  await expect(hero).toBeVisible();
});

test("站主发布、读者留言、审核与撤回", async ({ page: p, browser }) => {
  p.on("pageerror", (e) => console.log(e.message));
  p.on("response", async (r) => {
    if (r.status() >= 400)
      console.log(
        r.status(),
        r.url(),
        (await r.text().catch(() => "")).slice(0, 160),
      );
  });
  await login(p);
  await p.getByPlaceholder("文章标题").fill("测试文章");
  await p.getByRole("button", { name: "文章属性" }).click();
  await p.getByLabel("永久链接").fill("demo");
  await p.getByText("SEO 设置", { exact: true }).click();
  await p.getByLabel("SEO 标题").fill("测试文章搜索标题");
  const indexing = p.getByRole("switch", { name: "允许搜索引擎收录" });
  await expect(indexing).toBeChecked();
  await expect(indexing.locator(":scope > span")).toHaveCSS("width", "44px");
  await expect(indexing.locator("span > span")).toHaveCSS("width", "20px");
  await indexing.click();
  await expect(indexing).not.toBeChecked();
  await p.getByLabel("精选顺序").selectOption("1");
  await p.getByRole("button", { name: "完成", exact: true }).click();
  await p.getByRole("button", { name: "Markdown 源码" }).click();
  await p.locator(".cm-content").fill("## 内容\n\n第一版");
  await p.getByRole("button", { name: "发布文章" }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已发布",
  );
  await p.getByRole("button", { name: "Markdown 源码" }).click();
  await p.locator(".cm-content").fill("私有草稿");
  await p.getByRole("button", { name: "保存草稿" }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已保存",
  );
  const guest = await browser.newPage({
    ignoreHTTPSErrors: true,
    baseURL: new URL(p.url()).origin,
    viewport: { width: 390, height: 844 },
  });
  await guest.goto("/");
  await guest.getByRole("link", { name: "向下浏览文章" }).click();
  await expect(guest.locator(".features h2")).toHaveText("测试文章");
  await guest.locator(".features a").first().click();
  await expect(guest.locator(".reading").getByText("第一版")).toBeVisible();
  await expect(guest.getByText("私有草稿")).toHaveCount(0);
  await expect(guest).toHaveTitle(/测试文章搜索标题/);
  await expect(guest.locator('meta[name="robots"]')).toHaveAttribute(
    "content",
    /noindex/,
  );
  expect(await (await guest.request.get("/sitemap.xml")).text()).not.toContain(
    "/posts/demo",
  );
  const credit = guest.locator(".footer-base a");
  await expect(credit).toHaveAccessibleName("由 Knowledge Core 驱动");
  await expect(credit).toHaveAttribute(
    "href",
    "https://github.com/HappyLadySauceM/Knowledge-Core",
  );
  await expect(credit).toHaveAttribute("target", "_blank");
  await expect(guest.locator(".footer-base")).toHaveCSS("text-align", "center");
  await guest.getByLabel("昵称").fill("访客");
  await guest.getByLabel("评论正文").fill("这是一条留言");
  await guest.getByText("提交评论").click();
  await expect(guest.getByText(/已提交/)).toBeVisible();
  await guest.reload();
  await expect(guest.getByText("这是一条留言")).toHaveCount(0);
  await p.goto("/admin/comments");
  await expect(p.getByText("这是一条留言")).toBeVisible();
  await p.getByRole("button", { name: "公开回复" }).click();
  await p.getByLabel("回复内容").fill("谢谢");
  await p.getByText("确认回复").click();
  await expect(p.getByText("已保存")).toBeVisible();
  await guest.reload();
  await expect(guest.locator(".owner-reply").getByText("谢谢")).toBeVisible();
  await guest.locator(".owner-reply .comment-avatar").hover();
  await expect(guest.locator(".public-profile-card strong")).toBeVisible();
  const article = guest.url();
  await guest.goto("/register");
  await guest.locator("input[autocomplete=username]").fill("riverbank");
  await guest.getByLabel("邮箱").fill("riverbank@example.org");
  await guest
    .locator("input[type=password]")
    .first()
    .fill("Riverbank-demo#2026!");
  await guest.getByLabel("确认密码").fill("Riverbank-demo#2026!");
  await guest.getByRole("button", { name: "注册并登录" }).click();
  await expect(guest.getByRole("button", { name: /个人中心/ })).toBeVisible();
  await guest.goto("/account");
  await guest.getByLabel("个人简介").fill("仅自己可见的简介");
  await guest.getByLabel("网站地址").fill("https://example.net");
  await guest.getByLabel("网站可见范围").selectOption("public");
  await guest.getByRole("button", { name: "社交资料" }).click();
  await guest.getByRole("button", { name: "添加链接" }).click();
  await guest.getByLabel("链接地址").fill("https://github.com/example");
  await guest.getByLabel("链接1可见范围").selectOption("members");
  await guest.getByRole("button", { name: "保存个人资料" }).click();
  await expect(guest.getByText("个人资料已保存")).toBeVisible();
  await guest.goto(article);
  await guest.getByLabel("评论正文").fill("注册读者留言");
  await guest.getByText("提交评论").click();
  await expect(guest.getByText(/已提交/)).toBeVisible();
  await p.reload();
  const review = p.locator(".review-card").filter({ hasText: "注册读者留言" });
  await expect(review.locator(".author-site")).toHaveAttribute(
    "href",
    "https://example.net",
  );
  await review.getByRole("button", { name: "通过", exact: true }).click();
  await expect(review).toHaveCount(0);
  await guest.reload();
  const comment = guest
    .locator(".discussion article")
    .filter({ hasText: "注册读者留言" });
  await expect(comment.locator(".author-site")).toHaveText("example.net");
  await comment.locator(".comment-avatar").hover();
  await expect(guest.locator(".public-profile-card")).toContainText(
    "@riverbank",
  );
  await expect(
    guest.locator(".public-profile-card .author-site"),
  ).toHaveAttribute("href", "https://example.net");
  const card = guest.locator(".public-profile-card");
  await expect(card).not.toContainText("仅自己可见的简介");
  await expect(card.locator('a[href*="github.com"]')).toHaveCount(0);
  await p.goto("/admin/posts");
  await p.getByText("撤回", { exact: true }).click();
  await p.getByRole("button", { name: "确认", exact: true }).click();
  await expect(p.getByText("已保存")).toBeVisible();
  await guest.reload();
  await expect(guest.getByText("这里没有这篇文章")).toBeVisible();
  await guest.close();
  await test.step("MCP 发布与 AI 摘要、站内问答", () => agentFlow(p));
});
test("分类、标签、设置与响应式导航", async ({ page: p }) => {
  await login(p);
  for (const [path, n] of [
    ["categories", "分类"],
    ["tags", "标签"],
  ]) {
    await p.goto("/admin/" + path);
    await p.getByText("新建" + n).click();
    await p.getByPlaceholder(n + "名称").fill("随笔");
    await p.keyboard.press("Escape");
    await p
      .getByRole("dialog", { name: "请确认操作" })
      .getByRole("button", { name: "取消", exact: true })
      .click();
    await expect(p.getByPlaceholder(n + "名称")).toHaveValue("随笔");
    await p.getByPlaceholder(/链接别名/).fill("notes");
    await p.getByText("确认创建").click();
    await expect(
      p.locator(".term-tile").filter({ hasText: "随笔" }),
    ).toBeVisible();
  }
  await p.goto("/admin/posts/new");
  await p.getByPlaceholder("文章标题").fill("引用跳转测试");
  await p.getByRole("button", { name: "文章属性" }).click();
  await p.getByLabel("分类", { exact: true }).selectOption("notes");
  await p.getByRole("button", { name: "完成", exact: true }).click();
  await p.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已保存",
  );
  await p.goto("/admin/posts?category=notes");
  await expect(p.getByLabel("分类", { exact: true })).toHaveValue("notes");
  await p.goto("/admin/categories");
  await p.locator(".term-tile").filter({ hasText: "随笔" }).click();
  const category = p.getByPlaceholder("分类名称");
  await category.fill("待保存分类");
  const reference = p.getByRole("link", { name: /引用跳转测试/ });
  await reference.click();
  await p
    .getByRole("dialog", { name: "请确认操作" })
    .getByRole("button", { name: "取消", exact: true })
    .click();
  await expect(category).toHaveValue("待保存分类");
  await category.fill("随笔");
  await reference.click();
  await expect(p.getByPlaceholder("文章标题")).toHaveValue("引用跳转测试");
  await p.goto("/admin/settings");
  await expect(p.getByLabel("站点名称")).toHaveValue("KnowledgeCore");
  await p.getByLabel("站点名称").fill("编辑部");
  await p.getByRole("button", { name: "SEO 优化" }).click();
  await p.getByLabel("子页标题模板").fill("{title} · {site}");
  await p.getByRole("button", { name: "GEO 优化" }).click();
  await p.getByRole("switch", { name: "结构化数据" }).click();
  await p.getByLabel("作者名称").fill("站主示例");
  await expect(p.locator(".site-preview pre")).toContainText("站主示例");
  await p.getByRole("button", { name: "访问统计" }).click();
  const analytics = p.getByRole("switch", { name: "Google Analytics 4" });
  await expect(analytics).not.toBeChecked();
  const track = analytics.locator(":scope > span");
  await expect(track).toHaveCSS("height", "24px");
  await expect(track).toHaveCSS("width", "44px");
  await analytics.click();
  await expect(analytics).toBeChecked();
  await expect(track).toHaveCSS("height", "24px");
  await analytics.press("Space");
  await expect(analytics).not.toBeChecked();
  await p.getByLabel("衡量 ID").fill("G-TEST123456");
  await p.getByRole("button", { name: "外观", exact: true }).click();
  const color = p.getByLabel("主题色", { exact: true });
  await color.fill("#bb6622");
  await p.getByRole("button", { name: "重置为默认色" }).click();
  await expect(color).toHaveValue("#425aef");
  await p.getByText("保存设置").click();
  await expect(p.getByText("已保存")).toBeVisible();
  await p.goto("/");
  await expect(p.locator(".wordmark")).toHaveText("编辑部");
  await p.setViewportSize({ width: 390, height: 844 });
  for (const path of [
    "/",
    "/categories",
    "/tags",
    "/search",
    "/archives",
    "/admin",
    "/admin/media",
    "/admin/settings",
    "/admin/ai",
    "/admin/ai/mcp",
    "/account",
    "/admin/posts/new",
  ]) {
    await p.goto(path);
    expect(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
      path,
    ).toBeTruthy();
  }
  for (const url of ["/rss.xml", "/sitemap.xml"])
    expect((await p.request.get(url)).ok()).toBeTruthy();
  await test.step("站点设置刷新时保留本地修改并阻止覆盖新版本", async () => {
    await p.goto("/admin/settings");
    const title = p.getByLabel("站点名称");
    await title.fill("尚未保存的标题");
    const other = await p.context().newPage();
    await other.goto("/admin/settings");
    await other.getByLabel("站点名称").fill("另一个窗口的标题");
    await other.getByText("保存设置").click();
    await expect(other.getByText("已保存")).toBeVisible();
    await other.close();
    await p.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
    await expect(p.getByText(/站点设置已在其他页面更新/)).toBeVisible();
    await expect(title).toHaveValue("尚未保存的标题");
    await expect(p.getByRole("button", { name: "保存设置" })).toBeDisabled();
  });
});

test("中止上传只释放一次预留并保留待传文件", async ({ page: p }) => {
  await login(p);
  await p.goto("/admin/media");
  await p.getByRole("button", { name: "上传文件" }).click();
  await p
    .getByRole("dialog")
    .locator('input[type="file"]')
    .setInputFiles({
      name: "cancel.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("cancel"),
    });
  const releases: string[] = [];
  p.on("request", (request) => {
    if (
      request.method() === "DELETE" &&
      request.url().includes("/api/v1/admin/uploads/")
    )
      releases.push(request.url());
  });
  await p.route(
    "**/api/v1/admin/uploads/*/bytes",
    async (route) => {
      await p.getByRole("button", { name: "中止上传" }).click();
      await route.abort();
    },
    { times: 1 },
  );
  const transfer = p.waitForRequest("**/api/v1/admin/uploads/*/bytes");
  await p.getByRole("button", { name: "开始上传" }).click();
  await expect(p.getByText("上传已中止，可继续上传剩余文件。")).toBeVisible();
  await p.getByRole("button", { name: "开始上传" }).click();
  await expect(p.getByRole("dialog")).toHaveCount(0);
  await expect(p.getByText("cancel.txt", { exact: true })).toBeVisible();
  expect(releases).toEqual([(await transfer).url().replace(/\/bytes$/, "")]);
});

test("旧工作区链接永久跳转到对应管理页", async ({ request }) => {
  for (const [from, to] of [
    ["/workspace", "/admin"],
    ["/workspace/documents", "/admin/posts"],
    ["/workspace/documents/new", "/admin/posts/new"],
    ["/workspace/files", "/admin/media"],
    ["/workspace/settings/site", "/admin/settings"],
  ]) {
    const response = await request.get(from, { maxRedirects: 0 });
    expect(response.status()).toBe(308);
    expect(new URL(response.headers().location, response.url()).pathname).toBe(
      to,
    );
  }
});

test("媒体私有保护、封面、搜索与删除", async ({ page: p }) => {
  expect((await p.request.get("/api/v1/admin/articles")).status()).toBe(401);
  expect((await p.request.get("/api/v1/auth/register")).status()).toBe(405);
  for (const path of [
    "admin/file-folders",
    "organizations",
    "agent",
    "execution",
    "knowledge",
  ])
    expect((await p.request.get("/api/v1/" + path)).status()).toBe(404);
  await login(p);
  await p.goto("/admin/media");
  const resp = p.waitForResponse(
    (r) => r.request().method() === "PUT" && r.url().includes("/uploads/"),
  );
  await expect(p.getByText("新建文本")).toHaveCount(0);
  await p.getByRole("button", { name: "上传文件" }).click();
  const drop = p.getByRole("group", { name: "文件拖放区" });
  await drop.evaluate((el) => {
    const files = new DataTransfer();
    const png = Uint8Array.from(
      atob(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
      ),
      (c) => c.charCodeAt(0),
    );
    files.items.add(new File([png], "cover.png", { type: "image/png" }));
    files.items.add(
      new File(
        [new Uint8Array([208, 207, 17, 224, 161, 177, 26, 225])],
        "接收函.DOC",
      ),
    );
    el.dispatchEvent(
      new DragEvent("drop", { bubbles: true, dataTransfer: files }),
    );
  });
  await drop.evaluate((el) => {
    const files = new DataTransfer();
    files.items.add(new File(["test"], "移除.txt"));
    el.dispatchEvent(
      new ClipboardEvent("paste", { bubbles: true, clipboardData: files }),
    );
  });
  await p.getByRole("button", { name: "移除 移除.txt" }).click();
  await p.getByRole("button", { name: "开始上传" }).click();
  const tip = p.getByText("2 个文件保存成功");
  await expect(tip).toHaveCSS("position", "fixed");
  await p.getByRole("button", { name: "文档", exact: true }).click();
  await expect(p.getByText("接收函.DOC", { exact: true })).toBeVisible();
  await p.getByRole("button", { name: "其他", exact: true }).click();
  await expect(p.getByText("接收函.DOC", { exact: true })).toHaveCount(0);
  await p.getByRole("button", { name: "所有附件", exact: true }).click();
  await expect(tip).toBeHidden();
  const asset = (await (await resp).json()).data;
  const url = "/api/v1/files/" + asset.id + "/bytes";
  expect((await p.request.get(url)).status()).toBe(404);
  await p.getByText("cover.png", { exact: true }).dblclick();
  await p.getByLabel("文件名", { exact: true }).fill("cover-new.png");
  await p.getByText("保存名称", { exact: true }).click();
  await p.getByText("cover-new.png", { exact: true }).click();
  await expect(p.getByText("引用位置", { exact: true })).toBeVisible();
  await expect(p.getByText("重传", { exact: true })).toBeVisible();
  await p.getByText("设为公开", { exact: true }).click();
  await expect(p.getByText("复制链接", { exact: true })).toBeVisible();
  const image = await p.request.get(url);
  expect(image.ok()).toBeTruthy();
  expect(image.headers()["cache-control"]).toContain("private, max-age=60");
  const unchanged = await p.request.get(url, {
    headers: { "If-None-Match": image.headers().etag },
  });
  expect(unchanged.status()).toBe(304);
  const managed = await p.request.get(
    "/api/v1/admin/files/" + asset.id + "/bytes",
  );
  expect(managed.headers()["cache-control"]).toContain("no-store");
  await p.goto("/admin/posts/new");
  await p.getByPlaceholder("文章标题").fill("封面测试");
  await p.getByRole("button", { name: "文章属性" }).click();
  await p.getByLabel("永久链接").fill("cover");
  await p.getByRole("button", { name: "完成", exact: true }).click();
  await p.getByRole("button", { name: "Markdown 源码" }).click();
  await p.locator(".cm-content").fill("图文");
  await p.getByText("添加封面").click();
  await p.getByText("从媒体库选择").click();
  await p.getByRole("button", { name: "预览图片 cover-new.png" }).click();
  const preview = p.getByRole("dialog", { name: "cover-new.png" });
  await preview.getByRole("button", { name: "放大", exact: true }).click();
  await expect(
    preview.getByRole("img", { name: "cover-new.png" }),
  ).toHaveJSProperty("naturalWidth", 1);
  await p.keyboard.press("Escape");
  await expect(preview).toBeHidden();
  await p.getByRole("button", { name: /^cover-new.png/ }).click();
  await p.getByText("编辑封面").click();
  await p
    .getByRole("group", { name: "封面裁切位置" })
    .getByText("顶部")
    .click();
  await expect(p.locator(".cover-preview")).toHaveCSS(
    "object-position",
    "50% 0%",
  );
  await p.keyboard.press("Escape");
  await p.getByText("发布文章", { exact: true }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已发布",
  );
  await p.goto("/admin/media");
  await p.getByText("cover-new.png", { exact: true }).click();
  const reference = p.getByRole("link", { name: /封面测试/ }).first();
  await expect(reference).toContainText("封面");
  await expect(reference).toHaveAttribute("href", /\/admin\/posts\//);
  await p.goto("/admin/settings");
  await p.getByRole("button", { name: "外观", exact: true }).click();
  for (const [name, alt] of [
    ["Logo", "页头 Logo"],
    ["站点图标", "浏览器标签页图标"],
    ["分享图片", "分享图片预览"],
  ]) {
    if (name === "分享图片")
      await p.getByRole("button", { name: "SEO 优化" }).click();
    await p.getByRole("button", { name: "选择" + name }).click();
    await p.getByRole("button", { name: /^cover-new.png/ }).click();
    await expect(p.getByAltText(alt, { exact: true })).toHaveAttribute(
      "src",
      url + "?thumb=" + (name === "分享图片" ? 640 : 160),
    );
    await p.getByRole("button", { name: "移除" + name }).click();
    await expect(p.getByAltText(alt, { exact: true })).toHaveCount(0);
  }
  await p.keyboard.press("Escape");
  await expect(p.getByRole("dialog")).toHaveCount(0);
  await p.goto("/docs/cover");
  await expect(p).toHaveURL(/posts\/cover/);
  await expect(p.locator(".story .hero-photo img")).toBeVisible();
  await expect(p.locator(".story .hero-photo img")).toHaveCSS(
    "object-position",
    "50% 0%",
  );
  await p.goto("/search?q=封面");
  await expect(p.locator(".issue h2")).toHaveText("封面测试");
  await p.goto("/admin/posts");
  await p
    .locator(".line")
    .filter({ hasText: "封面测试" })
    .getByText("删除")
    .click();
  await p.getByRole("button", { name: "确认", exact: true }).click();
  await expect(p.getByText("已保存")).toBeVisible();
  expect((await p.request.get("/posts/cover")).status()).toBe(404);
  expect((await p.request.get("/api/v1/blog/articles/cover")).status()).toBe(
    404,
  );
});
import { zipSync, strToU8, unzipSync, strFromU8 } from "fflate";
import { readFile } from "node:fs/promises";
test("Obsidian 笔记附件往返及发布", async ({ page: p }) => {
  await login(p);
  async function upload(buffer: Buffer, name = "note.zip") {
    const previous = p.url();
    await p.getByTitle("导入和导出").click();
    await p.getByText("导入 Obsidian 笔记").click();
    const dialog = p.getByRole("dialog");
    await dialog.locator("input[type=file]").setInputFiles({
      name,
      mimeType: name.endsWith(".zip") ? "application/zip" : "text/markdown",
      buffer,
    });
    await dialog.getByText("导入为新草稿").click();
    await expect(p).not.toHaveURL(previous);
    await expect(p.getByPlaceholder("文章标题")).toHaveValue("笔记往返");
    await expect(p.locator(".cover-preview")).toBeVisible();
    await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
      "已保存",
    );
  }
  await upload(
    Buffer.from(
      zipSync({
        "笔记.md": strToU8(
          "---\ntitle: 笔记往返\nslug: notebook-demo\naliases: [测试别名]\ntags: [笔记]\ncover: assets/pic.png\n---\n## 大纲标题\n![[assets/pic.png|400]]\n\n==重要==",
        ),
        "assets/pic.png": Buffer.from(
          "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
          "base64",
        ),
      }),
    ),
  );
  await p.getByTitle("资源链接").click();
  await p.getByTitle("历史版本").click();
  await p.getByTitle("导入和导出").click();
  const download = p.waitForEvent("download");
  await p.getByText("导出 ZIP（含附件）").click();
  const bytes = await readFile(await (await download).path());
  const files = unzipSync(bytes);
  expect(strFromU8(files["笔记往返.md"])).toContain("测试别名");
  expect(Object.keys(files)).toHaveLength(2);
  await p.getByText("发布文章", { exact: true }).click();
  await p.getByRole("button", { name: "确认", exact: true }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已发布",
  );
  const a = (
    await (await p.request.get("/api/v1/blog/articles/notebook-demo")).json()
  ).data;
  expect(a.properties).toBeFalsy();
  expect(a.revision).toBe(1);
  await p.getByTitle("导入和导出").click();
  const single = p.waitForEvent("download");
  await p.getByText("导出 Markdown", { exact: true }).click();
  const md = await readFile(await (await single).path());
  expect(md.toString()).toContain("/api/v1/files/");
  await upload(md, "online.md");
  await upload(bytes);
  await p.goto("/admin/media");
  await p.locator(".thumbnail").first().click();
  for (const name of ["预览", "放大", "下一张", "上一张"]) {
    await p.getByRole("button", { name, exact: true }).click();
  }
  await p.goto("/posts/notebook-demo");
  await expect(p.locator("mark")).toHaveText("重要");
  await expect
    .poll(() =>
      p
        .locator(".reading img")
        .evaluate((i: HTMLImageElement) => i.naturalWidth),
    )
    .toBeGreaterThan(0);
  await test.step("封面和说明在字符聚合结束后同时出现", async () => {
    await p.setViewportSize({ width: 1200, height: 320 });
    await p.goto("/#feed");
    const card = p.locator('.issue[href="/posts/notebook-demo"]');
    await expect(card).toHaveAttribute("data-queued", "");
    await expect(card).toHaveCSS("opacity", "0");
    const layout = () =>
      card.evaluate((el) => [
        el.getBoundingClientRect().height,
        document.documentElement.scrollHeight,
      ]);
    const before = await layout();
    await card.scrollIntoViewIfNeeded();
    const particles = card.locator(".cover > .issue-fragments");
    await expect(particles).toBeVisible();
    await expect(card.locator(".cover")).toHaveCSS("background-image", "none");
    await expect(card.locator(".cover")).toHaveCSS(
      "background-color",
      /^rgba\(0, 0, 0, 0\./,
    );
    expect(
      await particles.evaluate((el) => {
        const box = el.getBoundingClientRect();
        const cover = el.parentElement!.getBoundingClientRect();
        return (
          box.x === cover.x &&
          box.y === cover.y &&
          box.width === cover.width &&
          box.height === cover.height
        );
      }),
    ).toBe(true);
    expect(await layout()).toEqual(before);
    const cover = card.locator(".cover-layer");
    const description = card.locator(".cover + div > p");
    const title = card.locator("h2");
    await expect(cover).toHaveCSS("opacity", "0");
    await expect(description).toHaveCSS("opacity", "0");
    await expect(title).toHaveCSS("opacity", "1");
    await expect(title).toHaveCSS("clip-path", /inset/);
    await expect(
      card.locator(":scope > canvas[aria-hidden=true]"),
    ).toBeVisible();
    await p.waitForFunction(
      (el) => {
        const opacity = (selector: string) =>
          Number(getComputedStyle(el.querySelector(selector)!).opacity);
        if (!el.querySelector(".issue-fragments")) return false;
        const image = opacity(".cover-layer");
        return (
          image > 0 &&
          image < 1 &&
          Math.abs(image - opacity(".cover + div > p")) < 0.01 &&
          opacity(".issue-fragments") < 1 &&
          opacity("h2") === 1 &&
          getComputedStyle(el.querySelector("h2")!).clipPath !== "none"
        );
      },
      await card.elementHandle(),
      { timeout: 3000 },
    );
    await expect(card.locator("canvas")).toHaveCount(0);
    await expect(particles).toHaveCount(0);
    expect(await layout()).toEqual(before);
    await expect(cover).toHaveCSS("opacity", "1");
    await expect(description).toHaveCSS("opacity", "1");
    await expect(title).toHaveCSS("clip-path", "none");
    await expect(title).toHaveText("笔记往返");
  });
});

test("站主改名、注销和重新登录", async ({ page: p }) => {
  await login(p, "KnowledgeCore");
  await expect(p.getByRole("link", { name: "个人设置" })).toHaveCount(0);
  const portrait = p
    .locator("header")
    .getByRole("button", { name: /个人中心 ·/ });
  await portrait.hover();
  await expect(p.locator(".public-profile-card")).toHaveCount(0);
  await portrait.click();
  const drawer = p.getByRole("dialog", { name: "个人中心" });
  await expect(drawer.getByLabel("评论昵称")).toBeVisible();
  await expect(p).toHaveURL(/\/admin\/posts\/new$/);
  expect(await drawer.evaluate((el) => el.clientWidth)).toBeGreaterThan(950);
  await expect(p.locator(".public-profile-card")).toHaveCount(0);
  await drawer.getByLabel("个人简介").fill("未保存的介绍");
  p.once("dialog", (d) => d.dismiss());
  await p.keyboard.press("Escape");
  await expect(drawer.getByLabel("个人简介")).toHaveValue("未保存的介绍");
  p.once("dialog", (d) => d.accept());
  await p.keyboard.press("Escape");
  await expect(drawer).toBeHidden();
  await expect(portrait).toBeFocused();
  await p.locator("aside .identity").click();
  await expect(drawer).toBeVisible();
  await p.getByLabel("用户名", { exact: true }).fill("blogowner");
  await p.getByText("保存用户名").click();
  await expect(p).toHaveURL(/login/);
  await p.getByLabel("用户名或邮箱").fill("blogowner");
  await p.getByLabel("密码", { exact: true }).fill("Test-owner-password-2026!");
  await p.getByRole("button", { name: "登录", exact: true }).click();
  await expect(p).toHaveURL(/\/account$/);
  await expect(p.getByRole("heading", { name: "个人中心" })).toBeVisible();
  await p.getByRole("button", { name: "退出登录" }).click();
  await expect(p).toHaveURL("/");
  await p.goto("/admin");
  await expect(p).toHaveURL(/login/);
});
test("default owner 首次强制改密后回到媒体库", async ({ page: p }) => {
  test.skip(process.env.KNOWLEDGE_CORE_WEB_TEST_AUTO_INIT !== "1");
  await p.goto("/admin/media");
  await p.getByLabel("用户名或邮箱").fill("KnowledgeCore");
  await p.getByLabel("密码", { exact: true }).fill("KnowledgeCore");
  await p.getByRole("button", { name: "登录", exact: true }).click();
  await expect(p).toHaveURL(/force-password-change/);
  await p.getByLabel("当前密码").fill("KnowledgeCore");
  await p
    .getByLabel("新密码", { exact: true })
    .fill("NewPasswordForTestingOnly!");
  await p.getByLabel("确认新密码").fill("NewPasswordForTestingOnly!");
  await p.getByText("保存新密码").click();
  await expect(p).toHaveURL(/admin\/media/);
});
test("站主资料、搜索、批量发布和移动导航", async ({ page: p }) => {
  await login(p);
  await p.getByPlaceholder("文章标题").fill("批量发布样本");
  await p.getByRole("button", { name: "文章属性" }).click();
  await p.getByLabel("永久链接").fill("batch");
  await p.getByRole("button", { name: "完成", exact: true }).click();
  await p.getByRole("button", { name: "Markdown 源码" }).click();
  await p.locator(".cm-content").fill("一篇可筛选的草稿".repeat(20));
  await p.getByRole("button", { name: "阅读模式" }).click();
  await expect(p.locator(".reading")).toContainText("一篇可筛选的草稿");
  await p.getByText("保存草稿", { exact: true }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已保存",
  );
  await p.goto("/admin/posts");
  await p.getByLabel("发布状态").selectOption("draft");
  await p.getByLabel("搜索文章", { exact: true }).fill("批量发布样本");
  await p.getByLabel("选择 批量发布样本").check();
  await p.getByText("批量发布", { exact: true }).click();
  await p.getByRole("button", { name: "确认", exact: true }).click();
  await expect(p.getByText("已保存")).toBeVisible();
  await p.goto("/admin/pages");
  await p.getByText("编辑示例", { exact: true }).click();
  await expect(p.getByLabel("访问别名")).toHaveValue("/links");
  await expect(p.locator(".friend-page")).toBeVisible();
  await p.getByLabel("页面标题").fill("友邻社区");
  await p.getByRole("button", { name: "保存草稿", exact: true }).click();
  await p.getByRole("button", { name: "发布页面", exact: true }).click();
  await expect(
    p.getByRole("button", { name: "已发布", exact: true }),
  ).toBeVisible();
  await p.getByRole("button", { name: "恢复默认示例" }).click();
  await p.getByRole("button", { name: "确认", exact: true }).click();
  await expect(p.getByLabel("页面标题")).toHaveValue("友链");
  await p.getByRole("button", { name: "发布页面", exact: true }).click();
  await expect(
    p.getByRole("button", { name: "已发布", exact: true }),
  ).toBeVisible();
  await p.goto("/admin/pages/new");
  await p.getByLabel("页面标题").fill("关于林间");
  await p.getByLabel("访问别名").fill("profile");
  await p.locator(".cm-content").fill("这里记录 **春日与山林**。");
  await p.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(p).toHaveURL(/admin\/pages\/[a-f0-9-]{36}$/);
  const pageId = new URL(p.url()).pathname.split("/").at(-1)!;
  await p.getByRole("button", { name: "发布页面", exact: true }).click();
  await expect(
    p.getByRole("button", { name: "已发布", exact: true }),
  ).toBeVisible();
  await p.goto("/admin");
  await p.getByLabel("统计周期", { exact: true }).selectOption("7");
  await expect(p.getByRole("slider", { name: "每日发布数量" })).toHaveAttribute(
    "aria-valuemax",
    "7",
  );
  await expect(p.getByLabel("AI 统计周期")).toHaveCount(0);
  await p.getByRole("link", { name: "站点设置" }).click();
  await expect(p).toHaveURL(/\/admin\/settings$/);
  await expect(p.getByRole("heading", { name: "站点设置" })).toBeVisible();
  await expect(p.getByRole("dialog")).toHaveCount(0);
  await p.getByLabel("首页标语").fill("未保存");
  await p.getByRole("link", { name: "控制台" }).click();
  await p.getByRole("button", { name: "确认", exact: true }).click();
  await expect(p).toHaveURL(/\/admin$/);
  await p.keyboard.press("Control+k");
  await p.getByPlaceholder("搜索…").fill("站点设置");
  await p.getByRole("dialog").getByText("站点设置").click();
  await p.getByLabel("首页标语").fill("春日手记");
  await p
    .getByLabel("建站日期", { exact: true })
    .fill(new Date(Date.now() - 86400000).toISOString().slice(0, 10));
  await expect(p.getByText("备案与页脚")).toHaveCount(0);
  await p.getByText("站主资料", { exact: true }).click();
  await p.getByLabel("昵称", { exact: true }).fill("林间");
  await p.getByText("保存设置").click();
  await expect(p.getByText("已保存")).toBeVisible();
  await p.keyboard.press("Escape");
  await p.goto("/admin/pages");
  await expect(p.getByRole("button", { name: "设为关于页" })).toHaveCount(0);
  await p.getByRole("button", { name: "页脚管理" }).click();
  await expect(p.getByText("动态友链")).toHaveCount(0);
  await expect(p.locator(".site-end .friend-rotation")).toHaveCount(0);
  await expect(p.locator('.site-end a[aria-label="RSS"]')).toHaveCount(0);
  await p.getByLabel("ICP 备案号").fill("示例ICP备00000001号");
  await p.getByLabel("公安备案号").fill("示例公网安备 1234567890 号");
  await p.getByLabel("版权声明", { exact: true }).fill("© 林间笔记");
  await p.getByRole("button", { name: "添加链接" }).click();
  await p.getByLabel("分组", { exact: true }).fill("导航");
  await p.locator(".footer-editor").getByLabel("链接名称").fill("往期文章");
  await p.locator(".footer-editor").getByLabel("链接地址").fill("/archives");
  await p.getByRole("button", { name: "在本组添加" }).click();
  await p
    .locator(".footer-editor")
    .getByLabel("目标页面")
    .last()
    .selectOption("/links");
  await expect(p.locator(".friend-rotation")).toHaveCount(0);
  await p.getByLabel("展示方式").last().selectOption("preview");
  await p.getByRole("button", { name: "添加底部链接" }).click();
  await p
    .locator(".bottom-editor")
    .getByLabel("目标页面")
    .last()
    .selectOption(pageId);
  await p
    .locator(".bottom-editor")
    .getByLabel("链接名称")
    .last()
    .fill("关于本站");
  await expect(p.locator(".friend-rotation")).toBeVisible();
  await p
    .getByRole("dialog")
    .getByRole("button", { name: "顶部导航", exact: true })
    .click();
  await p.getByText("新增下拉菜单").click();
  await p.getByLabel("栏目名称").fill("文库");
  await p
    .locator(".navigation-editor")
    .getByLabel("目标页面")
    .last()
    .selectOption("/archives");
  await p.getByText("添加子菜单").click();
  await p
    .locator(".navigation-editor")
    .getByLabel("目标页面")
    .last()
    .selectOption("/tags");
  await p.getByText("新增导航").click();
  await p
    .locator(".navigation-editor")
    .getByLabel("目标页面")
    .last()
    .selectOption(pageId);
  await p
    .locator(".navigation-editor")
    .getByLabel("链接名称")
    .last()
    .fill("介绍");

  await p
    .getByRole("dialog")
    .getByRole("button", { name: "社交媒体", exact: true })
    .click();
  await p.getByRole("button", { name: "添加社交媒体" }).click();
  await p.locator(".social-editor select").last().selectOption("rss");
  await p.getByRole("button", { name: "添加社交媒体" }).click();
  await p.locator(".social-editor select").last().selectOption("email");
  await p.getByLabel("邮箱地址").fill("hello@example.org");
  await p.locator(".social-editor").getByLabel("上移").last().click();
  await p.getByText("保存设置").click();
  await expect(p.getByRole("dialog").getByText("已保存")).toBeVisible();
  await p.goto("/");
  await expect(p.locator(".slogan h1")).toHaveText("春日手记");
  await p.getByRole("button", { name: "文库" }).hover();
  await expect(p.locator("header .menu-pop a")).toHaveCount(2);
  await expect(p.locator("header nav").getByText("介绍")).toHaveAttribute(
    "href",
    "/pages/profile",
  );
  await expect(p.locator(".profile h2")).toHaveText("林间");
  await expect(p.locator('footer a[href="/rss.xml"]')).toBeVisible();
  await expect(
    p.locator('footer .footer-base a[href="/pages/profile"]'),
  ).toHaveText("关于本站");
  await expect(
    p.locator('footer a[href="/admin"], footer a[href="/sitemap.xml"]'),
  ).toHaveCount(0);
  await expect(p.locator("footer")).toContainText("© 林间笔记");
  await expect(p.getByText("示例ICP备00000001号")).toHaveAttribute(
    "href",
    "https://beian.miit.gov.cn/",
  );
  await expect(p.getByText(/示例公网安备/)).toHaveAttribute(
    "href",
    /code=1234567890/,
  );
  await expect(p.getByText("往期文章")).toHaveAttribute("href", "/archives");
  await expect(p.locator(".site-counts")).toContainText("2 天");
  const posts = (
    await (await p.request.get("/api/v1/blog/articles?limit=100")).json()
  ).data;
  const words = posts.reduce(
    (n: number, a: { body: string }) => n + Array.from(a.body).length,
    0,
  );
  await expect(p.locator(".site-counts dd").first()).toHaveText(
    String(posts.length),
  );
  await expect(p.locator(".site-counts dd").last()).toHaveAttribute(
    "title",
    words.toLocaleString("zh-CN") + " 字",
  );
  await expect(
    p.locator(".issue h2").filter({ hasText: "批量发布样本" }),
  ).toBeVisible();
  await p.setViewportSize({ width: 320, height: 780 });
  await p.getByRole("button", { name: "文库" }).click();
  await expect(p.locator("header .menu-pop a")).toHaveCount(2);
  await p.locator("header nav").getByText("介绍", { exact: true }).click();
  await expect(p.locator(".custom-page h1")).toHaveText("关于林间");
  await expect(p.locator(".custom-page strong")).toContainText("春日与山林");
  expect(
    await p.evaluate(() => document.documentElement.scrollWidth),
  ).toBeLessThanOrEqual(320);
  await expect(p.locator("footer .social").first()).toHaveAttribute(
    "href",
    "mailto:hello@example.org",
  );
  const visitor = await p
    .context()
    .browser()!
    .newPage({
      baseURL: new URL(p.url()).origin,
      ignoreHTTPSErrors: true,
      viewport: { width: 320, height: 780 },
    });
  try {
    await visitor.goto("/links");
    await visitor.getByRole("button", { name: "申请友链" }).click();
    await visitor.getByLabel("站点名称").fill("测试友邻");
    await visitor.getByLabel("站点地址").fill("https://example.org");
    await visitor.getByRole("button", { name: "提交申请" }).click();
    await expect(visitor.getByText("申请已提交，等待站主审核。")).toBeVisible();
    await visitor.reload();
    await expect(visitor.getByText("测试友邻")).toHaveCount(0);
  } finally {
    await visitor.close();
  }
  await p.goto("/admin/links");
  await p.getByRole("button", { name: "通过", exact: true }).click();
  await expect(p.getByText(/已公开 · 未分组/)).toBeVisible();
  await p.goto("/links");
  await expect(p.locator(".friend-grid a")).toHaveAttribute(
    "href",
    "https://example.org",
  );
  await expect(p.locator(".rotation-list")).toContainText("测试友邻");
  await p.goto("/admin/links");
  await p.getByRole("button", { name: "暂停", exact: true }).click();
  await expect(p.getByText(/已暂停 · 未分组/)).toBeVisible();
  await p.goto("/links");
  await expect(p.getByText("测试友邻")).toHaveCount(0);
  await p.setViewportSize({ width: 1440, height: 900 });
  await p.goto("/admin/links");
  for (let i = 1; i <= 4; i++) {
    await p.getByRole("button", { name: "新增友链" }).click();
    await p.getByLabel("站点名称").fill("邻居" + i);
    await p.getByLabel("站点地址").fill("https://site" + i + ".example.org");
    await p.getByRole("button", { name: "添加并公开" }).click();
    await expect(p.getByText("邻居" + i + " ↗")).toBeVisible();
  }
  await p.goto("/links");
  const batch = p.locator(".rotation-list a");
  await expect(batch).toHaveCount(3);
  const first = await batch.allTextContents();
  await p.getByRole("button", { name: "换一批友链" }).click();
  expect(new Set([...first, ...(await batch.allTextContents())]).size).toBe(4);
  await p.setViewportSize({ width: 320, height: 780 });
  await p.goto("/admin");
  await p.getByLabel("切换侧栏").click();
  await p.getByRole("dialog").getByText("全部文章").click();
  await expect(p).toHaveURL(/admin\/posts/);
});

test("整库导入还原路径、共享图片和双向链接", async ({ page: p }) => {
  await login(p);
  await p.goto("/admin/posts");
  await p.getByText("Obsidian 笔记库", { exact: true }).click();
  const files = {
    "笔记/首页.md": strToU8(
      "首页 [[课程/复习#重点|下一篇]]\n\n![[附件/湖.png|320]]",
    ),
    "课程/复习.md": strToU8(
      "## 重点\n[返回](../笔记/首页.md)\n\n![图](../附件/湖.png)",
    ),
    "附件/湖.png": Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
      "base64",
    ),
  };
  await p.getByLabel("选择笔记库 ZIP").setInputFiles({
    name: "library.zip",
    mimeType: "application/zip",
    buffer: Buffer.from(zipSync(files)),
  });
  await p.getByText("批量导入草稿").click();
  await expect(p.getByText("已导入 2 篇草稿")).toBeVisible();
  const download = p.waitForEvent("download", { timeout: 12000 });
  await p.getByText("导出整个笔记库").click();
  const zip = unzipSync(await readFile(await (await download).path()));
  for (const [name, content] of Object.entries(files)) {
    if (name.endsWith("md"))
      expect(strFromU8(zip[name])).toContain(strFromU8(content));
    else expect(Buffer.from(zip[name])).toEqual(content);
  }
  const list = (
    await (await p.request.get("/api/v1/admin/articles?limit=100")).json()
  ).data;
  const post = list.find((v: { title: string }) => v.title === "首页");
  expect(post.body).toContain("/posts/");
  await p.goto("/admin/posts/" + post.id);
  const x = (await p.locator(".note-title").boundingBox())!.x;
  await p.getByRole("button", { name: "文章属性" }).click();
  expect((await p.locator(".note-title").boundingBox())!.x).toEqual(x);
  await p.keyboard.press("Escape");
  await p.getByTitle("资源链接").click();
  await expect(
    p.getByRole("heading", { name: /链接到当前笔记.*1 篇/ }),
  ).toBeVisible();
  await expect(p.locator(".note-references a")).toHaveCount(1);
  await p.locator(".resource > button").first().click();
  await expect(p.getByText("打开笔记")).toBeVisible();
  await p.keyboard.press("Escape");

  await expect(p.locator(".bn-editor img").first()).toHaveJSProperty(
    "naturalWidth",
    1,
  );
  await p
    .locator(".bn-editor p")
    .first()
    .click({ position: { x: 1, y: 10 } });
  await p.keyboard.insertText("新增中文 ");
  await p.getByRole("button", { name: "保存草稿" }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已保存",
  );
  await p.goto("/admin/posts");
  await p.getByText("Obsidian 笔记库", { exact: true }).click();
  const edited = p.waitForEvent("download");
  await p.getByText("导出整个笔记库").click();
  const archive = unzipSync(await readFile(await (await edited).path()));
  expect(strFromU8(archive["笔记/首页.md"])).toContain(
    "新增中文 " + strFromU8(files["笔记/首页.md"]),
  );
  expect(Buffer.from(archive["附件/湖.png"])).toEqual(files["附件/湖.png"]);
  await p.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await p.goto("/admin/posts/" + post.id);
  await p.getByTitle("资源链接").click();
  await p.locator(".resource > button").last().click();
  const downloaded = p.waitForEvent("download");
  await p.getByText("下载附件").click();
  expect(await readFile(await (await downloaded).path())).toEqual(
    files["附件/湖.png"],
  );
  await p.getByRole("dialog").getByText("复制", { exact: true }).click();
  await expect(p.getByText("已复制", { exact: true })).toBeVisible();
  await p.keyboard.press("Escape");
  await p.locator(".bn-editor p").first().click();
  await p.keyboard.press("ControlOrMeta+v");
  await expect(p.locator(".bn-editor img")).toHaveCount(2);
  await p.getByRole("button", { name: "阅读模式" }).click();
  await expect(p.locator(".reading img")).toHaveCount(2);
});

test("BlockNote 快捷菜单、源码、阅读和草稿重载", async ({ page: p }) => {
  await login(p);
  await test.step("媒体块共用上传窗口，快捷栏与占位按钮对齐", () =>
    mediaBlocks(p));
  await p.goto("/admin/posts/new");
  await p.locator(".bn-editor").click();
  await p.keyboard.type("/");
  await p.getByText("二级标题", { exact: true }).click();
  await p.keyboard.insertText("块标题");
  await p.keyboard.press("Enter");
  await p.keyboard.insertText("[[首页|文章]] ==重点==");
  for (let i = 0; i < 3; i++) await p.keyboard.press("Enter");
  await p.keyboard.insertText("  空  格  ");
  const distance = () =>
    p
      .locator(".bn-editor p, .reading > p")
      .evaluateAll(
        (ps) =>
          ps.at(-1)!.getBoundingClientRect().top -
          ps[0].getBoundingClientRect().top,
      );
  const before = await distance();
  await p.getByRole("button", { name: "Markdown 源码" }).click();
  await expect(p.locator(".cm-content")).toContainText("## 块标题");
  await expect(p.locator(".cm-content")).toContainText(
    "[[首页|文章]] ==重点==",
  );
  await p.getByRole("button", { name: "阅读模式" }).click();
  await expect(p.getByRole("heading", { name: "块标题" })).toBeVisible();
  expect(await distance()).toBeCloseTo(before, 0);
  expect(await p.locator(".reading > p").last().textContent()).toBe(
    "  空  格  ",
  );
  await p.getByRole("button", { name: "块编辑" }).click();
  await p.getByPlaceholder("文章标题").fill("块编辑文章");
  await p.getByRole("button", { name: "保存草稿" }).click();
  await expect(p.getByRole("status", { name: "保存状态" })).toHaveText(
    "已保存",
  );
  await expect(p).not.toHaveURL(/posts\/new/);
  await p.reload();
  await expect(p.locator(".bn-editor")).toContainText("[[首页|文章]] ==重点==");
  await expect(p.locator(".bn-editor p")).toHaveCount(4);
  expect(await p.locator(".bn-editor p").last().textContent()).toBe(
    "  空  格  ",
  );
});
test("自动草稿仅保留最新一份，手动版本可对比，块色跨模式保留", async ({
  page: p,
}) => {
  await login(p);
  const mode = (name: string) =>
    p.getByRole("button", { name, exact: true }).click();
  await mode("Markdown 源码");
  await p.locator(".cm-content").fill("初稿");
  await p.getByPlaceholder("文章标题").fill("自动保存校验");
  await mode("保存草稿");
  const status = p.getByRole("status", { name: "保存状态" });
  await expect(status).toHaveText("已保存");
  const id = p.url().split("/").pop();
  const revisions = async () =>
    (
      await (
        await p.request.get("/api/v1/admin/articles/" + id + "/revisions")
      ).json()
    ).data;
  await p.clock.install();
  for (const text of ["中间稿", "最终稿"]) {
    await p.locator(".cm-content").fill("<!--kc-color:red:orange-->\n" + text);
    await p.clock.fastForward(4000);
    await expect(status).toHaveText("未保存");
    await p.clock.fastForward(12000);
    await expect(status).toHaveText("已自动保存");
    const rows = await revisions();
    expect(rows).toHaveLength(2);
    expect(rows[0].autosave).toBe(true);
    expect(rows[0].body).toContain(text);
    expect(rows[1].body).toBe("初稿");
  }
  await mode("保存草稿");
  await expect(status).toHaveText("已保存");
  expect(await revisions()).toHaveLength(2);
  await p.reload();
  await expect(p.locator(".bn-editor")).toContainText("最终稿");
  const block = p.locator(".bn-editor [data-background-color=orange]").first();
  await expect(block).toBeVisible();
  const color = await block.evaluate(
    (el) => getComputedStyle(el).backgroundColor,
  );
  await p.locator(".bn-editor p").first().hover();
  await p.locator(".bn-side-menu button").last().click();
  await p.getByText("颜色", { exact: true }).hover();
  await p.getByText("蓝色").first().click();
  await mode("阅读模式");
  await expect(p.locator(".reading p")).toHaveAttribute("data-ink", "blue");
  await expect(p.locator(".reading p")).toHaveCSS("background-color", color);
  await p.getByTitle("历史版本").click();
  await p.locator(".version").first().click();
  await expect(p.locator(".changes .added").last()).toContainText("最终稿");
  await expect(p.locator(".changes .removed")).toContainText("初稿");
  await mode("完整查看");
  await expect(p.getByRole("dialog").locator(".reading")).toContainText(
    "最终稿",
  );

  await expect(p.getByRole("button", { name: "删除版本" })).toHaveCount(0);
  await p.keyboard.press("Escape");
  await p.locator(".version").last().click();
  await mode("删除版本");
  await mode("取消");
  expect(await revisions()).toHaveLength(2);
  await mode("删除版本");
  await mode("确认");
  await expect(p.locator(".version")).toHaveCount(1);
  const remaining = await revisions();
  expect(remaining).toHaveLength(1);
  expect(remaining[0].body).toContain("最终稿");
  await mode("Markdown 源码");
  for (const body of ["修订甲", "修订乙"]) {
    await p.locator(".cm-content").fill(body);
    await mode("保存草稿");
    await expect(status).toHaveText("已保存");
  }
  await expect(p.locator(".version")).toHaveCount(3);
  await expect(p.locator(".history-row input").first()).toBeDisabled();
  const rows = await revisions();
  const csrf = (await (await p.request.get("/api/v1/auth/csrf")).json()).data
    .token;
  for (const [invalid, status] of [
    [rows[0].revision, 409],
    [1, 404],
  ]) {
    const response = await p.request.delete(
      "/api/v1/admin/articles/" + id + "/revisions",
      {
        headers: { "X-CSRF-Token": csrf, Origin: new URL(p.url()).origin },
        data: { revisions: [rows[1].revision, invalid] },
      },
    );
    expect(response.status()).toBe(status);
    expect(await revisions()).toHaveLength(3);
  }
  await p.getByLabel("全选已加载").check();
  await mode("批量删除 (2)");
  await mode("取消");
  expect(await revisions()).toHaveLength(3);
  await mode("批量删除 (2)");
  await mode("确认");
  await expect(p.locator(".version")).toHaveCount(1);
  expect((await revisions()).map((v: { body: string }) => v.body)).toEqual([
    "修订乙",
  ]);
});

test("代码块语言与深浅主题在编辑和阅读中保持一致", async ({ page: p }) => {
  await login(p);
  const mode = (name: string) =>
    p.getByRole("button", { name, exact: true }).click();
  await mode("Markdown 源码");
  await p.locator(".cm-content").fill("```js\nconst answer = 42;\n```");
  await mode("块编辑");
  const block = p.locator('.bn-editor [data-content-type="codeBlock"]');
  await p.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  const language = block.getByRole("button", { name: "代码语言" });
  await expect(language).toHaveText("JavaScript");
  await block.getByRole("button", { name: "复制代码" }).click();
  await expect
    .poll(() => p.evaluate(() => navigator.clipboard.readText()))
    .toBe("const answer = 42;");
  await expect(block.locator(".hljs-keyword")).toHaveText("const");
  await block.locator(".hljs-keyword").click();
  await p.keyboard.press(
    process.platform === "darwin" ? "Meta+ArrowRight" : "End",
  );
  await p.keyboard.insertText(" // 最新");
  await expect(block.locator("code")).toHaveText("const answer = 42; // 最新");
  await block.getByRole("button", { name: "复制代码" }).click();
  await expect
    .poll(() => p.evaluate(() => navigator.clipboard.readText()))
    .toBe("const answer = 42; // 最新");
  await language.click();
  const search = p.getByRole("textbox", { name: "搜索语言" });
  await search.fill("ts");
  await p.getByRole("button", { name: "TypeScript", exact: true }).click();
  await expect(language).toHaveText("TypeScript");
  const theme = async (name: string) => {
    await mode("切换主题");
    await p.getByRole("menuitem", { name }).click();
  };
  await theme("浅色");
  await expect(block).toHaveCSS("background-color", "rgb(251, 251, 253)");
  await theme("深色");
  await expect(block).toHaveCSS("background-color", "rgb(28, 29, 34)");
  await mode("Markdown 源码");
  await expect(p.locator(".cm-content")).toContainText("```typescript");
  await mode("阅读模式");
  const snippet = p.locator(".reading .snippet");
  await expect(snippet.locator(".hljs-keyword")).toHaveText("const");
  await expect(snippet).toHaveCSS("background-color", "rgb(28, 29, 34)");
  await theme("浅色");
  await expect(snippet).toHaveCSS("background-color", "rgb(251, 251, 253)");
});

async function mediaBlocks(p: Page) {
  await p.getByText("添加封面").click();
  await p.getByText("上传本地图片").click();
  await expect(p.getByRole("group", { name: "文件拖放区" })).toBeVisible();
  await p.keyboard.press("Escape");
  for (const kind of ["图片", "音频", "视频", "文件"]) {
    await p.goto("/admin/posts/new");
    await p.locator(".bn-editor").click();
    await p.keyboard.type("/");
    await p
      .locator(".bn-suggestion-menu")
      .getByText(kind, { exact: true })
      .click();
    const dialog = p.getByRole("dialog", { name: "上传" + kind });
    await expect(
      dialog.getByRole("group", { name: "文件拖放区" }),
    ).toBeVisible();
    await p.keyboard.press("Escape");
    const target = p.locator(".bn-add-file-button").first();
    await target.hover();
    await expect
      .poll(() =>
        target.evaluate((el) => {
          const menu = document
            .querySelector(".bn-side-menu")
            ?.getBoundingClientRect();
          const box = el.getBoundingClientRect();
          return menu
            ? Math.abs(menu.top + menu.height / 2 - box.top - box.height / 2)
            : Infinity;
        }),
      )
      .toBeLessThan(2);
    if (kind === "文件") {
      await target.click();
      await dialog.getByRole("group", { name: "文件拖放区" }).evaluate((el) => {
        const dataTransfer = new DataTransfer();
        dataTransfer.items.add(new File(["sample"], "example.7z"));
        dataTransfer.items.add(new File(["example"], "example.markdown"));
        el.dispatchEvent(
          new DragEvent("drop", { bubbles: true, dataTransfer }),
        );
      });
      await dialog.getByRole("button", { name: "开始上传" }).click();
      await expect(dialog).toHaveCount(0);
      await p.getByRole("button", { name: "Markdown 源码" }).click();
      await expect(p.locator(".cm-content")).toContainText(
        "[example.7z](asset:",
      );
      await expect(p.locator(".cm-content")).toContainText(
        "[example.markdown](asset:",
      );
      await p.goto("/admin/media");
      await p.getByRole("button", { name: "压缩包", exact: true }).click();
      await expect(p.getByText("example.7z", { exact: true })).toBeVisible();
      await p.getByRole("button", { name: "文档", exact: true }).click();
      await expect(
        p.getByText("example.markdown", { exact: true }),
      ).toBeVisible();
    }
  }
}

test("Claude 爬虫只能读取抓取规则，其他搜索引擎可访问公开内容", async ({
  request,
}) => {
  const get = (path: string, agent: string) =>
    request.get(path, { headers: { "User-Agent": agent }, maxRedirects: 0 });
  const rules = await get("/robots.txt", "ClaudeBot");
  expect(rules.status()).toBe(200);
  const groups = (await rules.text()).split(/\n\n/);
  for (const bot of ["ClaudeBot", "Claude-SearchBot", "Claude-User"]) {
    expect(groups.find((g) => g.includes("User-Agent: " + bot))).toMatch(
      /^Disallow: \/$/m,
    );
    const response = await get(
      "/posts/demo",
      `Mozilla/5.0 (compatible; ${bot}/1.0)`,
    );
    expect(response.status()).toBe(403);
    expect(response.headers()["cache-control"]).toContain("no-store");
  }
  expect((await get("/rss.xml", "claudebot")).status()).toBe(403);
  expect((await get("/api/v1/blog/site", "Claude-User")).status()).toBe(403);
  for (const agent of [
    "Googlebot",
    "bingbot",
    "Baiduspider",
    "Mozilla/5.0",
    "NotClaudeBot",
  ])
    expect((await get("/", agent)).status()).toBe(200);
  expect((await get("/admin/posts", "Mozilla/5.0")).status()).toBe(307);
});

test("切换管理页复用短期列表缓存", async ({ page }) => {
  await login(page);
  await page.goto("/admin/links");
  const nav = page.locator(".sidebar:visible nav");
  const requests: string[] = [];
  page.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/admin/users") requests.push(path);
  });
  const users = nav.getByRole("link", { name: "用户管理" });
  await users.hover();
  await users.focus();
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
  expect(requests).toHaveLength(0);
  for (const name of ["用户管理", "页面管理", "用户管理"]) {
    await nav.getByRole("link", { name }).click();
    await expect(
      page.getByRole("heading", { name, exact: true }),
    ).toBeVisible();
    if (name === "用户管理")
      await expect(page.getByText("正在读取用户…")).toHaveCount(0);
  }
  expect(requests).toHaveLength(1);
});

test("文章与媒体库切页复用缩略图，私有副本重新鉴权", async ({
  page,
  request,
}) => {
  await login(page);
  const token = (await (await page.request.get("/api/v1/auth/csrf")).json())
    .data.token;
  const headers = { "X-CSRF-Token": token, Origin: new URL(page.url()).origin };
  const raw = await readFile("public/hero-valley.webp");
  const admin = "/api/v1/admin/";
  const upload = await page.request.post(admin + "uploads", {
    headers,
    data: { name: "valley.webp", size: raw.length },
  });
  const id = (await upload.json()).data.id;
  const saved = await page.request.put(admin + "uploads/" + id + "/bytes", {
    headers: { ...headers, "Content-Type": "application/octet-stream" },
    data: raw,
  });
  const asset = (await saved.json()).data;
  const file = admin + "files/" + asset.id;
  const thumb = file + "/bytes?thumb=160";
  const privateImage = await page.request.get(thumb);
  expect(privateImage.headers()["cache-control"]).toContain("no-cache");
  const conditional = {
    headers: { "If-None-Match": privateImage.headers().etag },
  };
  expect((await page.request.get(thumb, conditional)).status()).toBe(304);
  expect((await request.get(thumb, conditional)).status()).toBe(401);
  const nav = page.locator(".sidebar:visible nav");
  const go = async (name: string) => {
    await nav.getByRole("link", { name, exact: true }).click();
    await expect(
      page.getByRole("heading", { name, exact: true }),
    ).toBeVisible();
  };
  await page.goto("/admin/media");
  const tile = page.locator('.thumbnail img[alt="valley.webp"]');
  await expect(tile).toHaveJSProperty("naturalWidth", 640);
  const privateURL = await tile.evaluate((img: HTMLImageElement) => img.src);
  expect(privateURL).toContain(file + "/bytes?");
  await go("友链管理");
  await go("媒体库");
  await expect(tile).toHaveJSProperty("naturalWidth", 640);
  const transfers = await page.evaluate(
    (url) =>
      (performance.getEntriesByName(url) as PerformanceResourceTiming[]).map(
        (entry) => entry.transferSize,
      ),
    privateURL,
  );
  // A 304 counts as 300 bytes of headers in Chromium Resource Timing.
  // Chromium 对 304 只计入 300 字节的响应头。
  expect(transfers.filter((bytes) => bytes > 300)).toHaveLength(1);
  expect(
    (
      await page.request.patch(file, {
        headers,
        data: { visibility: "public", expected_generation: asset.generation },
      })
    ).ok(),
  ).toBeTruthy();
  const title = "缩略图复用";
  const post = await page.request.post(admin + "articles", {
    headers,
    data: {
      title,
      slug: "cache-test",
      body: "图片",
      cover: asset.id,
      tags: [],
    },
  });
  expect(post.ok(), await post.text()).toBeTruthy();
  const summary = await page.request.get(
    admin +
      "articles?page=1&compact=1&covers=1&q=" +
      encodeURIComponent("图片"),
  );
  const row = (await summary.json()).data.rows.find(
    (a: { title: string }) => a.title === title,
  );
  expect(row.word_count).toBe(2);
  expect(row.body || "").toBe("");
  expect(row.cover_public).toBe(true);
  expect(row.cover_generation).toBeGreaterThan(asset.generation);
  const preloads: string[] = [];
  page.on("request", (r) => {
    if (r.headers()["next-router-prefetch"]) preloads.push(r.url());
  });
  await page.goto("/admin/posts");
  const start = await page.evaluate(() => performance.timeOrigin);
  for (const [name, locator, width] of [
    [
      "全部文章",
      page.locator("tr").filter({ hasText: title }).locator("img.list-cover"),
      160,
    ],
    ["媒体库", tile, 640],
  ] as const) {
    if (width === 640) await go(name);
    const read = async () => {
      await expect(locator).toHaveJSProperty("naturalWidth", width);
      return locator.evaluate(async (el: HTMLImageElement) => {
        await el.decode();
        return (
          performance.getEntriesByName(el.src) as PerformanceResourceTiming[]
        ).map((r) => ({ bytes: r.encodedBodySize, transfer: r.transferSize }));
      });
    };
    const first = await read();
    expect(first[0].transfer).toBeGreaterThan(0);
    expect(first[0].bytes).toBeGreaterThan(0);
    await expect(locator).toHaveAttribute("loading", "lazy");
    await expect(locator).toHaveAttribute("data-ready", "");
    expect(first[0].bytes).toBeLessThan(raw.length);
    await go("友链管理");
    await go(name);
    const second = await read();
    expect(second.length).toBeGreaterThan(0);
    expect(second.filter((r) => r.transfer > 0)).toEqual([first[0]]);
    expect(await page.evaluate(() => performance.timeOrigin)).toBe(start);
  }
  expect(preloads).toEqual([]);
});

test("点击页面后并行取数，保存后只刷新关联数据", async ({ page }) => {
  await login(page);
  await page.goto("/admin/pages/new");
  await page.getByLabel("页面标题").fill("导航样本");
  await page.getByLabel("访问别名").fill("nav-sample");
  await page.locator(".cm-content").fill("导航正文");
  const save = page.getByRole("button", { name: "保存草稿", exact: true });
  await save.click();
  await expect(page).toHaveURL(/admin\/pages\/[a-f0-9-]{36}$/);
  const path = new URL(page.url()).pathname;
  await page.goto("/admin/pages");
  const edit = page.getByRole("link", { name: /导航样本/ });
  await edit.waitFor();
  const reads: string[] = [];
  page.on("request", (req) => {
    const url = new URL(req.url()).pathname;
    if (req.method() === "GET" && url.startsWith("/api/v1/")) reads.push(url);
  });
  await edit.hover();
  await edit.focus();
  expect(reads).not.toContain("/api/v1" + path);
  let release!: () => void;
  const allowRoute = new Promise<void>((r) => {
    release = r;
  });
  await page.route(
    (url) => url.pathname === path,
    async (route) => {
      await allowRoute;
      await route.continue();
    },
  );
  const detail = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/v1" + path,
    { timeout: 5000 },
  );
  try {
    await edit.click();
    expect((await detail).ok()).toBeTruthy();
  } finally {
    release();
  }
  await expect(page.getByLabel("页面标题")).toHaveValue("导航样本");
  expect(reads.filter((u) => u === "/api/v1" + path)).toHaveLength(1);
  reads.length = 0;
  await page.getByLabel("页面标题").fill("导航更新");
  await save.click();
  await expect(page.getByText("已保存", { exact: true })).toBeVisible();
  expect(reads).not.toContain("/api/v1/users/me");
  expect(reads).not.toContain("/api/v1/blog/site");
  await page.getByRole("link", { name: "返回页面管理" }).click();
  await expect(page.getByRole("link", { name: /导航更新/ })).toBeVisible();
});

test("侧栏管理按页面和设备展示已保存的卡片", async ({ page: p }) => {
  await login(p);
  await p.goto("/admin/pages");
  await p.getByRole("button", { name: "侧栏管理" }).click();
  const dialog = p.getByRole("dialog");
  await dialog.getByLabel("添加组件").selectOption("markdown");
  await dialog.getByLabel("组件标题").fill("自定义推荐");
  await dialog.getByLabel("Markdown 内容").fill("**侧栏测试**");
  await expect(dialog.locator(".rail-markdown strong")).toHaveText("侧栏测试");
  await dialog.getByRole("switch", { name: "分类", exact: true }).click();
  await dialog.getByLabel("展示设备").selectOption("desktop");
  await dialog.getByLabel("预览设备").selectOption("mobile");
  await expect(dialog.locator(".rail-markdown")).toHaveCount(0);
  await dialog.getByLabel("预览设备").selectOption("desktop");
  await dialog
    .getByRole("button", { name: "上移", exact: true })
    .last()
    .click();
  await dialog.getByRole("button", { name: "保存设置" }).click();
  await expect(dialog.getByText("已保存")).toBeVisible();
  await p.goto("/");
  await expect(p.locator(".rail-markdown strong")).toHaveText("侧栏测试");
  await p.setViewportSize({ width: 1440, height: 1800 });
  const custom = p.locator(".rail-item > section:has(.rail-markdown)");
  await p.locator(".home-stage[data-ready] .hero-down").click();
  await expect(custom.locator(":scope > canvas")).toHaveCount(1);
  await expect(custom.locator("h3")).toHaveCSS("clip-path", /inset/);
  await expect(custom.locator("canvas")).toHaveCount(0);
  await expect(custom.locator("h3")).toHaveCSS("clip-path", "none");
  await expect(
    p.locator(".rail-item").last().locator(".site-counts"),
  ).toHaveCount(1);
  await p.setViewportSize({ width: 390, height: 850 });
  await expect(p.locator(".rail-markdown")).toBeHidden();
  await p.setViewportSize({ width: 1440, height: 1000 });
  await p.goto("/categories");
  await expect(p.locator(".rail-markdown")).toHaveCount(0);

  await p.goto("/admin/pages");
  await p.getByRole("button", { name: "侧栏管理" }).click();
  const remove = dialog.getByRole("button", { name: "移除", exact: true });
  await expect(remove).toHaveCount(6);
  for (let i = 0; i < 6; i++) await remove.first().click();
  await dialog.getByRole("button", { name: "保存设置" }).click();
  await expect(dialog.getByText("已保存")).toBeVisible();
  await p.goto("/");
  await expect(p.locator(".feed")).toBeAttached();
  await expect(p.locator(".rail")).toHaveCount(0);
  await p.goto("/admin/pages");
  await p.getByRole("button", { name: "侧栏管理" }).click();
  await dialog.getByRole("button", { name: "恢复默认" }).click();
  await p.getByRole("button", { name: "确认", exact: true }).click();
  await expect(remove).toHaveCount(5);
  await dialog.getByRole("button", { name: "保存设置" }).click();
  await expect(dialog.getByText("已保存")).toBeVisible();
  await p.goto("/");
  await expect(p.locator(".rail .profile")).toHaveCount(1);
});

test("站主关闭首页动效后直接翻页并可重新开启", async ({ page }) => {
  await login(page);
  const stage = page.locator(".home-stage[data-ready]");
  for (const enabled of [false, true]) {
    await page.goto("/admin/settings");
    await page.getByRole("button", { name: "外观", exact: true }).click();
    const toggle = page.getByRole("switch", { name: "首页动效" });
    await expect(toggle).toBeChecked({ checked: !enabled });
    await toggle.click();
    await page.getByRole("button", { name: "保存设置" }).click();
    await expect(page.getByText("已保存")).toBeVisible();
    await page.goto("/");
    await expect(stage.locator(".home-hero")).toBeVisible();
    const instant = await stage.evaluate((root) => {
      root.querySelector<HTMLElement>(".hero-down")!.click();
      return (
        root.hasAttribute("data-docked") && !root.hasAttribute("data-turning")
      );
    });
    expect(instant).toBe(!enabled);
    if (enabled) {
      await expect(stage.locator(".home-fragments")).toBeVisible();
      await expect(
        stage.locator(".rail-item > section > canvas").first(),
      ).toBeAttached();
    } else {
      await expect(stage.locator("#feed")).toHaveJSProperty("inert", false);
      await expect(
        stage.locator("canvas, [data-queued], [data-forming]"),
      ).toHaveCount(0);
      await page.keyboard.press("PageUp");
      await expect(stage.locator(".home-hero")).toBeVisible();
      await expect(stage.locator("canvas")).toHaveCount(0);
    }
  }
});
