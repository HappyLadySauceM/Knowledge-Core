import { test, expect } from "@playwright/test";

test("手机端读者注册、修改资料和密码、退出及回跳", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/?page=1");
  const site = await (await page.request.get("/api/v1/blog/site")).json();
  await expect(page.locator(".wordmark")).toHaveText(site.data.title);
  await page.getByRole("link", { name: "登录", exact: true }).click();
  await page.getByRole("link", { name: "注册账号" }).click();
  await expect(page.getByRole("heading", { name: "创建账号" })).toBeVisible();
  await page.locator("input[autocomplete=username]").fill("reader02");
  await page.getByLabel("邮箱").fill("reader02@example.com");
  await page.locator("input[type=password]").first().fill("Reader-demo#2026!");
  await page.getByLabel("确认密码").fill("Reader-demo#2026!");
  await page.getByRole("button", { name: "注册并登录" }).click();
  await expect(page).toHaveURL(/\/?\?page=1$/);
  await page.getByRole("button", { name: /个人中心/ }).click();
  const drawer = page.getByRole("dialog", { name: "个人中心" });
  await expect(drawer).toBeVisible();
  expect(await drawer.evaluate((el) => el.getBoundingClientRect().width)).toBe(
    await page.evaluate(() => document.body.clientWidth),
  );
  await expect(drawer.getByRole("link", { name: "管理后台" })).toHaveCount(0);
  await expect(page).toHaveURL(/\/?\?page=1$/);
  await expect(drawer.getByLabel("评论昵称")).toBeVisible();
  await page.getByLabel("评论昵称").fill("林间读者");
  await page.getByRole("button", { name: "保存个人资料" }).click();
  await expect(page.getByText("个人资料已保存")).toBeVisible();
  await page.getByRole("button", { name: "账号安全" }).click();
  await page.getByLabel("当前密码").fill("Reader-demo#2026!");
  await page.locator("[name=new_password]").fill("Reader-changed#2026!");
  await page.getByLabel("确认新密码").fill("Reader-changed#2026!");
  await page.getByRole("button", { name: "更新密码" }).click();
  await expect(page.getByText("密码已更新。")).toBeVisible();
  await drawer.getByRole("button", { name: "关闭", exact: true }).click();
  await expect(drawer).toBeHidden();
  await expect(page).toHaveURL(/\/?\?page=1$/);
  await page.goto("/admin");
  await expect(page).toHaveURL(/\/account$/);
  await page.getByRole("button", { name: "退出登录" }).click();
  await expect(
    page.getByRole("link", { name: "登录", exact: true }),
  ).toBeVisible();
  await page.goto("/login");
  await page.getByLabel("用户名或邮箱").fill("reader02");
  await page.getByLabel("密码", { exact: true }).fill("Reader-changed#2026!");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(
    page.getByRole("button", { name: /个人中心 · 林间读者/ }),
  ).toBeVisible();
});

test("读者资料隐私、后台管理与重置链接", async ({ page: p, browser }) => {
  await p.goto("/register");
  await p.locator("input[autocomplete=username]").fill("moonlight");
  await p.getByLabel("邮箱").fill("moonlight@example.org");
  await p.locator("input[type=password]").first().fill("Moonlight-demo#2026!");
  await p.getByLabel("确认密码").fill("Moonlight-demo#2026!");
  await p.getByRole("button", { name: "注册并登录" }).click();
  await expect(p.getByRole("button", { name: /个人中心/ })).toBeVisible();
  await p.getByRole("button", { name: /个人中心/ }).click();
  await p.getByRole("button", { name: "更换头像" }).click();
  await p.locator("input[type=file]").setInputFiles({
    name: "avatar.png",
    mimeType: "image/png",
    buffer: await p.screenshot({
      clip: { x: 0, y: 0, width: 80, height: 80 },
    }),
  });
  await p.getByRole("button", { name: "开始上传" }).click();
  await expect(p.getByText("头像已更新")).toBeVisible();
  await p.getByLabel("个人简介").fill("只给自己看的简介");
  await p.getByLabel("网站地址").fill("https://example.org");
  await p.getByLabel("网站可见范围").selectOption("public");
  await p.getByRole("button", { name: "社交资料" }).click();
  await p.getByRole("button", { name: "添加链接" }).click();
  await p.getByLabel("链接地址").fill("https://github.com/example");
  await p.getByLabel("链接1可见范围").selectOption("members");
  await p.getByRole("button", { name: "保存个人资料" }).click();
  await expect(p.getByText("个人资料已保存")).toBeVisible();
  await p.goto("/");
  await p.getByRole("button", { name: /个人中心/ }).hover();
  await expect(p.locator(".public-profile-card")).toHaveCount(0);
  await p.getByRole("button", { name: /个人中心/ }).click();
  await expect(p.getByRole("dialog", { name: "个人中心" })).toBeVisible();
  await expect(p.locator(".public-profile-card")).toHaveCount(0);
  await p.getByText("查看我的主页", { exact: false }).click();
  await expect(p.getByText("只给自己看的简介")).toBeVisible();
  const a = await browser.newPage({
    ignoreHTTPSErrors: true,
    baseURL: new URL(p.url()).origin,
  });
  await a.goto("/u/moonlight");
  await expect(a.getByText("https://example.org")).toBeVisible();
  await expect(a.getByText("只给自己看的简介")).toHaveCount(0);
  await expect(a.getByText("GitHub")).toHaveCount(0);
  await a.goto("/admin/users");
  await a.getByLabel("用户名或邮箱").fill("owner@example.com");
  await a.getByLabel("密码", { exact: true }).fill("Test-owner-password-2026!");
  await a.getByRole("button", { name: "登录", exact: true }).click();
  const portrait = a.locator(".desk-body > header .account-portrait");
  await portrait.hover();
  await expect(a.locator(".public-profile-card")).toHaveCount(0);
  await expect(portrait).toHaveCSS("outline-style", "none");
  await a.mouse.move(0, 0);
  await expect(a.locator(".public-profile-card")).toHaveCount(0);
  await a.getByRole("button", { name: /@moonlight/ }).click();

  await a.getByRole("button", { name: "禁用账号" }).click();
  await a.getByRole("button", { name: "确认", exact: true }).click();
  await a.getByRole("button", { name: "启用账号" }).click();
  await a.getByRole("button", { name: "确认", exact: true }).click();
  await a.getByRole("button", { name: "重置密码" }).click();
  await a.getByRole("button", { name: "确认", exact: true }).click();
  const link = await a.getByLabel("一次性重置链接").inputValue();
  await p.goto(link);
  await p.locator("input[name=password]").fill("Changed-moonlight#2026!");
  await p.getByLabel("确认新密码").fill("Changed-moonlight#2026!");
  await p.getByRole("button", { name: "保存新密码" }).click();
  await expect(p.getByText("已更新密码，重新登录")).toBeVisible();
  await a.close();
});

test("站主配置登录保护、审核记录并解除临时封禁", async ({ page: p }) => {
  await p.goto("/admin/security");
  await p.getByLabel("用户名或邮箱").fill("owner@example.com");
  await p.getByLabel("密码", { exact: true }).fill("Test-owner-password-2026!");
  await p.getByRole("button", { name: "登录", exact: true }).click();
  await expect(p.getByText("最近 24 小时")).toBeVisible();
  await expect(p.getByRole("heading", { name: "登录保护" })).toBeVisible();
  await expect(p.getByRole("heading", { name: "IP 限流" })).toBeVisible();
  await expect(p.getByRole("spinbutton")).toHaveCount(0);
  await p.getByText("调整登录次数和记录保留时间").click();
  await expect(p.getByRole("spinbutton")).toHaveCount(2);
  const before = (
    await (await p.request.get("/api/v1/admin/security/policy")).json()
  ).data;
  await p.getByLabel(/记录保留天数/).fill("45");
  await p.getByRole("button", { name: "保存策略" }).click();
  await expect(p.getByText("安全策略已更新。")).toBeVisible();
  const after = (
    await (await p.request.get("/api/v1/admin/security/policy")).json()
  ).data;
  expect(after).toEqual({ ...before, Days: 45, Version: after.Version });
  await p.getByRole("button", { name: "查看安全事件" }).click();
  await expect(p.getByLabel("搜索安全事件")).toBeVisible();
  await p.getByRole("button", { name: "封禁管理" }).click();
  await p.getByLabel("来源 IP", { exact: true }).fill("192.0.2.9");
  await p.getByLabel("原因").fill("临时测试");
  await p.getByRole("button", { name: "确认封禁" }).click();
  await expect(p.getByText(/192\.0\.2\.9 临时测试/)).toBeVisible();
  await p.getByRole("button", { name: "解除限制" }).click();
  await expect(p.getByText("已解除限制。")).toBeVisible();
  await p.goto("/admin/settings");
  await p.getByRole("button", { name: "邮件服务" }).click();
  await expect(p.getByLabel("SMTP 服务器")).toBeVisible();
  await p.getByRole("button", { name: "登录与注册" }).click();
  await expect(p.getByLabel("授权回调地址")).toHaveCount(4);
  await p.getByLabel("Client ID").first().fill("fixture-client");
  await p.getByLabel("Client Secret").first().fill("fixture-secret");
  await p.getByRole("button", { name: "保存配置" }).click();
  await expect(p.getByText("配置已保存。")).toBeVisible();
  await expect(p.getByLabel("Client Secret").first()).toHaveValue("");
});
