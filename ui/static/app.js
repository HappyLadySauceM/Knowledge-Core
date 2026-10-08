const $ = (id) => document.getElementById(id);
const PAGE_SIZE = 20;
let org = null,
  current = null,
  csrf = "",
  dirty = false,
  siteDirty = false,
  busy = false,
  noticeTimer;
let editEpoch = 0,
  selectionEpoch = 0,
  listEpoch = 0,
  detailEpoch = 0,
  sectionEpoch = 0,
  siteEpoch = 0;
let articleOffset = 0,
  proposalOffset = 0,
  revisionOffset = 0;
function show(text, error = false) {
  clearTimeout(noticeTimer);
  $("notice").textContent = text;
  $("notice").className = error ? "error" : "";
  $("notice").style.display = "block";
  if (!error)
    noticeTimer = setTimeout(() => ($("notice").style.display = "none"), 6000);
}
function node(tag, text, cls) {
  const n = document.createElement(tag);
  n.textContent = text;
  if (cls) n.className = cls;
  return n;
}
async function api(path, method = "GET", body) {
  const headers = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (method !== "GET") headers["X-CSRF-Token"] = csrf;
  let response;
  try {
    response = await fetch(path, {
      method,
      headers,
      credentials: "same-origin",
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new Error(
      "网络连接失败；编辑内容仍保留，写入结果不确定时请先核对记录。",
    );
  }
  let envelope;
  try {
    envelope = await response.json();
  } catch {
    throw new Error("服务响应无法识别；编辑内容仍保留，请稍后重试。");
  }
  if (!response.ok) {
    const messages = {
      401: "登录已过期；编辑内容仍保留，请在另一窗口重新登录。",
      403: "当前账号无权限，或会话校验已失效。",
      409: "版本或审核状态已变化，请核对最新记录；编辑内容仍保留。",
      408: "请求取消或超时，请核对记录后重试。",
      429: "请求过于频繁，请稍后重试。",
      504: "处理超时，请核对记录后重试。",
    };
    const error = new Error(
      messages[response.status] || envelope.message || "操作失败，请稍后重试。",
    );
    error.status = response.status;
    throw error;
  }
  return envelope.data;
}
async function protect(fn) {
  try {
    await fn();
  } catch (error) {
    show(error.message, true);
  }
}
function updateActions() {
  $("publish").disabled = busy || !current || dirty;
  $("unpublish").disabled = busy || !current;
  $("new-proposal").disabled = busy || !current;
  $("save-draft").disabled = busy;
  for (const id of ["new-article", "logout", "nav-site", "nav-articles"])
    $(id).disabled = busy;
  for (const button of document.querySelectorAll(
    ".article-button, .review-action, #site-form button",
  ))
    button.disabled = busy;
  for (const button of document.querySelectorAll(".pager button"))
    button.disabled = busy || button.dataset.boundary === "true";
}
// Serialize writes while allowing typing; reads and editor input use independent generations.
// 串行执行写操作并允许继续输入；读取与编辑内容使用独立代次。
async function mutate(fn) {
  if (busy) return;
  busy = true;
  selectionEpoch++;
  updateActions();
  try {
    await fn();
  } finally {
    busy = false;
    updateActions();
  }
}
async function refreshCSRF() {
  csrf = (await api("/api/v1/auth/csrf")).token;
}
const base = () => `/api/v1/organizations/${encodeURIComponent(org.id)}`;
const path = (article) =>
  `${base()}/articles/${encodeURIComponent(article.id)}`;
const discard = (message) => !dirty || confirm(message);
async function enter() {
  const user = await api("/api/v1/users/me"),
    organizations = await api("/api/v1/organizations");
  if (!organizations.length) throw new Error("账号尚未加入组织。");
  org = organizations[0];
  $("org-name").textContent = org.name;
  $("user-name").textContent = user.display_name;
  $("login").hidden = true;
  $("shell").hidden = false;
  $("nav-site").hidden = org.role !== "owner";
  await refreshCSRF();
  await loadArticles();
}
function pager(container, offset, count, load) {
  const nav = node("nav", "", "pager");
  nav.setAttribute("aria-label", "分页");
  const previous = node("button", "上一页", "secondary"),
    next = node("button", "下一页", "secondary");
  previous.dataset.boundary = String(offset === 0);
  next.dataset.boundary = String(count <= PAGE_SIZE);
  previous.disabled = busy || offset === 0;
  next.disabled = busy || count <= PAGE_SIZE;
  previous.addEventListener("click", () =>
    protect(() => load(Math.max(0, offset - PAGE_SIZE))),
  );
  next.addEventListener("click", () => protect(() => load(offset + PAGE_SIZE)));
  nav.append(
    previous,
    node("span", `第 ${offset / PAGE_SIZE + 1} 页`, "muted"),
    next,
  );
  container.append(nav);
}
async function loadArticles(offset = articleOffset) {
  const epoch = ++listEpoch,
    rows = await api(`${base()}/articles?offset=${offset}&limit=${PAGE_SIZE + 1}`);
  if (epoch !== listEpoch) return;
  articleOffset = offset;
  $("article-list").replaceChildren();
  for (const row of rows.slice(0, PAGE_SIZE)) {
    const button = node(
      "button",
      row.title,
      "article-button" + (current?.id === row.id ? " active" : ""),
    );
    button.append(
      node(
        "small",
        `草稿 v${row.revision} · ${row.published_revision ? "已发布 v" + row.published_revision : "未发布"}`,
      ),
    );
    button.disabled = busy;
    button.addEventListener("click", () => protect(() => openArticle(row.id)));
    $("article-list").append(button);
  }
  if (!rows.length)
    $("article-list").append(
      node(
        "p",
        offset ? "这一页没有更多文章。" : "还没有文章，开始写下第一篇吧。",
        "muted",
      ),
    );
  pager($("article-list"), offset, rows.length, loadArticles);
}
function fill(article) {
  dirty = false;
  editEpoch++;
  detailEpoch++;
  current = article;
  proposalOffset = revisionOffset = 0;
  const form = $("article-form");
  form.reset();
  for (const field of ["title", "slug", "body", "category", "visibility"])
    form.elements[field].value =
      article?.[field] ?? (field === "visibility" ? "organization" : "");
  form.elements.tags.value = article?.tags?.join(", ") ?? "";
  $("editor").hidden = false;
  $("editor-heading").textContent = article ? "编辑文章" : "新建文章";
  $("revision-label").textContent = article
    ? `当前草稿 v${article.revision}`
    : "尚未保存";
  $("unpublish").hidden = !article?.published_revision;
  $("proposals").replaceChildren();
  $("history").replaceChildren();
  updateActions();
}
async function openArticle(id) {
  if (busy || !discard("草稿有未保存的修改，确定切换并放弃这些修改吗？"))
    return;
  const epoch = ++selectionEpoch,
    input = editEpoch,
    article = await api(`${base()}/articles/${encodeURIComponent(id)}`);
  if (epoch !== selectionEpoch || input !== editEpoch) return;
  fill(article);
  await Promise.all([loadDetails(), loadArticles()]);
}
// Linear comparison marks changed spans between common prefix/suffix; all content stays inert text.
// 线性比较标记公共前后缀之间的变化区段；所有内容保持不可执行的文本。
function comparison(article, proposal) {
  const panel = node("div", "", "comparison"),
    left = `${article.title}\n${article.body}`.split("\n"),
    right = `${proposal.title}\n${proposal.body}`.split("\n");
  let prefix = 0,
    suffix = 0;
  while (
    prefix < left.length &&
    prefix < right.length &&
    left[prefix] === right[prefix]
  )
    prefix++;
  while (
    suffix < left.length - prefix &&
    suffix < right.length - prefix &&
    left[left.length - 1 - suffix] === right[right.length - 1 - suffix]
  )
    suffix++;
  for (const [label, lines, cls] of [
    [`当前已保存草稿 v${article.revision}`, left, "removed"],
    ["提案内容", right, "added"],
  ]) {
    const column = node("section", ""),
      pre = node("pre", "");
    column.append(node("h4", label));
    lines.forEach((line, index) =>
      pre.append(
        node(
          "span",
          line + "\n",
          index >= prefix && index < lines.length - suffix ? cls : "",
        ),
      ),
    );
    column.append(pre);
    panel.append(column);
  }
  return panel;
}
function keepOrFill(saved, input) {
  if (input === editEpoch) fill(saved);
  else {
    current = saved;
    dirty = true;
    $("unpublish").hidden = !saved.published_revision;
    $("revision-label").textContent =
      `已保存 v${saved.revision}；仍有未保存的修改`;
  }
}
async function refreshAfterWrite(article, input) {
  const saved = await api(path(article));
  if (current?.id !== article.id) return;
  keepOrFill(saved, input);
  await Promise.all([loadDetails(), loadArticles()]);
}
async function review(article, proposal, action, reason) {
  if (
    busy ||
    (action === "accept" &&
      !discard("接受提案将更新草稿，确定放弃未保存的编辑吗？"))
  )
    return;
  await mutate(async () => {
    const input = editEpoch;
    await api(
      `${path(article)}/proposals/${encodeURIComponent(proposal.id)}/${action}`,
      "POST",
      action === "reject" ? { reason } : {},
    );
    if (action === "accept") await refreshAfterWrite(article, input);
    else await loadDetails();
    show(
      action === "accept"
        ? "提案已接受，草稿已更新。"
        : "提案已驳回，草稿保持不变。",
    );
  });
}
async function loadDetails(
  proposalsPage = proposalOffset,
  revisionsPage = revisionOffset,
) {
  if (!current) return;
  const article = current,
    epoch = ++detailEpoch;
  const [proposals, revisions] = await Promise.all([
    api(
      `${path(article)}/proposals?offset=${proposalsPage}&limit=${PAGE_SIZE + 1}`,
    ),
    api(
      `${path(article)}/revisions?offset=${revisionsPage}&limit=${PAGE_SIZE + 1}`,
    ),
  ]);
  if (epoch !== detailEpoch || current?.id !== article.id) return;
  proposalOffset = proposalsPage;
  revisionOffset = revisionsPage;
  $("proposals").replaceChildren();
  const statuses = {
    pending: "待审核",
    accepted: "已接受",
    rejected: "已驳回",
  };
  for (const proposal of proposals.slice(0, PAGE_SIZE)) {
    const panel = node("section", "", "proposal");
    panel.append(
      node("strong", proposal.title),
      node(
        "p",
        `基于 v${proposal.base_revision} · ${statuses[proposal.status] || proposal.status}`,
        "muted",
      ),
    );
    if (proposal.reviewed_at)
      panel.append(
        node(
          "p",
          `审核人 ${proposal.reviewed_by} · ${new Date(proposal.reviewed_at).toLocaleString()}`,
          "muted",
        ),
      );
    if (proposal.rejection_reason)
      panel.append(node("p", `驳回理由：${proposal.rejection_reason}`));
    const diff = node("details", ""),
      summary = node("summary", "查看差异");
    summary.setAttribute("role", "button");
    diff.append(summary, comparison(article, proposal));
    panel.append(diff);
    if (proposal.status === "pending") {
      const accept = node("button", "接受提案", "secondary review-action");
      accept.disabled = busy;
      accept.addEventListener("click", () =>
        protect(() => review(article, proposal, "accept")),
      );
      panel.append(accept);
      const form = node("form", "", "reject-form"),
        reason = node("textarea", ""),
        reject = node("button", "驳回提案", "secondary review-action");
      reason.required = true;
      reason.maxLength = 2000;
      reason.rows = 2;
      reason.placeholder = "说明需要修改的原因";
      reason.setAttribute("aria-label", "驳回理由");
      reject.type = "submit";
      reject.disabled = busy;
      form.append(reason, reject);
      form.addEventListener("submit", (event) => {
        event.preventDefault();
        if (!reason.value.trim()) {
          show("请填写驳回理由。", true);
          return;
        }
        protect(() => review(article, proposal, "reject", reason.value));
      });
      panel.append(form);
    }
    $("proposals").append(panel);
  }
  if (!proposals.length)
    $("proposals").append(node("p", "这一页没有修改提案。", "muted"));
  pager($("proposals"), proposalsPage, proposals.length, (offset) =>
    loadDetails(offset, revisionOffset),
  );
  $("history").replaceChildren();
  for (const revision of revisions.slice(0, PAGE_SIZE)) {
    const item = node("details", "", "history-item");
    item.append(
      node("summary", `v${revision.revision} · ${revision.title}`),
      node("pre", revision.body),
    );
    $("history").append(item);
  }
  pager($("history"), revisionsPage, revisions.length, (offset) =>
    loadDetails(proposalOffset, offset),
  );
}
$("login-form").addEventListener("submit", (event) => {
  event.preventDefault();
  protect(async () => {
    const button = event.target.querySelector("button");
    button.disabled = true;
    try {
      await refreshCSRF();
      const data = new FormData(event.target);
      await api("/api/v1/auth/login", "POST", {
        email: data.get("email"),
        password: data.get("password"),
      });
      event.target.reset();
      await enter();
    } finally {
      button.disabled = false;
    }
  });
});
$("logout").addEventListener("click", () =>
  protect(async () => {
    if (
      busy ||
      ((dirty || siteDirty) && !confirm("有未保存的修改，确定退出登录吗？"))
    )
      return;
    await mutate(async () => {
      await api("/api/v1/auth/logout", "POST", {});
      dirty = siteDirty = false;
      location.reload();
    });
  }),
);
$("new-article").addEventListener("click", () => {
  if (!busy && discard("草稿有未保存的修改，确定新建文章吗？")) {
    selectionEpoch++;
    fill(null);
  }
});
$("article-form").addEventListener("input", () => {
  dirty = true;
  editEpoch++;
  $("revision-label").textContent = "有未保存的修改";
  updateActions();
});
window.addEventListener("beforeunload", (event) => {
  if (dirty || siteDirty) {
    event.preventDefault();
    event.returnValue = "";
  }
});
$("article-form").addEventListener("submit", (event) => {
  event.preventDefault();
  protect(() =>
    mutate(async () => {
      const input = editEpoch,
        article = current,
        data = Object.fromEntries(new FormData(event.target));
      data.tags = [
        ...new Set(
          String(data.tags)
            .split(/[,，]/)
            .map((tag) => tag.trim())
            .filter(Boolean),
        ),
      ];
      data.expected_revision = article?.revision ?? 0;
      const saved = await api(
        article ? path(article) : `${base()}/articles`,
        article ? "PATCH" : "POST",
        data,
      );
      keepOrFill(saved, input);
      await Promise.all([loadDetails(), loadArticles()]);
      show(dirty ? "草稿已保存，新增修改仍保留，请再次保存。" : "草稿已保存。");
    }),
  );
});
$("publish").addEventListener("click", () =>
  protect(() =>
    mutate(async () => {
      if (!current || dirty) return;
      const article = current,
        input = editEpoch;
      await api(`${path(article)}/publish`, "POST", {
        expected_revision: article.revision,
      });
      await refreshAfterWrite(article, input);
      show("当前已保存版本已发布。");
    }),
  ),
);
$("unpublish").addEventListener("click", () =>
  protect(() =>
    mutate(async () => {
      if (!current) return;
      const article = current,
        input = editEpoch;
      await api(`${path(article)}/unpublish`, "POST", {
        expected_version: article.version,
      });
      await refreshAfterWrite(article, input);
      show("文章已撤回公开发布。");
    }),
  ),
);
$("new-proposal").addEventListener("click", () =>
  protect(() =>
    mutate(async () => {
      if (!current) return;
      const form = new FormData($("article-form"));
      await api(`${path(current)}/proposals`, "POST", {
        title: form.get("title"),
        body: form.get("body"),
        base_revision: current.revision,
      });
      await loadDetails(0, revisionOffset);
      show("提案已提交；编辑内容仍保留，原草稿保持不变。");
    }),
  ),
);
$("nav-articles").addEventListener("click", () => {
  if (busy) return;
  sectionEpoch++;
  $("articles").hidden = false;
  $("site-settings").hidden = true;
  $("nav-articles").classList.add("active");
  $("nav-site").classList.remove("active");
});
$("nav-site").addEventListener("click", () =>
  protect(async () => {
    if (
      busy ||
      (siteDirty && !confirm("站点设置有未保存的修改，确定重新读取吗？"))
    )
      return;
    const epoch = ++sectionEpoch,
      site = await api("/api/v1/blog/site");
    if (epoch !== sectionEpoch) return;
    $("site-form").elements.title.value = site.title;
    $("site-form").elements.description.value = site.description;
    siteDirty = false;
    $("articles").hidden = true;
    $("site-settings").hidden = false;
    $("nav-site").classList.add("active");
    $("nav-articles").classList.remove("active");
  }),
);
$("site-form").addEventListener("input", () => {
  siteDirty = true;
  siteEpoch++;
  sectionEpoch++;
});
$("site-form").addEventListener("submit", (event) => {
  event.preventDefault();
  protect(() =>
    mutate(async () => {
      const input = siteEpoch;
      await api(
        `${base()}/site`,
        "PUT",
        Object.fromEntries(new FormData(event.target)),
      );
      if (input === siteEpoch) siteDirty = false;
      show(siteDirty ? "设置已保存，新增修改仍未保存。" : "站点设置已保存。");
    }),
  );
});
try {
  await enter();
} catch (error) {
  if (error.status !== 401) show(error.message, true);
}
