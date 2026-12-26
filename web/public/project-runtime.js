/* global window, document, URL, TextDecoder, Blob, DOMParser, XMLHttpRequest */
// Only the sandbox creates executable URLs. The parent passes the archive once.
// 只有沙箱创建可执行的 URL，父页面仅传入一次项目文件。
window.addEventListener("message", function start(event) {
  if (event.source !== window.parent || !(event.data instanceof Map)) return;
  window.removeEventListener("message", start);
  const files = event.data;
  const decoder = new TextDecoder();
  const root = "https://project.invalid/";
  const urls = new Map();
  const types = {
    js: "text/javascript",
    mjs: "text/javascript",
    css: "text/css",
    wasm: "application/wasm",
    json: "application/json",
    svg: "image/svg+xml",
    jpg: "image/jpeg",
    jpeg: "image/jpeg",
    png: "image/png",
    webp: "image/webp",
    avif: "image/avif",
    gif: "image/gif",
    woff: "font/woff",
    woff2: "font/woff2",
    ttf: "font/ttf",
    otf: "font/otf",
    mp4: "video/mp4",
    webm: "video/webm",
    mp3: "audio/mpeg",
    wav: "audio/wav",
    html: "text/html",
    txt: "text/plain",
  };
  const pageBase = new URL(document.baseURI);
  const directory = new URL(".", pageBase).pathname;
  function pathFor(value, base) {
    try {
      const url = new URL(value, root + base);
      if (
        url.origin === "https://project.invalid" ||
        url.origin === pageBase.origin
      )
        return decodeURIComponent(
          url.origin === pageBase.origin && url.pathname.startsWith(directory)
            ? url.pathname.slice(directory.length)
            : url.pathname.slice(1),
        ).normalize("NFC");
    } catch {
      return "";
    }
  }
  function resolve(value, base = "") {
    if (!value || value.startsWith("#")) return value;
    return urls.get(pathFor(value, base)) || value;
  }
  function css(text, base) {
    return text.replace(
      /url\(\s*(['"]?)([^)'"]+)\1\s*\)/gi,
      (match, quote, path) => {
        const url = resolve(path.trim(), base);
        return url.startsWith("blob:") ? 'url("' + url + '")' : match;
      },
    );
  }
  function script(text, base) {
    // Blob modules have no directory. Give imports a stable key, including cycles.
    // Blob 模块没有目录，使用固定的导入映射键以支持循环引用。
    return text
      .replace(
        /\b(from\s*|import\s*(?:\(\s*)?)(["'])([^'"]+)\2/g,
        (match, prefix, quote, path) => {
          const target = pathFor(path, base);
          return files.has(target)
            ? prefix + JSON.stringify("project:" + encodeURIComponent(target))
            : match;
        },
      )
      .replace(
        /\bnew\s+URL\(\s*(["'])([^'"]+)\1\s*,\s*import\.meta\.url\s*\)/g,
        (match, quote, path) => {
          const url = resolve(path, base);
          return url.startsWith("blob:")
            ? "new URL(" + JSON.stringify(url) + ")"
            : match;
        },
      )
      .replace(/\bimport\.meta\.url\b/g, () => JSON.stringify(root + base));
  }
  for (const [name, bytes] of files) {
    const ext = name.split(".").pop().toLowerCase();
    const type = types[ext] || "application/octet-stream";
    if (type === "text/css" || type === "text/javascript") continue;
    urls.set(name, URL.createObjectURL(new Blob([bytes], { type })));
  }
  for (const [name, bytes] of files) {
    if (urls.has(name)) continue;
    const isStyle = /\.css$/i.test(name);
    const code = (isStyle ? css : script)(decoder.decode(bytes), name);
    urls.set(
      name,
      URL.createObjectURL(
        new Blob([code], { type: isStyle ? "text/css" : "text/javascript" }),
      ),
    );
  }
  const fetchFile = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const url = typeof input === "string" ? input : input.url || input.href;
    const local = resolve(url);
    return fetchFile(local !== url ? local : input, init);
  };
  const open = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url, ...args) {
    return open.call(this, method, resolve(String(url)), ...args);
  };

  const page = new DOMParser().parseFromString(
    decoder.decode(files.get("index.html")),
    "text/html",
  );
  for (const el of page.querySelectorAll(
    "[src], link[href], [poster], [style]",
  )) {
    for (const attr of ["src", "href", "poster"])
      if (el.hasAttribute(attr))
        el.setAttribute(attr, resolve(el.getAttribute(attr)));
    if (el.hasAttribute("style"))
      el.setAttribute("style", css(el.getAttribute("style"), ""));
  }
  for (const el of page.querySelectorAll("style"))
    el.textContent = css(el.textContent, "");
  for (const el of page.querySelectorAll('script[type="module"]:not([src])'))
    el.textContent = script(el.textContent, "index.html");
  const map = page.createElement("script");
  map.type = "importmap";
  map.textContent = JSON.stringify({
    imports: Object.fromEntries(
      Array.from(urls, ([name, url]) => [
        "project:" + encodeURIComponent(name),
        url,
      ]),
    ),
  });
  page.head.prepend(
    document.querySelector("meta[http-equiv]").cloneNode(),
    map,
  );
  // document.open clears the bootstrap listeners. Install gestures in the final document.
  // document.open 会清除引导页的监听器，翻页手势要装在最终文档里。
  const input = document.getElementById("hero-input");
  if (input) {
    const gestures = page.createElement("script");
    gestures.textContent = input.textContent;
    map.after(gestures);
  }
  document.open();
  document.write("<!doctype html>" + page.documentElement.outerHTML);
  document.close();
});
