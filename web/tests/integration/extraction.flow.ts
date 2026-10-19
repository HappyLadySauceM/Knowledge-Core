import { expect, type Page } from "@playwright/test";

// Real HTTPS loop: extract, explicitly approve, then consume pinned knowledge and Skill in a task.
// 真实 HTTPS 闭环：提炼后显式审核，再由任务消费固定知识与 Skill；绝不自动生效。
export async function exerciseExtraction(page: Page, baseURL: string) {
  const me = (await (await page.request.get("/api/v1/users/me")).json()).data,
    organizations = (
      await (await page.request.get("/api/v1/organizations")).json()
    ).data,
    root = `/api/v1/organizations/${organizations[0].id}`,
    token = (await (await page.request.get("/api/v1/auth/csrf")).json()).data
      .token,
    headers = { Origin: baseURL!, "X-CSRF-Token": token };
  const connectionResponse = await page.request.post(
    root + "/model-connections",
    {
      headers,
      data: {
        name: "Extraction browser connection",
        protocol: "openai",
        base_url: `http://127.0.0.1:${Number(new URL(baseURL!).port) - 3}/v1`,
        models: ["controlled-model"],
        api_key: "browser-test-api-key",
        expected_version: 0,
      },
    },
  );
  expect(connectionResponse.status()).toBe(200);
  const connection = (await connectionResponse.json()).data;
  const agentResponse = await page.request.post(root + "/agents", {
    headers,
    data: {
      name: "浏览器提炼 Agent",
      duty: "从固定窗口消息提炼待审知识",
      prompt: "Extract only from the fixed window.",
      connection_id: connection.id,
      model: "controlled-model",
      enabled: true,
    },
  });
  expect(agentResponse.status()).toBe(200);
  const extractor = (await agentResponse.json()).data;
  const groupResponse = await page.request.post(root + "/groups", {
    headers,
    data: {
      name: "提炼来源群",
      avatar: "E",
      participants: [{ id: me.id, kind: "human" }],
    },
  });
  expect(groupResponse.status()).toBe(200);
  const group = (await groupResponse.json()).data;
  const message = (
    await (
      await page.request.post(root + `/groups/${group.id}/messages`, {
        headers,
        data: {
          body: "提炼证据：群内消息必须先固定窗口再提炼。",
          references: [],
          mentions: [],
        },
      })
    ).json()
  ).data;
  await page.goto("/workspace/knowledge");
  // The domain the candidate must match; created through the real UI so matching is real.
  // 候选必须匹配的领域；通过真实界面创建，让匹配真实发生。
  await page.getByRole("button", { name: "领域设置", exact: true }).click();
  await page.getByRole("button", { name: "新建领域", exact: true }).click();
  await page.getByLabel("领域名称", { exact: true }).fill("浏览器提炼领域");
  await page.getByLabel("领域说明", { exact: true }).fill("浏览器提炼验收领域");
  await page.getByRole("button", { name: "保存领域", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: /浏览器提炼领域 · v1/ }),
  ).toBeVisible();
  await page.getByRole("button", { name: "提炼", exact: true }).click();
  await page
    .getByRole("combobox", { name: "提炼 Agent", exact: true })
    .selectOption(extractor.id);
  await page.getByRole("button", { name: "保存提炼配置", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("配置已保存。");
  await page
    .getByRole("combobox", { name: "提炼群", exact: true })
    .selectOption(group.id);
  // The quiet window requires ten silent minutes; enabling it must not trigger anything.
  // 安静窗口需静默十分钟；开启本身不会触发任何执行。
  await page
    .getByRole("checkbox", {
      name: /启用安静窗口（版本 v1）?/,
    })
    .check();
  await page.getByRole("button", { name: "保存安静窗口", exact: true }).click();
  await expect(page.getByText("已开启安静窗口", { exact: true })).toBeVisible();
  await page
    .getByRole("button", { name: "手工提炼选中群", exact: true })
    .click();
  await expect(page.getByText("已提交提炼，等待后台执行。")).toBeVisible();
  await expect(
    page.getByRole("heading", { name: /手工 · succeeded/ }),
  ).toBeVisible({ timeout: 30000 });
  const extractions = (
    await (await page.request.get(root + `/knowledge/extractions`)).json()
  ).data;
  expect(extractions).toHaveLength(1);
  expect(extractions[0].candidate_ids).toHaveLength(1);
  const candidate = (
    await (
      await page.request.get(
        root + `/knowledge/candidates/${extractions[0].candidate_ids[0]}`,
      )
    ).json()
  ).data;
  expect(candidate.status).toBe("pending");
  expect(candidate.domain_id).toBeTruthy();
  expect(
    candidate.sources.some(
      (s: { group_id: string; message_ids: string[] }) =>
        s.group_id === group.id && s.message_ids.includes(message.id),
    ),
  ).toBe(true);

  const approvedResponse = await page.request.post(
    root + `/knowledge/candidates/${candidate.id}/approve`,
    {
      headers,
      data: { expected_version: candidate.version, with_skill: true },
    },
  );
  expect(approvedResponse.status()).toBe(200);
  const approved = (await approvedResponse.json()).data;
  expect(approved.applied.knowledge).toBe(1);
  expect(approved.applied.skill).toBe(1);
  // A second real message and model run must resolve the existing conclusion, not create another document or Skill.
  // 第二条真实消息与模型执行必须关联已有结论，只追加来源，不另建文档或 Skill。
  const repeatedMessageResponse = await page.request.post(
    root + `/groups/${group.id}/messages`,
    {
      headers,
      data: {
        body: "再次讨论同一规则，补充独立消息证据。",
        references: [],
        mentions: [],
      },
    },
  );
  expect(repeatedMessageResponse.status()).toBe(200);
  const repeatedMessage = (await repeatedMessageResponse.json()).data;
  await page
    .getByRole("button", { name: "手工提炼选中群", exact: true })
    .click();
  let repeatedExtraction: { status: string; candidate_ids: string[] };
  await expect
    .poll(async () => {
      const records = (
        await (await page.request.get(root + "/knowledge/extractions")).json()
      ).data;
      repeatedExtraction = records.find((r: { message_ids: string[] }) =>
        r.message_ids.includes(repeatedMessage.id),
      );
      return repeatedExtraction?.status;
    })
    .toBe("succeeded");
  const repeated = (
    await (
      await page.request.get(
        root + `/knowledge/candidates/${repeatedExtraction!.candidate_ids[0]}`,
      )
    ).json()
  ).data;
  expect(repeated.change).toBe("duplicate");
  expect(repeated.base.knowledge_id).toBe(approved.applied.knowledge_id);
  expect(repeated.base.knowledge).toBe(1);
  const mergedResponse = await page.request.post(
    root + `/knowledge/candidates/${repeated.id}/approve`,
    {
      headers,
      data: { expected_version: repeated.version, with_skill: true },
    },
  );
  expect(mergedResponse.status()).toBe(200);
  const merged = (await mergedResponse.json()).data;
  expect(merged.applied.knowledge_id).toBe(approved.applied.knowledge_id);
  expect(merged.applied.knowledge).toBe(1);
  const unchanged = (
    await (
      await page.request.get(
        root + `/knowledge/entries/${approved.applied.knowledge_id}`,
      )
    ).json()
  ).data;
  expect(unchanged.revision).toBe(1);
  expect(unchanged.document_revision).toBe(1);
  expect(
    unchanged.sources.some((s: { message_ids: string[] }) =>
      s.message_ids.includes(repeatedMessage.id),
    ),
  ).toBe(true);
  const unchangedSkill = (
    await (
      await page.request.get(
        root + `/knowledge/skills/${approved.applied.skill_id}`,
      )
    ).json()
  ).data;
  expect(unchangedSkill.revision).toBe(1);
  const configuredResponse = await page.request.patch(
    root + `/agents/${extractor.id}`,
    {
      headers,
      data: {
        name: extractor.name,
        duty: extractor.duty,
        prompt: extractor.prompt,
        connection_id: extractor.connection_id,
        model: extractor.model,
        enabled: true,
        expected_version: extractor.version,
        skill_ids: [approved.applied.skill_id],
      },
    },
  );
  expect(configuredResponse.status()).toBe(200);
  const taskResponse = await page.request.post(root + "/tasks", {
    headers,
    data: {
      agent_id: extractor.id,
      title: "消费真实提炼版本",
      instruction: "integration-extraction Skill context",
      delegation: {
        kind: "document",
        action: "edit",
        mode: "edit",
        targets: [],
        document_references: [],
        asset_references: [],
      },
    },
  });
  expect(taskResponse.status()).toBe(200);
  const task = (await taskResponse.json()).data;
  await page.goto(`/workspace/ai/tasks/${task.id}`);
  await expect(
    page.getByRole("heading", { name: "执行 #1 · 成功", exact: true }),
  ).toBeVisible({ timeout: 30000 });
  const run = (
    await (await page.request.get(root + `/task-runs/${task.latest.id}`)).json()
  ).data;
  expect(run.snapshot.skills[0].id).toBe(approved.applied.skill_id);
  expect(run.snapshot.skills[0].revision).toBe(1);
  expect(run.snapshot.skills[0].knowledge[0].id).toBe(
    approved.applied.knowledge_id,
  );
  expect(run.snapshot.skills[0].knowledge[0].revision).toBe(1);
}
