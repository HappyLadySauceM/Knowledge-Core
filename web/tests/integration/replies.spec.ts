import { expect, test } from "@playwright/test";
test("real independent Agent replies survive refresh; stop and retry preserve original context", async ({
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
  const org = (await (await page.request.get("/api/v1/organizations")).json())
      .data[0],
    prefix = `/api/v1/organizations/${org.id}`,
    user = (await (await page.request.get("/api/v1/users/me")).json()).data,
    token = (await (await page.request.get("/api/v1/auth/csrf")).json()).data
      .token,
    headers = { Origin: baseURL!, "X-CSRF-Token": token };
  async function post(path: string, data: unknown) {
    const r = await page.request.post(prefix + path, { headers, data });
    expect(r.status()).toBe(200);
    return (await r.json()).data;
  }
  const connection = await post("/model-connections", {
    name: "Reply connection",
    protocol: "openai",
    base_url: `http://127.0.0.1:${Number(new URL(baseURL!).port) - 3}/v1`,
    models: ["controlled-model"],
    api_key: "browser-test-api-key",
  });
  const agents = [];
  for (const name of ["Reply One", "Reply Two"]) {
    agents.push(
      await post("/agents", {
        name,
        prompt: "Reply only. Do not create business data.",
        connection_id: connection.id,
        model: "controlled-model",
        enabled: true,
      }),
    );
  }
  const group = await post("/groups", {
    name: "Reply integration group",
    participants: [
      { id: user.id, kind: "human" },
      ...agents.map((a) => ({ id: a.id, kind: "agent" })),
    ],
  });
  await page.goto("/workspace/ai");
  await page
    .getByRole("button", { name: new RegExp("Reply integration group") })
    .click();
  await page
    .getByLabel("消息", { exact: true })
    .fill("Answer independently; never create or publish documents.");
  await page.getByText("提及与引用", { exact: true }).click();
  await page
    .getByLabel("提及 Agent", { exact: true })
    .selectOption(agents.map((a) => a.id));
  await page.getByRole("button", { name: "发送消息", exact: true }).click();
  for (const name of ["Reply One", "Reply Two"]) {
    await expect(
      page.getByRole("region", { name: `Agent 回复 ${name}`, exact: true }),
    ).toContainText("succeeded", { timeout: 20000 });
  }
  await expect(page.getByText("受控模型响应", { exact: true })).toHaveCount(2);
  await page.reload();
  await page
    .getByRole("button", { name: new RegExp("Reply integration group") })
    .click();
  await expect(page.getByText("受控模型响应", { exact: true })).toHaveCount(2);
  await page.getByLabel("消息", { exact: true }).fill("integration-reply hold");
  await page.getByText("提及与引用", { exact: true }).click();
  await page
    .getByLabel("提及 Agent", { exact: true })
    .selectOption(agents[0].id);
  await page.getByRole("button", { name: "发送消息", exact: true }).click();
  const latest = page
    .getByRole("region", { name: "Agent 回复 Reply One", exact: true })
    .last();
  await expect(latest).toContainText("running", { timeout: 20000 });
  await latest.getByRole("button", { name: "停止回复", exact: true }).click();
  await expect(latest).toContainText("cancelled");
  await latest.getByRole("button", { name: "重试回复", exact: true }).click();
  await expect(latest).toContainText("第 2 次", { timeout: 15000 });
  await expect(latest).toContainText("running", { timeout: 15000 });
  await latest.getByRole("button", { name: "停止回复", exact: true }).click();
  await expect(latest).toContainText("cancelled");
  const messages = (
    await (
      await page.request.get(prefix + `/groups/${group.id}/messages`)
    ).json()
  ).data;
  expect(
    messages.filter((m: { author_kind: string }) => m.author_kind === "agent"),
  ).toHaveLength(2);
  expect(
    messages.find((m: { body: string }) => m.body === "integration-reply hold")
      .reply_run_ids,
  ).toHaveLength(1);
  const previousTasks = (
    await (await page.request.get(prefix + "/tasks")).json()
  ).data.length;
  await page
    .locator("article")
    .filter({
      hasText: "Answer independently; never create or publish documents.",
    })
    .getByRole("link", { name: "转为明确委托任务", exact: true })
    .click();
  await expect(
    page.getByRole("dialog", { name: "新建任务", exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("note")).toContainText("来源群消息");
  expect(
    (await (await page.request.get(prefix + "/tasks")).json()).data.length,
  ).toBe(previousTasks);
  await page
    .getByLabel("任务标题", { exact: true })
    .fill("Explicit message-derived draft");
  await page
    .getByRole("combobox", { name: /执行 Agent/ })
    .selectOption(agents[0].id);
  await page
    .getByLabel("明确执行指令", { exact: true })
    .fill("Save a private draft using this discussion; never publish.");
  const [created] = await Promise.all([
    page.waitForResponse(
      (r) => r.request().method() === "POST" && r.url().endsWith("/tasks"),
    ),
    page.getByRole("button", { name: "提交任务", exact: true }).click(),
  ]);
  expect(created.status()).toBe(200);
  const task = (await created.json()).data;
  expect(task.message_source.group_id).toBe(group.id);
  await page.goto(`/workspace/ai/tasks/${task.id}`);
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 成功", exact: true }),
  ).toBeVisible({
    timeout: 20000,
  });
  const saved = (
    await (await page.request.get(prefix + `/tasks/${task.id}`)).json()
  ).data;
  expect(saved.latest.snapshot.message_source).toEqual(task.message_source);
  const write = saved.latest.operations.find(
    (o: { name: string }) => o.name === "write_document",
  );
  expect(write).toBeTruthy();
  const doc = (
    await (
      await page.request.get(prefix + `/articles/${write.target_id}`)
    ).json()
  ).data;
  expect(doc.visibility).toBe("private");
  const publish = await page.request.post(
    prefix + `/articles/${doc.id}/publish`,
    { headers, data: { expected_revision: doc.revision } },
  );
  expect(publish.status()).toBe(403);
});
