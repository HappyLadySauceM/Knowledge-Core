import { expect, test } from "@playwright/test";

test("persistent human group communication across real HTTPS sessions and fixed references", async ({
  page,
  browser,
  baseURL,
}) => {
  async function login(p: typeof page) {
    await p.goto("/login");
    await p.getByLabel("邮箱", { exact: true }).fill("owner@example.com");
    await p
      .getByLabel("密码", { exact: true })
      .fill("Test-owner-password-2026!");
    await p.getByRole("button", { name: "登录", exact: true }).click();
    await expect(p).toHaveURL(/\/workspace\/documents$/);
  }
  await login(page);
  await page.goto("/workspace/ai");
  await page.getByRole("button", { name: "新建群聊", exact: true }).click();
  await page
    .getByLabel("群名称", { exact: true })
    .fill("Real persistent conversation");
  await page.getByLabel("群公告", { exact: true }).fill("No synthetic replies");
  await page.getByRole("button", { name: "保存群设置", exact: true }).click();
  await expect(
    page.getByRole("heading", {
      name: "Real persistent conversation",
      exact: true,
    }),
  ).toBeVisible();
  const organizations = (
      await (await page.request.get("/api/v1/organizations")).json()
    ).data,
    prefix = `/api/v1/organizations/${organizations[0].id}`,
    token = (await (await page.request.get("/api/v1/auth/csrf")).json()).data
      .token,
    headers = { Origin: baseURL!, "X-CSRF-Token": token };
  const created = await page.request.post(prefix + "/articles", {
    headers,
    data: {
      title: "Pinned chat document",
      slug: "pinned-chat-document",
      body: "revision one",
      category: "",
      tags: [],
      visibility: "organization",
    },
  });
  expect(created.status()).toBe(201);
  const doc = (await created.json()).data;
  const reservation = await page.request.post(prefix + "/uploads", {
    headers,
    data: { name: "group-pin.txt", size: 3, text_edit: true },
  });
  expect(reservation.status()).toBe(200);
  const staged = (await reservation.json()).data;
  const uploaded = await page.request.put(
    prefix + `/uploads/${staged.id}/bytes`,
    {
      headers: { ...headers, "Content-Type": "application/octet-stream" },
      data: "abc",
    },
  );
  expect(uploaded.status()).toBe(200);
  const asset = (await uploaded.json()).data;
  await page.getByRole("button", { name: "查看置顶资料", exact: true }).click();
  await page.getByRole("button", { name: "管理置顶资料", exact: true }).click();
  await page
    .getByRole("button", {
      name: "置顶 Pinned chat document · v1",
      exact: true,
    })
    .click();
  page.once("dialog", (d) => d.dismiss());
  await page
    .getByRole("dialog", { name: "群置顶资料", exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "编辑置顶资料", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "添加置顶附件", exact: true }).click();
  await page
    .getByRole("button", { name: "group-pin.txt · 私有", exact: true })
    .click();
  await page.getByRole("button", { name: "保存置顶资料", exact: true }).click();
  await expect(
    page.getByRole("region", { name: "群置顶资料", exact: true }),
  ).toContainText(`置顶文档 ${doc.id} · v1`);
  await expect(
    page.getByRole("region", { name: "群置顶资料", exact: true }),
  ).toContainText(`置顶附件 ${asset.id}`);
  const protectedDelete = await page.request.delete(
    prefix + `/files/${asset.id}`,
    { headers, data: { expected_generation: asset.generation } },
  );
  expect(protectedDelete.status()).toBe(409);
  await page
    .getByRole("dialog", { name: "群置顶资料", exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page
    .getByLabel("消息", { exact: true })
    .fill("First message from a real session");
  await page.getByText("提及与引用", { exact: true }).click();
  await page
    .getByRole("button", { name: "引用固定文档版本", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Pinned chat document · v1", exact: true })
    .click();
  await page.getByRole("button", { name: "发送消息", exact: true }).click();
  await expect(page.getByLabel("群消息", { exact: true })).toContainText(
    "First message from a real session",
  );
  const changed = await page.request.patch(prefix + `/articles/${doc.id}`, {
    headers,
    data: {
      title: doc.title,
      slug: doc.slug,
      body: "independently revised after message",
      category: "",
      tags: [],
      visibility: "organization",
      expected_revision: 1,
    },
  });
  expect(changed.status()).toBe(200);
  const second = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  try {
    const peer = await second.newPage();
    await login(peer);
    await peer.goto("/workspace/ai");
    await peer
      .getByRole("button", { name: /Real persistent conversation/ })
      .click();
    await expect(
      peer.getByRole("region", { name: "群置顶资料", exact: true }),
    ).toContainText(`置顶文档 ${doc.id} · v1`);
    await expect(peer.getByLabel("群消息", { exact: true })).toContainText(
      "First message from a real session",
    );
    await expect(peer.getByLabel("群消息", { exact: true })).toContainText(
      `固定文档 ${doc.id} · v1`,
    );
    await peer
      .getByRole("button", { name: "回复此消息", exact: true })
      .first()
      .click();
    await peer
      .getByLabel("消息", { exact: true })
      .fill("Second session persisted reply");
    await peer.getByRole("button", { name: "发送消息", exact: true }).click();
    await expect(page.getByLabel("群消息", { exact: true })).toContainText(
      "Second session persisted reply",
    );
  } finally {
    await second.close();
  }
  await page.reload();
  await page
    .getByRole("button", { name: /Real persistent conversation/ })
    .click();
  await expect(
    page.getByRole("region", { name: "群置顶资料", exact: true }),
  ).toContainText(`置顶文档 ${doc.id} · v1`);
  await expect(page.getByLabel("群消息", { exact: true })).toContainText(
    "Second session persisted reply",
  );
  const groups = (await (await page.request.get(prefix + "/groups")).json())
      .data,
    group = groups.find(
      (g: { name: string }) => g.name === "Real persistent conversation",
    );
  await expect
    .poll(async () => {
      const g = (
        await (await page.request.get(prefix + `/groups/${group.id}`)).json()
      ).data;
      return g.read_sequence;
    })
    .toBe(2);
  const rejected = await page.request.post(
    prefix + `/groups/${group.id}/messages`,
    {
      headers,
      data: {
        body: "Do not fake an Agent reply",
        mentions: [
          { id: "00000000-0000-4000-8000-000000000001", kind: "agent" },
        ],
      },
    },
  );
  expect(rejected.status()).toBe(400);
  const messages = (
    await (
      await page.request.get(prefix + `/groups/${group.id}/messages`)
    ).json()
  ).data;
  expect(messages).toHaveLength(2);
  expect(messages[0].references[0].revision).toBe(1);
  expect(messages[1].reply_to_id).toBe(messages[0].id);
  // Seed real HTTP messages to exercise polling and oldest-page anchoring, not DOM fixtures.
  // 通过真实接口创建消息，验证轮询跟随及历史锚点，不伪造 DOM 数据。
  for (let i = 0; i < 55; i++) {
    const response = await page.request.post(
      prefix + `/groups/${group.id}/messages`,
      {
        headers,
        data: {
          body: `scroll-message-${i}\n\n${"真实历史内容。\n".repeat(4)}`,
        },
      },
    );
    expect(response.status()).toBe(200);
  }
  const messagePane = page.getByRole("region", { name: "群消息", exact: true });
  await expect(
    messagePane.getByText("scroll-message-54", { exact: false }),
  ).toBeInViewport({ timeout: 15000 });
  await messagePane.evaluate((pane) => {
    pane.scrollTop = 0;
  });
  await expect
    .poll(() => messagePane.evaluate((pane) => pane.scrollTop))
    .toBeLessThan(10);
  const arrival = await page.request.post(
    prefix + `/groups/${group.id}/messages`,
    { headers, data: { body: "arrived-while-reading-old-messages" } },
  );
  expect(arrival.status()).toBe(200);
  await expect(messagePane).toContainText(
    "arrived-while-reading-old-messages",
    { timeout: 15000 },
  );
  expect(await messagePane.evaluate((pane) => pane.scrollTop)).toBeLessThan(20);
  const readingAnchor = await messagePane
    .locator("article[data-sequence]")
    .evaluateAll((nodes) => {
      const pane =
        nodes[0]?.parentElement?.parentElement?.getBoundingClientRect();
      return nodes
        .find((node) => pane && node.getBoundingClientRect().bottom > pane.top)
        ?.getAttribute("data-sequence");
    });
  await page.getByRole("button", { name: "更早消息", exact: true }).click();
  await expect(
    messagePane.locator('article[data-sequence="1"]'),
  ).toBeAttached();
  await expect
    .poll(() =>
      messagePane.locator("article[data-sequence]").evaluateAll((nodes) => {
        const pane =
          nodes[0]?.parentElement?.parentElement?.getBoundingClientRect();
        return nodes
          .find(
            (node) => pane && node.getBoundingClientRect().bottom > pane.top,
          )
          ?.getAttribute("data-sequence");
      }),
    )
    .toBe(readingAnchor);
  await page.getByRole("button", { name: "返回最新消息", exact: true }).click();
  await expect(
    messagePane.getByText("arrived-while-reading-old-messages", {
      exact: true,
    }),
  ).toBeInViewport();
  await page.screenshot({
    path: test.info().outputPath("desktop-chat-three-columns.png"),
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole("button", { name: "群资料", exact: true }).click();
  await expect(
    page.getByRole("dialog", { name: "群资料", exact: true }),
  ).toContainText("No synthetic replies");
  await page
    .getByRole("dialog", { name: "群资料", exact: true })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await page
    .getByLabel("消息", { exact: true })
    .fill(`Long mobile message\n${"完整输入内容\n".repeat(35)}`);
  await expect(
    page.getByRole("button", { name: "发送消息", exact: true }),
  ).toBeInViewport();
  await expect(page.getByLabel("消息", { exact: true })).toBeFocused();
  await page.keyboard.press("Control+Enter");
  await expect(messagePane).toContainText("Long mobile message");
  await expect(page.getByLabel("消息", { exact: true })).toHaveValue("");
  await expect(
    page.getByRole("button", { name: "发送消息", exact: true }),
  ).toBeInViewport();
  await expect(
    page.getByRole("heading", {
      name: "Real persistent conversation",
      exact: true,
    }),
  ).toBeInViewport();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: test.info().outputPath("mobile-chat-composer.png"),
  });
  await page.getByRole("button", { name: "群聊列表", exact: true }).click();
  await expect(
    page.getByRole("dialog", { name: "群聊列表", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("dialog", { name: "群聊列表", exact: true })
    .getByRole("button", { name: /Real persistent conversation/ })
    .click();
  await expect(
    page.getByRole("dialog", { name: "群聊列表", exact: true }),
  ).toBeHidden();
  await page.setViewportSize({ width: 1440, height: 1000 });
  const beforeExtractions = (
    await (await page.request.get(prefix + "/knowledge/extractions")).json()
  ).data;
  await page.getByRole("link", { name: "提炼此群讨论", exact: true }).click();
  await expect(page.getByLabel("提炼群", { exact: true })).toHaveValue(
    group.id,
  );
  await expect(
    page.getByRole("button", { name: "手工提炼选中群", exact: true }),
  ).toBeVisible();
  const extractions = (
    await (await page.request.get(prefix + "/knowledge/extractions")).json()
  ).data;
  expect(extractions).toEqual(beforeExtractions);
});
