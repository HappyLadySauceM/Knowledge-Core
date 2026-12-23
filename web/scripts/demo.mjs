import fs from "node:fs";
import { artwork } from "./cover-art.mjs";
const { BLOG_USER: identifier, BLOG_PASSWORD: password } = process.env;
if (!identifier || !password) throw Error("请设置 BLOG_USER 和 BLOG_PASSWORD");
const manifest = new URL("../../data/blog-demo.json", import.meta.url);
const state = fs.existsSync(manifest)
  ? JSON.parse(fs.readFileSync(manifest))
  : { assets: {}, posts: {}, terms: {}, comments: {} };
const persist = () => {
  fs.writeFileSync(
    new URL(manifest.href + ".tmp"),
    JSON.stringify(state, null, 2),
  );
  fs.renameSync(new URL(manifest.href + ".tmp"), manifest);
};
const cookies = new Map();
let token = "";
async function call(path, method = "GET", data) {
  const binary = Buffer.isBuffer(data);
  const res = await fetch("http://127.0.0.1:8081/api/v1" + path, {
    method,
    headers: {
      origin: "https://localhost:3000",
      cookie: [...cookies.values()].join("; "),
      "X-CSRF-Token": token,
      "Content-Type": binary ? "application/octet-stream" : "application/json",
    },
    body: binary ? data : JSON.stringify(data),
  });
  for (const v of res.headers.getSetCookie()) {
    const pair = v.split(";")[0];
    cookies.set(pair.split("=")[0], pair);
  }
  const json = await res.json();
  if (!res.ok) throw Error(path + " " + json.message + " " + res.status);
  return json.data;
}
token = (await call("/auth/csrf")).token;
const login = await call("/auth/login", "POST", { identifier, password });
token = login.csrf_token || token;
const site = () => call("/admin/site");
function saveSite({ version, ...settings }) {
  return call("/admin/site", "PUT", { ...settings, expected_version: version });
}
const articles = "/admin/articles/",
  comments = "/admin/comments",
  files = "/admin/files/",
  taxonomy = "/admin/terms/";
const categories = [
  ["frontend", "前端开发", "#4276ff", "Code"],
  ["backend", "后端技术", "#ff8648", "Server"],
  ["life", "生活随笔", "#16bda3", "Coffee"],
  ["tools", "开发工具", "#8c6bef", "Terminal"],
  ["design", "架构设计", "#ef6081", "Layers"],
];
const tags =
  "CSS Git Go JavaScript UI Markdown SQLite HTTP 摄影 阅读 徒步 设计 工作流 笔记 性能".split(
    " ",
  );
const entries = [
  [
    "lake",
    "山与湖之间，留给自己的清晨",
    2,
    [8, 10],
    "天刚亮时，湖边的小屋还没醒。带着一台相机出门，我只拍了三张照片。",
    "第一班车停在桥头。我把手机调成飞行模式，沿着湿漉漉的松针走到水边。湖对面的窗户里亮着一盏黄灯，水里的那盏被风吹成了一串。",
    "等一阵风",
    "我原本想拍一张完整的倒影。第一张里，水面平得像纸。第二张起了风，远山被揉碎，轮廓忽然有了笔触。第三张是给同行的朋友拍的，他背对着镜头，正把热茶倒进杯盖。",
    "回程的路",
    "回去整理照片，我把第三张洗了出来。每次看到它，都能想起那个清晨，手指贴上杯壁时一点点恢复的知觉。",
  ],
  [
    "small-commits",
    "让 Git 提交记录更好读的三个习惯",
    3,
    [1, 12],
    "把一次大改动拆成可以独立阅读的小故事，给未来的自己留一张地图。",
    "周五下班前，我打开三个月前的一次提交，标题只有两个字：优化。改了三十个文件，却看不出哪一行和今天的问题有关。",
    "先挑出一件事",
    "把格式整理单独提交。一个文件里混了几件事时，我用 git add -p 按块选择，再用下面的命令通读暂存区。",
    "交代原因",
    "标题写可观察到的行为，正文交代取舍。最后关掉编辑器，只看差异和说明，检查陌生人能否复述这次修改。",
    "git diff --cached",
  ],
  [
    "grid",
    "从一张卡片开始，搭建响应式网格",
    0,
    [0, 4, 11],
    "用 Grid 给卡片留出呼吸空间，在不同屏幕上找到恰好的列数。",
    "我通常先在手机上排一张卡片。给最长的标题留两行，给图片设定稳定的宽高比，再逐渐拉宽窗口。",
    "决定列宽",
    "试着让最小列宽取容器和 18rem 中较小的值。这样，窄侧栏里的卡片也能完整显示。",
    "验证边界",
    "把页面缩放到两倍，再塞进一段没有空格的长链接。必要时给文字设置 overflow-wrap，观察滚动条是否消失。",
    "display: grid;\ngrid-template-columns: repeat(auto-fit,minmax(min(100%,18rem),1fr));\ngap: 1rem;",
  ],
  [
    "reading",
    "夜读手记：为一本书留一页空白",
    2,
    [9, 13],
    "从整页摘抄到只写一个问题，我重新整理了自己的读书笔记。",
    "书架上有几本用满了便签的书，我却很少再翻开。周末收拾屋子时，一张掉下来的车票让我想起当年读书的那趟火车。",
    "记住相遇的时刻",
    "我开始在扉页写下日期、地点和一个问题。读完以后，先合上书，在纸上画出还记得的场景。",
    "隔周再读",
    "隔一周重新回答开头的问题。答案常常比第一遍短得多，剩下的空白刚好容得下下一次重读。",
  ],
  [
    "keys",
    "键盘上的工作台：我的快捷键笔记",
    3,
    [12, 13],
    "用一周的时间观察重复动作，整理一份真正能记住的快捷键清单。",
    "我把一张小纸片贴在屏幕边。每次伸手找鼠标，就在纸上记下想完成的动作。",
    "从最高频的动作开始",
    "一周后，切换文件、定位符号和打开终端占了大半张纸。我先在命令面板里找到它们，记下当前系统对应的组合键。",
    "减少冲突",
    "浏览器和编辑器里相似的动作尽量保持一致。两周没用过的自定义绑定就删掉，纸片也慢慢变小了。",
  ],
  [
    "boundary",
    "画出系统边界，从一次发布说起",
    4,
    [11, 5],
    "草稿、发布版本和读者看到的文章，分别应该住在哪里？",
    "编辑刚刚改完标题，还没检查正文。此时读者打开链接，应该看见上一次确认过的完整内容。",
    "沿着读者的路径走",
    "把线上版本号写在文章上，读取时用它找到对应的快照。这样，编辑动作只会推进草稿版本。",
    "给失败留出位置",
    "发布时同时检查预期版本和资源状态。假设两位编辑同时按下按钮，第二个请求应该能清楚说明需要重新确认哪些内容。",
  ],
  [
    "color",
    "给界面做一套有层次的配色",
    0,
    [0, 11, 4],
    "从正文、边框到操作按钮，试着用少量颜色表达信息层次。",
    "第一次给页面换深色主题时，我逐个替换色值，最后发现有些边框亮得比文字更抢眼。",
    "按用途命名",
    "先把界面转为灰度。分清页面、卡片和浮层各自的底色，再给正文和次要说明分配不同的明度。",
    "加回强调色",
    "只给最重要的操作和选中项加入强调色。用键盘走一遍表单，确保焦点轮廓在两种主题里都看得清。",
  ],
  [
    "go",
    "一次 Go 接口慢查询的排查记录",
    1,
    [2, 6, 14],
    "从请求耗时到查询计划，记录一个列表页面的性能排查过程。",
    "本地测试库只有十篇文章，列表一直很快。直到导入一年的归档，翻页时才感觉到明显的停顿。",
    "先定位时间花在哪里",
    "分别记录数据库查询和响应编码的时间。把列表中用不到的正文移出查询后，编码时间明显缩短。",
    "验证猜想",
    "在相同数据集上检查查询计划，比较是否需要额外排序。把常用筛选条件与排序字段放在一起考虑，最后复测写入开销。",
    "EXPLAIN QUERY PLAN SELECT title FROM posts ORDER BY created_at DESC LIMIT 10;",
  ],
  [
    "walk",
    "沿着河岸走到城市尽头",
    2,
    [8, 10],
    "一条不用规划的周末路线，沿途是桥、旧厂房和开满小花的堤岸。",
    "周六早晨，窗外的云很低。我带了一瓶水，从家门口的石桥出发，决定一直沿河走下去。",
    "桥下的声音",
    "走过第三座桥时，头顶的车声变得很远。有人在桥洞里练萨克斯，同一句旋律吹了七遍。",
    "最后一班渡船",
    "傍晚我搭渡船回来。船身一晃，今天走过的路便折叠成对岸一条窄窄的线。",
  ],
  [
    "cache",
    "重新认识浏览器里的 HTTP 缓存",
    1,
    [7, 3, 14],
    "从一次刷新开始，读懂请求和响应里关于新鲜度的约定。",
    "修改一张封面后，新开窗口能看见新图，旧页面却一直显示昨天的版本。我打开网络面板，按下了刷新。",
    "检查资源地址",
    "固定地址的图片适合用验证器判断是否发生变化。带内容指纹的静态文件可以在内容更新时生成新的地址。",
    "观察第二次请求",
    "保留网络日志，确认没有勾选禁用缓存。比较首次访问和再次导航时的状态、传输体积及响应头。",
  ],
  [
    "spacing",
    "设计稿里的间距如何落到代码里",
    0,
    [4, 0],
    "从四个基础间距出发，梳理常用组件的节奏。",
    "我截下了首页的三个模块，遮住文字，只保留色块。",
    "先分组",
    "把关系紧密的元素放得更近，再增加不同组之间的距离。",
    "再命名",
    "把反复出现的值提取出来，在按钮、卡片和列表里逐个验证。",
  ],
  [
    "offline",
    "离线写作工具的第一张草图",
    4,
    [5, 3],
    "在断网的火车上，编辑器怎样保住一段还没写完的文字？",
    "火车开进隧道，右上角的小圆点一直在转。",
    "记录变化",
    "本地按文档编号存储草稿，保留最近一次同步的版本号。",
    "恢复连接",
    "先读取远端版本。遇到冲突时，给作者看两份内容，保留选择的机会。",
  ],
];
async function seed() {
  if (!state.before) {
    state.before = await site();
    persist();
  }
  const existing = await call("/blog/terms");
  for (const [kind, values] of [
    ["categories", categories],
    ["tags", tags.map((name, i) => ["topic-" + i, name])],
  ]) {
    for (const [i, [slug, name, color = "", icon = ""]] of values.entries()) {
      const key = kind + "/" + slug;
      if (
        state.terms[key] ||
        existing.some((t) => t.kind === kind && t.slug === slug)
      )
        continue;
      const fields = {
        name,
        color,
        icon,
        priority: kind === "categories" && i < 3 ? i + 1 : 0,
      };
      await call(taxonomy + key, "POST", fields);
      state.terms[key] = { ...fields, slug, kind };
      persist();
    }
  }
  for (let i = -1; i < entries.length; i++) {
    if (state.assets[i]) continue;
    const buf = await artwork(i);
    const up = await call("/admin/uploads", "POST", {
      name: (entries[i]?.[0] || "avatar") + ".webp",
      size: buf.length,
    });
    const a = await call("/admin/uploads/" + up.id + "/bytes", "PUT", buf);
    await call(files + a.id, "PATCH", {
      expected_generation: a.generation,
      visibility: "public",
    });
    state.assets[i] = { id: a.id, generation: a.generation + 1 };
    persist();
  }
  if (
    !state.after &&
    !["avatar", "nickname", "bio", "slogan", "subtitle", "announcement"].some(
      (key) => state.before[key],
    )
  ) {
    await saveSite({
      ...state.before,
      avatar: state.assets[-1].id,
      nickname: "小核同学",
      bio: "写代码，也收藏沿途的风景。",
      slogan: "保持好奇，常写常新。",
      subtitle: "关于技术、设计与日常生活的个人博客",
      announcement:
        "欢迎来访！这里记录开发手记和生活片段，欢迎在文章下留言交流。",
    });
    state.after = { version: state.before.version + 1 };
    persist();
  }
  for (const [i, [slug, title, c, ts, summary, intro, h, p, h2, p2, code]] of [
    ...entries.entries(),
  ].reverse()) {
    if (state.posts[slug]) continue;
    const body = [
      intro,
      "## " + h,
      p,
      code
        ? "```" + (["", "bash", "css"][i] || "sql") + "\n" + code + "\n```"
        : "",
      "## " + h2,
      p2,
    ]
      .filter(Boolean)
      .join("\n\n");
    const a = await call("/admin/articles", "POST", {
      title,
      slug,
      body,
      summary,
      tags: ts.map((j) => "topic-" + j),
      category: categories[c][0],
      featured: i < 3 ? i + 1 : 0,
      closed: false,
      cover: state.assets[i].id,
    });
    state.posts[slug] = a;
    persist();
    if (i < 10) {
      await call(articles + a.id + "/publish", "POST", {
        expected_revision: a.revision,
      });
      state.posts[slug] = await call(articles + a.id);
      persist();
    }
  }
  for (const [i, body] of [
    "那盏被风吹散的灯，读到这里停了一会儿。",
    "暂存之前分块检查，今天就用上了。",
    "窄屏的例子很有用，谢谢分享！",
    "我也喜欢在书里夹车票。",
    "想看看完整的快捷键清单！",
    "期待下一篇讲讲版本恢复。",
  ].entries()) {
    if (state.comments[i]) continue;
    const slug = entries[i][0];
    await call("/blog/articles/" + slug + "/comments", "POST", {
      nickname: ["小满", "北风", "夏木", "半夏", "阿远", "小舟"][i],
      body,
    });
    const v = (await call(comments)).find(
      (x) => x.body === body && x.article_id === state.posts[slug].id,
    );
    if (i < 4) {
      v.status = "approved";
      v.reply = i === 0 ? "谢谢你读到了这里，也祝你有一个晴朗的早晨。" : "";
      await call(comments + "/" + v.id, "PATCH", {
        status: v.status,
        reply: v.reply,
      });
    }
    state.comments[i] = v;
    persist();
  }
  console.log(await call("/admin/dashboard"));
}
async function clean() {
  if (!state.before) return;
  const current = await site();
  if (current.version === state.after?.version)
    await saveSite({ ...state.before, version: current.version });
  const commentsList = [];
  for (;;) {
    const { rows, total } = await call(
      comments + "?page=1&limit=50&offset=" + commentsList.length,
    );
    commentsList.push(...rows);
    if (commentsList.length >= total) break;
    if (!rows.length) throw Error("读取评论失败，已暂停清理");
  }
  for (const [slug, p] of Object.entries(state.posts)) {
    const refs = commentsList.filter((x) => x.article_id === p.id);
    if (
      refs.some(
        (x) =>
          !Object.values(state.comments).some(
            (y) =>
              y.id === x.id &&
              y.body === x.body &&
              y.nickname === x.nickname &&
              y.status === x.status &&
              y.reply === x.reply,
          ),
      )
    )
      continue;
    const result = await call("/admin/articles/batch", "POST", {
      action: "delete",
      items: [{ id: p.id, version: p.version, revision: p.revision }],
    });
    if (result[0].success) {
      delete state.posts[slug];
      for (const [key, comment] of Object.entries(state.comments))
        if (comment.article_id === p.id) delete state.comments[key];
    }
    persist();
  }
  const terms = await call("/blog/terms");
  for (const [k, t] of Object.entries(state.terms)) {
    if (!terms.some((x) => Object.keys(t).every((f) => x[f] === t[f])))
      continue;
    try {
      await call(taxonomy + k, "DELETE");
      delete state.terms[k];
    } catch {
      console.warn("保留", k);
    }
  }
  for (const [i, a] of Object.entries(state.assets)) {
    try {
      await call(files + a.id, "DELETE", { expected_generation: a.generation });
      delete state.assets[i];
    } catch {
      console.warn("保留", a.id);
    }
  }
  persist();
  if (
    ![state.assets, state.posts, state.terms].some((x) => Object.keys(x).length)
  )
    fs.unlinkSync(manifest);
  else console.warn("保留有修改或引用的记录，请查看", manifest.pathname);
}
try {
  await (process.argv[2] === "clean" ? clean() : seed());
} finally {
  await call("/auth/logout", "POST");
}
