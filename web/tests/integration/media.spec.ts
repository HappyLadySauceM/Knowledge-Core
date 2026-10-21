import { expect, test, type Page, type Locator } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
async function manage(row: Locator) {
  const panel = row.locator("details");
  if (!(await panel.evaluate((node) => (node as HTMLDetailsElement).open)))
    await panel.locator("summary").click();
}
async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("用户名或邮箱").fill("owner@example.com");
  await page
    .getByLabel("密码", { exact: true })
    .fill("Test-owner-password-2026!");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/documents$/);
}
test("persistent bytes, text editing, Range, public reference guards and site images", async ({
  page,
  baseURL,
}) => {
  await login(page);
  await page.goto("/workspace/files");
  await page.getByLabel("上传文件", { exact: true }).setInputFiles({
    name: "large.bin",
    mimeType: "application/octet-stream",
    buffer: Buffer.alloc(2 * 1024 * 1024, 42),
  });
  await expect(
    page.getByRole("status").filter({ hasText: "large.bin：已保存" }),
  ).toBeVisible();
  await page.reload();
  await expect(page.getByText("large.bin", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "新建文本", exact: true }).click();
  await page.getByLabel("文件名", { exact: true }).fill("persistent.md");
  await page.getByLabel("文本内容").fill("saved text first");
  await page.getByRole("button", { name: "保存文本", exact: true }).click();
  await expect(page.getByRole("dialog")).not.toBeVisible();
  let row = page
    .locator("li")
    .filter({ has: page.getByText("persistent.md", { exact: true }) });
  await manage(row);
  await row.getByRole("button", { name: "编辑文本", exact: true }).click();
  await expect(page.getByLabel("文本内容")).toHaveValue("saved text first");
  await page.getByLabel("文本内容").fill("changed text second");
  await page.getByRole("button", { name: "保存文本", exact: true }).click();
  await expect(page.getByRole("dialog")).not.toBeVisible();
  await row.getByRole("button", { name: "设为公开", exact: true }).click();
  await expect(row).toContainText("公开 · 代次 3");
  const orgs = await (await page.request.get("/api/v1/organizations")).json();
  const prefix = `/api/v1/organizations/${orgs.data[0].id}`;
  const listed = await (await page.request.get(prefix + "/files")).json();
  const asset = listed.data.find(
    (a: { name: string }) => a.name === "persistent.md",
  );
  const bytes = await page.request.get(`${prefix}/files/${asset.id}/bytes`, {
    headers: { Range: "bytes=0-6" },
  });
  expect(bytes.status()).toBe(206);
  expect(await bytes.text()).toBe("changed");
  expect(bytes.headers()["content-range"]).toContain("bytes 0-6/");
  expect(bytes.headers()["x-content-type-options"]).toBe("nosniff");
  await page.goto("/workspace/documents/new");
  await page.getByLabel("标题", { exact: true }).fill("Attachment document");
  await page.getByLabel("永久链接标识").fill("attachment-document");
  await page
    .getByRole("textbox", { name: "Markdown 正文" })
    .fill(`[file](asset:${asset.id})`);
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/documents\/(?!new)[^/]+$/);
  await page.getByRole("button", { name: "发布已保存版本" }).click();
  await expect(page.getByRole("status")).toHaveText("已发布保存的版本。");
  const token = (await (await page.request.get("/api/v1/auth/csrf")).json())
    .data.token;
  const protectedDelete = await page.request.delete(
    `${prefix}/files/${asset.id}`,
    {
      headers: { Origin: baseURL!, "X-CSRF-Token": token },
      data: { expected_generation: 3 },
    },
  );
  expect(protectedDelete.status()).toBe(409);
  const protectedPrivate = await page.request.patch(
    `${prefix}/files/${asset.id}`,
    {
      headers: { Origin: baseURL!, "X-CSRF-Token": token },
      data: { expected_generation: 3, visibility: "private" },
    },
  );
  expect(protectedPrivate.status()).toBe(409);
  expect(
    (await page.request.get(`/api/v1/files/${asset.id}/bytes`)).status(),
  ).toBe(200);
  await page.goto("/workspace/files");
  row = page
    .locator("li")
    .filter({ has: page.getByText("persistent.md", { exact: true }) });
  await manage(row);
  page.once("dialog", (d) => d.accept());
  await row.getByLabel("覆盖 persistent.md", { exact: true }).setInputFiles({
    name: "replacement.md",
    mimeType: "text/markdown",
    buffer: Buffer.from("public replacement"),
  });
  await expect(
    page.getByRole("status").filter({ hasText: "replacement.md：已保存" }),
  ).toBeVisible();
  expect(
    await (await page.request.get(`/api/v1/files/${asset.id}/bytes`)).text(),
  ).toBe("public replacement");
  const png = Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a6SAAAAAASUVORK5CYII=",
    "base64",
  );
  await page.getByLabel("上传文件", { exact: true }).setInputFiles({
    name: "site-logo.png",
    mimeType: "image/png",
    buffer: png,
  });
  await expect(
    page.getByRole("status").filter({ hasText: "site-logo.png：已保存" }),
  ).toBeVisible();
  const image = page
    .locator("li")
    .filter({ has: page.getByText("site-logo.png", { exact: true }) });
  await manage(image);
  await image.getByRole("button", { name: "设为公开", exact: true }).click();
  await expect(image).toContainText("公开 · 代次 2");
  const categories = page.getByRole("complementary", { name: "附件分类" });
  await categories.getByRole("button", { name: "图片", exact: true }).click();
  await expect(image).toBeVisible();
  await expect(page.getByText("persistent.md", { exact: true })).toHaveCount(0);
  await categories
    .getByRole("button", { name: "所有附件", exact: true })
    .click();
  await expect(page.getByText("persistent.md", { exact: true })).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("desktop-files.png") });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({ path: test.info().outputPath("mobile-files.png") });
  await page.goto("/workspace/settings/site");
  await page
    .getByRole("button", { name: "选择Logo 素材", exact: true })
    .click();
  await page
    .getByRole("button", { name: "site-logo.png · 公开", exact: true })
    .click();
  await page.getByLabel("SEO 标题", { exact: true }).fill("Real site SEO");
  await page.getByRole("button", { name: "保存站点", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("站点设置已保存。");
  await page.reload();
  await expect(page.getByLabel("SEO 标题", { exact: true })).toHaveValue(
    "Real site SEO",
  );
  await expect(
    page.getByRole("img", { name: "Logo 素材预览", exact: true }),
  ).toBeVisible();
  const accessibility = await new AxeBuilder({ page }).analyze();
  expect(
    accessibility.violations.filter(
      (v) => v.impact === "serious" || v.impact === "critical",
    ),
  ).toEqual([]);
  await page.screenshot({
    path: test.info().outputPath("mobile-site-settings.png"),
  });
  await page.getByLabel("SEO 标题", { exact: true }).fill("Local site pending");
  const site = (await (await page.request.get("/api/v1/blog/site")).json())
    .data;
  const updated = await page.request.put(prefix + "/site", {
    headers: { Origin: baseURL!, "X-CSRF-Token": token },
    data: {
      title: site.title,
      description: "Remote site description",
      logo_asset_id: site.logo_asset_id,
      brand_color: site.brand_color,
      theme: site.theme,
      seo_title: site.seo_title,
      seo_description: site.seo_description,
      share_image_asset_id: site.share_image_asset_id,
      expected_version: site.version,
    },
  });
  expect(updated.status()).toBe(200);
  await page.getByRole("button", { name: "保存站点", exact: true }).click();
  await expect(page.getByRole("main").getByRole("alert")).toContainText(
    "本地输入保留",
  );
  await expect(page.getByLabel("SEO 标题", { exact: true })).toHaveValue(
    "Local site pending",
  );
  page.once("dialog", (dialog) => dialog.accept());
  await page
    .getByRole("button", { name: "丢弃本地并重新载入站点", exact: true })
    .click();
  await expect(page.getByLabel("SEO 标题", { exact: true })).toHaveValue(
    "Real site SEO",
  );
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto("/");
  await expect(page).toHaveTitle("Real site SEO");
  await expect(page.getByRole("img", { name: "站点 Logo" })).toBeVisible();
  await page.goto("/workspace/files");
  const referenced = page
    .locator("li")
    .filter({ has: page.getByText("site-logo.png", { exact: true }) });
  await manage(referenced);
  await referenced
    .getByRole("button", { name: "转为私有", exact: true })
    .click();
  await expect(page.getByRole("main").getByRole("alert")).toBeVisible();
  await page.getByRole("button", { name: "退出登录", exact: true }).click();
  const denied = await page.request.get(`${prefix}/files/${asset.id}/bytes`);
  expect(denied.status()).toBe(401);
  const publicBytes = await page.request.get(`/api/v1/files/${asset.id}/bytes`);
  expect(publicBytes.status()).toBe(200);
});
