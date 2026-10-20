import { expect, test } from "@playwright/test";
test("persistent encrypted connection, independent Agent, real controlled model and CAS", async ({
  page,
  baseURL,
}) => {
  await page.goto("/login");
  await page.getByLabel("邮箱", { exact: true }).fill("owner@example.com");
  await page
    .getByLabel("密码", { exact: true })
    .fill("Test-owner-password-2026!");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/documents$/);
  await page.goto("/workspace/ai/agents");
  const modelPort = Number(new URL(baseURL!).port) - 3;
  await page.getByRole("button", { name: "新建连接", exact: true }).click();
  await page.getByLabel("连接名称").fill("Browser Connection");
  await page.getByLabel("服务端点").fill(`http://127.0.0.1:${modelPort}/v1`);
  await page.getByLabel("模型 ID").fill("controlled-model");
  await page.getByLabel("API 密钥").fill("browser-test-api-key");
  await page.getByRole("button", { name: "保存连接", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("配置已保存。");
  await page.reload();
  await expect(
    page.getByText("Browser Connection", { exact: true }),
  ).toBeVisible();
  const orgs = await (await page.request.get("/api/v1/organizations")).json(),
    prefix = `/api/v1/organizations/${orgs.data[0].id}`;
  const response = await page.request.get(prefix + "/model-connections"),
    raw = await response.text();
  expect(raw).not.toContain("browser-test-api-key");
  expect(raw).not.toContain("encrypted_key");
  const c = JSON.parse(raw).data.find(
    (v: { name: string }) => v.name === "Browser Connection",
  );
  expect(c.key_configured).toBe(true);
  await page.getByRole("button", { name: "新建 Agent", exact: true }).click();
  await page.getByLabel("Agent 名称").fill("Browser Agent");
  await page.getByLabel("职责", { exact: true }).fill("只写明确委托的草稿");
  await page
    .getByLabel("提示词", { exact: true })
    .fill("Never expand human authority");
  await page.getByRole("button", { name: "保存 Agent", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("配置已保存。");
  await page.reload();
  await expect(page.getByText("Browser Agent", { exact: true })).toBeVisible();
  page.on("dialog", (dialog) => dialog.accept());
  await page
    .getByRole("button", { name: "删除连接 Browser Connection", exact: true })
    .click();
  await expect(page.locator("main").getByRole("alert")).toContainText("Agent");
  await page
    .getByRole("button", { name: "编辑连接 Browser Connection", exact: true })
    .click();
  await page.getByLabel("连接名称").fill("local conflict");
  const token = (await (await page.request.get("/api/v1/auth/csrf")).json())
    .data.token;
  const remote = await page.request.patch(
    prefix + `/model-connections/${c.id}`,
    {
      headers: { Origin: baseURL!, "X-CSRF-Token": token },
      data: {
        name: "remote update",
        protocol: c.protocol,
        base_url: c.base_url,
        models: c.models,
        expected_version: c.version,
        api_key: "",
      },
    },
  );
  expect(remote.status()).toBe(200);
  await page.getByRole("button", { name: "保存连接", exact: true }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText(
    "版本冲突",
  );
  await expect(page.getByLabel("连接名称")).toHaveValue("local conflict");
  await expect(page.getByLabel("API 密钥", { exact: true })).toHaveValue("");
  await page.screenshot({
    path: test.info().outputPath("desktop-agent-connection-conflict.png"),
  });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page
      .getByRole("dialog")
      .evaluate((panel) => panel.scrollWidth <= panel.clientWidth),
  ).toBe(true);
  await page.screenshot({
    path: test.info().outputPath("mobile-agent-connection-conflict.png"),
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole("button", { name: "丢弃本地并重新载入配置" }).click();
  await expect(page.getByLabel("连接名称")).toHaveValue("remote update");
  await page.getByRole("button", { name: "关闭配置", exact: true }).click();
  await page
    .getByRole("button", { name: "验证连接 remote update", exact: true })
    .click();
  await expect(page.getByRole("status")).toContainText(
    "真实模型响应：受控模型响应",
  );
  await page
    .getByRole("button", { name: "编辑 Agent Browser Agent", exact: true })
    .click();
  await page.getByLabel("启用 Agent", { exact: true }).uncheck();
  await page.getByRole("button", { name: "保存 Agent", exact: true }).click();
  await expect(
    page.getByText("Browser Agent", { exact: true }).locator(".."),
  ).toContainText("停用");
  await page.goto("/workspace/organization");
  await expect(
    page.getByRole("heading", { name: "独立 Agent", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("Browser Agent · 停用", { exact: false }),
  ).toBeVisible();
  const members = await (await page.request.get(prefix + "/members")).json();
  expect(
    members.data.items.some(
      (m: { display_name: string }) => m.display_name === "Browser Agent",
    ),
  ).toBe(false);
});
