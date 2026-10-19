import { expect, test } from "@playwright/test";
test("durable Eino tasks, explicit publication, proposals, cancellation and real due schedules", async ({
  page,
  baseURL,
}) => {
  test.setTimeout(120000);
  await page.goto("/login");
  await page.getByLabel("邮箱", { exact: true }).fill("owner@example.com");
  await page
    .getByLabel("密码", { exact: true })
    .fill("Test-owner-password-2026!");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/documents$/);
  const organizations = (
      await (await page.request.get("/api/v1/organizations")).json()
    ).data,
    org = organizations[0].id,
    prefix = `/api/v1/organizations/${org}`,
    token = (await (await page.request.get("/api/v1/auth/csrf")).json()).data
      .token,
    headers = { Origin: baseURL!, "X-CSRF-Token": token };
  async function post(path: string, data: unknown) {
    const r = await page.request.post(prefix + path, { headers, data });
    expect(r.status(), await r.text()).toBe(path === "/articles" ? 201 : 200);
    return (await r.json()).data;
  }
  const connection = await post("/model-connections", {
      name: "Execution connection",
      protocol: "openai",
      base_url: `http://127.0.0.1:${Number(new URL(baseURL!).port) - 3}/v1`,
      models: ["controlled-model"],
      api_key: "browser-test-api-key",
    }),
    agent = await post("/agents", {
      name: "Execution Writer",
      duty: "Execute only explicit actions",
      prompt: "Use only delegated tools",
      connection_id: connection.id,
      model: "controlled-model",
      enabled: true,
    }),
    name = "Execution document " + Date.now(),
    doc = await post("/articles", {
      title: name,
      slug: "execution-" + Date.now(),
      body: "human original",
      category: "",
      tags: [],
      visibility: "private",
    });
  async function create(title: string, mode = "edit", hold = false) {
    await page.goto("/workspace/ai/tasks");
    await page.getByRole("button", { name: "新建任务", exact: true }).click();
    await page.getByLabel("任务标题", { exact: true }).fill(title);
    await page
      .getByRole("combobox", { name: "执行 Agent", exact: true })
      .selectOption(agent.id);
    await page
      .getByLabel("明确执行指令", { exact: true })
      .fill("integration-execution " + (hold ? "hold" : mode));
    await page
      .getByRole("group", { name: "写入目标", exact: true })
      .getByLabel(new RegExp(name))
      .check();
    await page
      .getByRole("combobox", { name: "提交方式", exact: true })
      .selectOption(mode);
    if (mode === "publish")
      await page
        .getByRole("checkbox", {
          name: "我明确授权将本次保存的版本发布到公开站点",
        })
        .check();
    await page.getByRole("button", { name: "提交任务", exact: true }).click();
    await page.getByRole("link", { name: title, exact: true }).click();
    await expect(
      page.getByRole("heading", { name: title, exact: true }),
    ).toBeVisible();
    return page.url().split("/").at(-1)!;
  }
  const taskID = await create("真实草稿任务");
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 成功", exact: true }),
  ).toBeVisible({ timeout: 30000 });
  await expect(page.getByText(/write_document · edit/)).toBeVisible();
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 成功", exact: true }),
  ).toBeVisible();
  let saved = (
    await (await page.request.get(prefix + `/articles/${doc.id}`)).json()
  ).data;
  expect(saved.body).toContain("真实任务产物");
  expect(saved.revision).toBe(2);
  expect(saved.published_revision).toBe(0);
  expect(
    (await page.request.get(`/api/v1/blog/articles/${doc.slug}`)).status(),
  ).toBe(404);
  await page.getByRole("button", { name: "以原发起者重试新 run" }).click();
  await expect(
    page.getByRole("heading", { name: "执行 #2 · 成功", exact: true }),
  ).toBeVisible({ timeout: 30000 });
  const history = (
    await (await page.request.get(prefix + `/tasks/${taskID}/runs`)).json()
  ).data;
  expect(history).toHaveLength(2);
  expect(history[0].snapshot).toBeUndefined();
  await create("明确发布任务", "publish");
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 成功", exact: true }),
  ).toBeVisible({ timeout: 30000 });
  saved = (
    await (await page.request.get(prefix + `/articles/${doc.id}`)).json()
  ).data;
  expect(saved.published_revision).toBe(saved.revision);
  const publishedRevision = saved.revision;
  expect(
    (await page.request.get(`/api/v1/blog/articles/${doc.slug}`)).status(),
  ).toBe(200);
  await create("只提交提案任务", "proposal");
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 成功", exact: true }),
  ).toBeVisible({ timeout: 30000 });
  const proposals = (
    await (
      await page.request.get(prefix + `/articles/${doc.id}/proposals`)
    ).json()
  ).data;
  expect(
    proposals.some(
      (p: { status: string; body: string }) =>
        p.status === "pending" && p.body.includes("真实任务产物"),
    ),
  ).toBe(true);
  saved = (
    await (await page.request.get(prefix + `/articles/${doc.id}`)).json()
  ).data;
  expect(saved.revision).toBe(publishedRevision);
  const cancelled = await create("可取消任务", "edit", true);
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 执行中", exact: true }),
  ).toBeVisible({ timeout: 30000 });
  await page.getByRole("button", { name: "取消本次执行" }).click();
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 取消", exact: true }),
  ).toBeVisible();
  await page.reload();
  const cancelledState = (
    await (await page.request.get(prefix + `/tasks/${cancelled}`)).json()
  ).data;
  expect(cancelledState.latest.status).toBe("cancelled");
  expect(cancelledState.latest.operations ?? []).toHaveLength(0);
  const delegation = {
    kind: "document",
    action: "edit",
    mode: "edit",
    targets: [doc.id],
    document_references: [],
    asset_references: [],
    replacement_asset_id: "",
    allow_public_replacement: false,
  };
  const scheduled = await post("/schedules", {
    task: {
      title: "真实到期计划",
      agent_id: agent.id,
      instruction: "integration-execution scheduled",
      delegation,
    },
    timing: {
      kind: "once",
      at: new Date(Date.now() + 2500).toISOString(),
      clock: "",
      weekday: 0,
    },
  });
  await expect
    .poll(
      async () => {
        const r = await page.request.get(
          prefix + `/schedules/${scheduled.id}/triggers`,
        );
        return (await r.json()).data[0]?.outcome;
      },
      { timeout: 15000 },
    )
    .toBe("queued");
  await expect
    .poll(
      async () => {
        const r = await page.request.get(
          prefix + `/tasks/${scheduled.task_id}`,
        );
        return (await r.json()).data.latest?.status;
      },
      { timeout: 30000 },
    )
    .toBe("succeeded");
  await page.goto("/workspace/ai/tasks");
  await page.getByRole("button", { name: "时间计划", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "真实到期计划", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "查看触发记录", exact: true }).click();
  await expect(page.getByText(/queued/)).toBeVisible();
  const generated = await post("/tasks", {
    title: "真实文件生成",
    agent_id: agent.id,
    instruction: "integration-execution generate file",
    delegation: {
      ...delegation,
      kind: "attachment",
      action: "generate",
      mode: "",
      targets: [],
    },
  });
  await expect
    .poll(
      async () => {
        const r = await page.request.get(prefix + `/tasks/${generated.id}`);
        return (await r.json()).data.latest.status;
      },
      { timeout: 30000 },
    )
    .toBe("succeeded");
  const beforeImport = (
    await (await page.request.get(prefix + `/tasks/${generated.id}`)).json()
  ).data;
  expect(beforeImport.latest.operations[0].target_id).toBe("");
  expect(
    await (await page.request.get(prefix + "/files?q=generated.md")).text(),
  ).not.toContain("generated.md");
  await page.goto(`/workspace/ai/tasks/${generated.id}`);
  await page
    .locator("summary")
    .filter({ hasText: "mutate_asset" })
    .filter({ hasText: "已提交" })
    .click();
  await page
    .getByRole("button", { name: "明确导入附件库", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "附件已导入", exact: true }),
  ).toBeDisabled();
  const generatedState = (
      await (await page.request.get(prefix + `/tasks/${generated.id}`)).json()
    ).data,
    assetID = generatedState.latest.artifacts[0].imported_asset_id;
  expect(assetID).toBeTruthy();
  const bytes = await page.request.get(prefix + `/files/${assetID}/bytes`);
  expect(bytes.status()).toBe(200);
  expect(await bytes.text()).toBe("# 真实生成附件");
});
