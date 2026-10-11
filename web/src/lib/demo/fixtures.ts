import {
  memoryDocumentId,
  initialKnowledge,
  knowledgeBody,
} from "./knowledge-fixtures";
import type { Document, DemoState, Proposal } from "./types";
import { workspaceFixtures } from "./workspace-fixtures";

export const OWNER_ID = "10000000-0000-4000-8000-000000000001";
export const ORG_ID = "20000000-0000-4000-8000-000000000001";
export const FIRST_ID = "30000000-0000-4000-8000-000000000001";
export const site = {
  title: "Knowledge Lab",
  description:
    "关于产品、技术与协作的持续记录。让想法有处落笔，让知识在团队中流动。",
};
export const documentBody = `每一篇好文档，往往都始于一个还不够完整的想法。它可能来自一次讨论、一段代码，或者一个迟迟没有得到回答的问题。

我们相信，写作的价值不只是留下答案，也在于让思考的过程变得可见。

## 从记录开始

当信息越来越多，我们很容易把「收藏」误认为「理解」。真正能留下来的知识，需要经过整理、表达和讨论。

> 一个好的知识空间，应当让人愿意开始，也让后来的人看得懂。

不必等到观点完全成熟才开始写。先记录观察，再补上证据，最后把一个人的草稿变成团队能够继续讨论的文本。

## 给想法一个清晰的结构

写作时，我们通常会问三个问题：

1. 这篇文档想回答什么？
2. 哪些事实支撑这个结论？
3. 读者可以带走什么？

明确的问题，比漂亮的格式更重要。一个简短的提纲，就能让散落的想法找到方向。

### 使用 Markdown 保留表达

Markdown 让内容保持简单、可读，也让修改容易被追踪。一个例子：

\`\`\`go
type Document struct {
    Title    string
    Body     string
    Revision int64
}
\`\`\`

## 协作需要可见的边界

草稿可以继续修改，发布的内容应当保持稳定。修改提案让讨论有明确的起点，版本历史让每一次决定都有据可查。

| 动作 | 作用 |
| --- | --- |
| 保存草稿 | 留下一个可继续编辑的版本 |
| 提交提案 | 提出修改，等待明确的审核决定 |
| 发布文档 | 将已保存的版本交给读者 |

## 把知识交给下一位读者

我们不追求一次写完所有事情。把一个问题说清楚，让下一位读者能够接着思考，就已经足够有价值。

写作是一场持续的对话。今天留下的文字，可能就是明天讨论的开始。`;

const titles = [
  "让知识流动，而不只是被存储",
  "把一次技术讨论写成可复用的经验",
  "好的工作台，应该把注意力还给内容",
  "从一个人的草稿，到团队的共识",
  "版本历史里的那些小决定",
  "为长期阅读设计一篇文档",
  "轻量系统的边界与取舍",
  "如何让修改提案更容易被理解",
  "用 Markdown 建立清晰的写作习惯",
  "发布之前，我们会检查什么",
  "小团队也需要明确的协作边界",
  "将问题留在笔记里，把答案写成文档",
  "把复杂的事，拆成可以讨论的步骤",
  "一次代码评审带来的写作启发",
  "在信息很多的时候，保持表达简单",
  "好文档是留给未来的自己",
  "草稿：下一次分享的提纲",
  "草稿：阅读体验的几个观察",
  "草稿：组织权限的设计笔记",
  "草稿：结构化写作练习",
  "草稿：默认配置与使用体验",
  "草稿：一篇文档的修订过程",
  "草稿：更清晰的错误提示",
  "草稿：值得继续讨论的问题",
];
const categories = ["产品思考", "工程实践", "设计笔记", "团队协作"];

// Each provider gets fresh fixtures: demo writes never leak across server requests or browser reloads.
// 每个 Provider 获得独立数据；演示写入不会跨服务端请求或浏览器刷新泄漏。
export function createFixtures(): DemoState {
  const documents: Document[] = titles.map((title, index) => ({
    id: `30000000-0000-4000-8000-${String(index + 1).padStart(12, "0")}`,
    organization_id: ORG_ID,
    owner_id: OWNER_ID,
    title,
    slug: index === 0 ? "knowledge-in-motion" : `notes-${index + 1}`,
    body:
      index === 0
        ? documentBody + "\n\n这是当前草稿中新补充的一段，尚未发布。"
        : `关于「${title.replace("草稿：", "")}」的一次记录。\n\n${documentBody}`,
    category: categories[index % 4],
    tags: [index % 2 === 0 ? "知识管理" : "写作", categories[index % 4]],
    visibility: index >= 20 ? "private" : "organization",
    revision: index === 0 ? 23 : 1,
    published_revision: index < 16 ? (index === 0 ? 18 : 1) : 0,
    version: index === 0 ? 26 : 1,
  }));
  const published = Object.fromEntries(
    documents
      .filter((a) => a.published_revision)
      .map((a) => [
        a.id,
        {
          ...a,
          body: a.id === FIRST_ID ? documentBody : a.body,
          revision: a.published_revision,
        },
      ]),
  );
  const revisions = Object.fromEntries(
    documents.map((a) => [
      a.id,
      Array.from({ length: a.revision }, (_, i) => ({
        ...a,
        revision: a.revision - i,
        body:
          i === 0
            ? a.body
            : a.revision - i === a.published_revision
              ? published[a.id].body
              : `${documentBody}\n\n版本 ${a.revision - i} 的演示记录。`,
        tags: [...a.tags],
      })),
    ]),
  );
  const p = (
    id: string,
    status: Proposal["status"],
    base: number,
  ): Proposal => ({
    id: `40000000-0000-4000-8000-${id.padStart(12, "0")}`,
    document_id: FIRST_ID,
    author_id: OWNER_ID,
    title: documents[0].title,
    body: documentBody.replace(
      "先记录观察，再补上证据",
      "先写下问题与观察，再补上可验证的证据",
    ),
    base_revision: base,
    status,
    ...(status === "pending"
      ? {}
      : { reviewed_by: OWNER_ID, reviewed_at: "2026-10-08T02:00:00Z" }),
    ...(status === "rejected"
      ? { rejection_reason: "请补充一个具体的协作案例，再重新提交。" }
      : {}),
  });
  const proposals = Object.fromEntries(
    documents.map((a) => [
      a.id,
      a.id === FIRST_ID
        ? [
            p("1", "pending", 23),
            p("2", "pending", 22),
            p("3", "accepted", 20),
            p("4", "rejected", 21),
          ]
        : [],
    ]),
  );
  const memoryDocument = {
    ...documents[0],
    id: memoryDocumentId,
    title: "文档发布规范",
    slug: "publishing-knowledge",
    body: knowledgeBody(initialKnowledge),
    category: "组织知识",
    tags: ["发布", "规范"],
    visibility: "private" as const,
    revision: 1,
    version: 1,
    published_revision: 0,
    memorySources: initialKnowledge.sources,
  };
  documents.push(memoryDocument);
  revisions[memoryDocument.id] = [structuredClone(memoryDocument)];
  proposals[memoryDocument.id] = [];
  return {
    ...workspaceFixtures(OWNER_ID, FIRST_ID, documents[0]),
    documents,
    published,
    revisions,
    proposals,
    scenario: "normal",
  };
}
