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
  await page.getByRole("button", { name: /个人菜单/ }).click();
  await expect(page.getByRole("menuitem", { name: "管理后台" })).toHaveCount(0);
  await page.getByRole("menuitem", { name: "个人中心" }).click();
  await page.getByLabel("评论昵称").fill("林间读者");
  await page.getByRole("button", { name: "保存昵称" }).click();
  await expect(page.getByText("昵称已保存。")).toBeVisible();
  await page.getByLabel("当前密码").fill("Reader-demo#2026!");
  await page.locator("[name=new_password]").fill("Reader-changed#2026!");
  await page.getByLabel("确认新密码").fill("Reader-changed#2026!");
  await page.getByRole("button", { name: "更新密码" }).click();
  await expect(page.getByText("密码已更新。")).toBeVisible();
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
    page.getByRole("button", { name: /个人菜单 · 林间读者/ }),
  ).toBeVisible();
});
