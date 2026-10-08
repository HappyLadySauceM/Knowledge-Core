// Exercise creation, proposal acceptance, publication snapshots and history pagination in a real browser.
// 在真实浏览器验证创作、提案接受、发布快照与历史分页。
async (page) => {
  const check = (ok, message) => {
    if (!ok) throw new Error(message);
  };
  await page.reload();
  const stamp = Date.now(),
    title = `Created in browser ${stamp}`,
    slug = `ui-${stamp}`;
  await page.getByRole("button", { name: "＋ 新建文章", exact: true }).click();
  await page.getByRole("textbox", { name: "标题", exact: true }).fill(title);
  await page.getByRole("textbox", { name: "链接名称", exact: true }).fill(slug);
  await page
    .getByRole("textbox", { name: "Markdown 正文", exact: true })
    .fill("public snapshot");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await page.waitForFunction(() =>
    document.getElementById("revision-label").textContent.includes("v1"),
  );
  await page.getByRole("button", { name: "发布当前版本", exact: true }).click();
  await page.getByRole("button", { name: "撤回发布", exact: true }).waitFor();
  const origin = new URL(page.url()).origin;
  check(
    (await (await page.request.get(`${origin}/posts/${slug}`)).text()).includes(
      "public snapshot",
    ),
    "publication unavailable",
  );
  await page
    .getByRole("textbox", { name: "Markdown 正文", exact: true })
    .fill("private candidate");
  await page.getByRole("button", { name: "提交提案", exact: true }).click();
  await page.getByRole("button", { name: "接受提案", exact: true }).waitFor();
  const reviewDialog = new Promise((resolve) =>
    page.once("dialog", async (dialog) => {
      await dialog.accept();
      resolve();
    }),
  );
  await page.getByRole("button", { name: "接受提案", exact: true }).click();
  await reviewDialog;
  await page.waitForFunction(
    () =>
      document.getElementById("revision-label").textContent === "当前草稿 v2",
  );
  check(
    (await page
      .getByRole("textbox", { name: "Markdown 正文", exact: true })
      .inputValue()) === "private candidate",
    "accepted proposal missing",
  );
  const published = await (
    await page.request.get(`${origin}/posts/${slug}`)
  ).text();
  check(
    published.includes("public snapshot") &&
      !published.includes("private candidate"),
    "draft replaced public snapshot",
  );
  await page.getByRole("button", { name: "撤回发布", exact: true }).click();
  await page.waitForFunction(() => document.getElementById("unpublish").hidden);
  check(
    (await page.request.get(`${origin}/posts/${slug}`)).status() === 404,
    "withdrawal did not hide publication",
  );

  const csrf = (
    await (await page.request.get(`${origin}/api/v1/auth/csrf`)).json()
  ).data.token;
  const org = (
    await (await page.request.get(`${origin}/api/v1/organizations`)).json()
  ).data[0].id;
  const base = `${origin}/api/v1/organizations/${org}/articles`;
  const articles = (await (await page.request.get(`${base}?limit=100`)).json())
    .data;
  let article = articles.find((row) => row.slug === slug);
  for (let i = 0; i < 21; i++) {
    const headers = { Origin: origin, "X-CSRF-Token": csrf };
    const response = await page.request.patch(`${base}/${article.id}`, {
      headers,
      data: {
        title,
        slug,
        body: `history ${i}`,
        visibility: "organization",
        tags: [],
        expected_revision: article.revision,
      },
    });
    check(response.ok(), "history fixture failed");
    article = (await response.json()).data;
    const proposal = await page.request.post(
      `${base}/${article.id}/proposals`,
      {
        headers,
        data: {
          title: `Page proposal ${i}`,
          body: `candidate ${i}`,
          base_revision: article.revision,
        },
      },
    );
    check(proposal.ok(), "proposal fixture failed");
  }
  await page.getByRole("button", { name: title, exact: false }).click();
  await page.waitForFunction(() => document.querySelectorAll("#proposals .proposal").length === 20);
  check(
    (await page.locator("#proposals .proposal").count()) === 20,
    "proposal page size wrong",
  );
  await page
    .locator("#proposals")
    .getByRole("button", { name: "下一页", exact: true })
    .click();
  await page.waitForFunction(
    () => document.querySelectorAll("#proposals .proposal").length === 2,
  );
  await page.getByText("版本历史", { exact: true }).click();
  await page
    .locator("#history")
    .getByRole("button", { name: "下一页", exact: true })
    .click();
  await page.waitForFunction(
    () => document.querySelectorAll("#history .history-item").length === 3,
  );
  check(
    (await page.locator("#history").textContent()).includes("v1"),
    "oldest history unreachable",
  );
  for (let i = 0; i < 21; i++) {
    const response = await page.request.post(base, {
      headers: {Origin:origin, 'X-CSRF-Token':csrf},
      data: {title:`List page ${stamp}-${i}`, slug:`list-${stamp}-${i}`, body:'list', visibility:'organization', tags:[]}
    });
    check(response.ok(), 'article list fixture failed');
  }
  await page.reload();
  await page.waitForFunction(() => document.querySelectorAll('#article-list .article-button').length === 20);
  await page.locator('#article-list').getByRole('button',{name:'下一页',exact:true}).click();
  await page.waitForFunction(() => document.querySelector('#article-list .pager span').textContent === '第 2 页');
  const secondPage=(await(await page.request.get(`${base}?offset=20&limit=20`)).json()).data;
  check(await page.locator('#article-list .article-button').count()===secondPage.length, 'article list page mismatch');
  return {
    passed: true,
    scenarios: [
      "ui-create",
      "ui-propose",
      "accept",
      "publish",
      "stable-snapshot",
      "withdraw",
      "proposal-pagination",
      "history-pagination",
      "article-pagination",
    ],
  };
};
