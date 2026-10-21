import { expect, test } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { exerciseExtraction } from "./extraction.flow";

test("human sourced candidate, delayed Skill review, feedback and append-only history use real APIs", async ({
  page,
  baseURL,
}) => {
  page.on("dialog", (dialog) => dialog.accept());
  await page.goto("/login");
  await page.getByLabel("用户名或邮箱").fill("owner@example.com");
  await page
    .getByLabel("密码", { exact: true })
    .fill("Test-owner-password-2026!");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/workspace\/documents$/);
  const me = (await (await page.request.get("/api/v1/users/me")).json()).data,
    organizations = (
      await (await page.request.get("/api/v1/organizations")).json()
    ).data,
    root = `/api/v1/organizations/${organizations[0].id}`,
    token = (await (await page.request.get("/api/v1/auth/csrf")).json()).data
      .token,
    headers = { Origin: baseURL!, "X-CSRF-Token": token };
  const groupResponse = await page.request.post(root + "/groups", {
    headers,
    data: {
      name: "知识证据群",
      avatar: "K",
      participants: [{ id: me.id, kind: "human" }],
    },
  });
  expect(groupResponse.status()).toBe(200);
  const group = (await groupResponse.json()).data;
  const sent = await page.request.post(root + `/groups/${group.id}/messages`, {
    headers,
    data: {
      body: "真实证据：先校验当前成员与版本，再在短事务内保存草稿。",
      references: [],
      mentions: [],
    },
  });
  expect(sent.status()).toBe(200);
  await page.goto("/workspace/knowledge");
  const navigation = page.getByRole("tablist", { name: "知识视图" });
  await expect(navigation).toHaveAttribute("aria-orientation", "vertical");
  await page.getByRole("tab", { name: "知识", exact: true }).focus();
  await page.keyboard.press("ArrowDown");
  await expect(
    page.getByRole("tab", { name: "候选审核", exact: true }),
  ).toHaveAttribute("aria-selected", "true");
  await page.keyboard.press("ArrowUp");
  await expect(
    page.getByRole("tab", { name: "知识", exact: true }),
  ).toHaveAttribute("aria-selected", "true");
  await page.screenshot({
    path: test.info().outputPath("desktop-knowledge-layout.png"),
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(navigation).toHaveAttribute("aria-orientation", "horizontal");
  const tabs = await navigation.getByRole("tab").evaluateAll((elements) =>
    elements.map((element) => {
      const box = element.getBoundingClientRect();
      return { left: box.left, right: box.right, width: box.width };
    }),
  );
  tabs.forEach((box, index) => {
    expect(box.width).toBeGreaterThanOrEqual(44);
    if (index) expect(box.left).toBeGreaterThanOrEqual(tabs[index - 1].right);
  });
  await page.getByRole("tab", { name: "提炼", exact: true }).click();
  await expect(
    page.getByRole("tab", { name: "提炼", exact: true }),
  ).toHaveAttribute("aria-selected", "true");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole("tab", { name: "领域设置", exact: true }).click();
  await page.getByRole("button", { name: "新建领域", exact: true }).click();
  await page.getByLabel("领域名称", { exact: true }).fill("浏览器知识领域");
  await page
    .getByLabel("领域说明", { exact: true })
    .fill("来自真实群消息的人类候选验收");
  await page.getByLabel("别名（每行一项）", { exact: true }).fill("浏览器别名");
  await page.getByRole("button", { name: "保存领域", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: /浏览器知识领域 · v1/ }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "候选审核", exact: true }).click();
  await page.getByRole("button", { name: "人工录入候选", exact: true }).click();
  await page
    .getByLabel("候选领域", { exact: true })
    .selectOption({ label: "浏览器知识领域" });
  await page
    .getByLabel("结论", { exact: true })
    .fill("浏览器知识结论：先授权和版本校验，再保存草稿。");
  await page
    .getByLabel("证据", { exact: true })
    .fill("证据群中的原始人类消息。");
  await page.getByLabel("适用范围", { exact: true }).fill("明确的草稿编辑委托");
  await page
    .getByLabel("示例", { exact: true })
    .fill("冲突时保留本地内容，不能覆盖其他人的版本。");
  await page
    .getByLabel("拟定 Skill 指令", { exact: true })
    .fill("根据固定知识版本校验当前授权，不自动公开发布。");
  await page.getByLabel("证据群", { exact: true }).selectOption(group.id);
  await page.getByRole("button", { name: /选择消息 #1：真实证据/ }).click();
  await page.getByRole("button", { name: "提交人工候选", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: /候选详情 · v1 · 待审核/ }),
  ).toBeVisible();
  await page.screenshot({
    path: test.info().outputPath("desktop-knowledge-candidate.png"),
  });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page
      .getByRole("dialog")
      .evaluate((panel) => panel.scrollWidth <= panel.clientWidth),
  ).toBe(true);
  const accessibility = await new AxeBuilder({ page }).analyze();
  expect(
    accessibility.violations.filter(
      (v) => v.impact === "serious" || v.impact === "critical",
    ),
  ).toEqual([]);
  await page.screenshot({
    path: test.info().outputPath("mobile-knowledge-candidate.png"),
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page
    .getByRole("button", { name: "仅应用知识，Skill 待审", exact: true })
    .click();
  await expect(page.getByText(/知识已应用至/)).toBeVisible();
  const entriesBefore = (
    await (await page.request.get(root + "/knowledge/entries")).json()
  ).data;
  expect(entriesBefore).toHaveLength(1);
  const articleBefore = (
    await (
      await page.request.get(root + `/articles/${entriesBefore[0].document_id}`)
    ).json()
  ).data;
  await page
    .getByRole("button", { name: "审核知识与 Skill", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: /候选详情 · v3 · 已接受/ }),
  ).toBeVisible();
  const articleAfter = (
    await (
      await page.request.get(root + `/articles/${entriesBefore[0].document_id}`)
    ).json()
  ).data;
  expect(articleAfter.revision).toBe(articleBefore.revision);
  expect(articleAfter.published_revision).toBe(0);
  await page.reload();
  await page
    .getByRole("button", {
      name: "浏览器知识领域",
      exact: true,
    })
    .click();
  await page.getByRole("button", { name: "有帮助（0）", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "有帮助（1）", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "有帮助（1）", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "有帮助（1）", exact: true }),
  ).toBeVisible();
  await page
    .getByLabel("纠错反馈（只建待审候选）", { exact: true })
    .fill("请由维护者核对是否遗漏授权撤销步骤。");
  await page.getByRole("button", { name: "提交纠错反馈", exact: true }).click();
  await expect(page.getByLabel("纠错反馈（只建待审候选）")).toHaveValue("");
  await page.getByRole("button", { name: "停用知识", exact: true }).click();
  await page.getByRole("button", { name: "重新启用知识", exact: true }).click();
  await page.getByText("知识历史与恢复", { exact: true }).click();
  await page.getByText("知识 v1 · 文档 v1", { exact: true }).click();
  await page
    .getByRole("button", { name: "选择恢复知识 v1", exact: true })
    .click();
  await expect(
    page.getByText("核对当前草稿 v1 / CAS v1", { exact: true }),
  ).toBeVisible();
  const independent = await page.request.patch(
    root + `/articles/${articleAfter.id}`,
    {
      headers,
      data: {
        title: articleAfter.title,
        slug: articleAfter.slug,
        body: "另一会话的独立编辑，不能静默覆盖。",
        category: articleAfter.category,
        tags: articleAfter.tags,
        visibility: articleAfter.visibility,
        expected_revision: articleAfter.revision,
      },
    },
  );
  expect(independent.status()).toBe(200);
  await page.getByRole("button", { name: "确认追加恢复", exact: true }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText(
    "版本冲突",
  );
  const unchanged = (
    await (await page.request.get(root + `/articles/${articleAfter.id}`)).json()
  ).data;
  expect(unchanged.body).toBe("另一会话的独立编辑，不能静默覆盖。");
  await page.getByRole("button", { name: "取消恢复", exact: true }).click();
  await page
    .getByRole("button", { name: "选择恢复知识 v1", exact: true })
    .click();
  await expect(
    page.getByText("核对当前草稿 v2 / CAS v2", { exact: true }),
  ).toBeVisible();
  await page
    .getByLabel("我已核对文档，确认替换独立编辑内容", { exact: true })
    .check();
  await page.getByRole("button", { name: "确认追加恢复", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: /知识 v2 \/ 元数据/ }),
  ).toBeVisible();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page.getByRole("tab", { name: "Skill", exact: true }).click();
  await page.getByRole("button", { name: "知识库写作", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: /知识库写作 · 指令 v1/ }),
  ).toContainText("内置只读");
  await expect(
    page.getByRole("button", { name: "编辑 Skill 指令", exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "停用 Skill", exact: true }),
  ).toHaveCount(0);
  await page.getByText("Skill 历史", { exact: true }).click();
  await page.getByText("指令 v1", { exact: true }).click();
  await expect(
    page.getByRole("button", { name: "恢复 Skill v1 为新版本", exact: true }),
  ).toHaveCount(0);
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page
    .getByRole("button", { name: "浏览器知识领域", exact: true })
    .click();
  await page
    .getByRole("button", { name: "编辑 Skill 指令", exact: true })
    .click();
  await page
    .getByLabel("Skill 执行指令", { exact: true })
    .fill("人类修改后的固定指令，不扩大委托权限。");
  await page.getByRole("button", { name: "保存 Skill", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: /浏览器知识领域 · 指令 v2/ }),
  ).toBeVisible();
  await page.getByText("Skill 历史", { exact: true }).click();
  await page.getByText("指令 v1", { exact: true }).click();
  await page
    .getByRole("button", { name: "恢复 Skill v1 为新版本", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: /浏览器知识领域 · 指令 v3/ }),
  ).toBeVisible();
  await page.getByRole("button", { name: "停用 Skill", exact: true }).click();
  await page
    .getByRole("button", { name: "重新启用 Skill", exact: true })
    .click();
  const tooLarge = await page.request.get(
    root + "/knowledge/entries?limit=101",
  );
  expect(tooLarge.status()).toBe(400);
  const connectionResponse = await page.request.post(
    root + "/model-connections",
    {
      headers,
      data: {
        name: "Knowledge browser connection",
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
  await page.goto("/workspace/ai/agents");
  await page.getByRole("button", { name: "新建 Agent", exact: true }).click();
  await page
    .getByLabel("Agent 名称", { exact: true })
    .fill("Knowledge Skill Agent");
  await page
    .getByLabel("职责", { exact: true })
    .fill("使用固定知识写明确委托草稿");
  await page
    .getByLabel("提示词", { exact: true })
    .fill("Skills never expand authority");
  await page
    .getByRole("combobox", { name: "连接", exact: true })
    .selectOption(connection.id);
  await page.getByLabel("启用 Skill 浏览器知识领域", { exact: true }).check();
  await page.getByRole("button", { name: "保存 Agent", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText("配置已保存。");
  await page.reload();
  const agents = (await (await page.request.get(root + "/agents")).json()).data;
  const selectedAgent = agents.find(
    (a: { name: string }) => a.name === "Knowledge Skill Agent",
  );
  expect(selectedAgent.skill_ids).toHaveLength(1);
  const taskResponse = await page.request.post(root + "/tasks", {
    headers,
    data: {
      agent_id: selectedAgent.id,
      title: "固定知识 Skill 的真实任务",
      instruction:
        "integration-execution Skill context: create only the explicitly delegated private draft",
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
    page.getByRole("heading", { name: /执行 #1 · 成功/ }),
  ).toBeVisible();
  await page.getByText("固定执行上下文与版本", { exact: true }).click();
  await expect(
    page.getByRole("heading", {
      name: "引用 Skill：浏览器知识领域 · v3",
      exact: true,
    }),
  ).toBeVisible();
  const detail = (
    await (await page.request.get(root + `/task-runs/${task.latest.id}`)).json()
  ).data;
  expect(detail.snapshot.skills[0].revision).toBe(3);
  expect(detail.snapshot.skills[0].knowledge[0].revision).toBe(1);
  const generated = detail.operations.find(
    (o: { name: string }) => o.name === "write_document",
  ).target_id;
  const article = (
    await (await page.request.get(root + `/articles/${generated}`)).json()
  ).data;
  expect(article.editor_agent_id).toBe(selectedAgent.id);
  const publish = await page.request.post(
    root + `/articles/${generated}/publish`,
    { headers, data: { expected_revision: article.revision } },
  );
  expect(publish.status()).toBe(403);
  const entries = (
    await (await page.request.get(root + "/knowledge/entries")).json()
  ).data;
  expect(entries[0].revision).toBe(2);
  const candidates = (
    await (
      await page.request.get(root + "/knowledge/candidates?status=pending")
    ).json()
  ).data;
  expect(
    candidates.some((v: { change: string }) => v.change === "correction"),
  ).toBe(true);
  await exerciseExtraction(page, baseURL!);
});
