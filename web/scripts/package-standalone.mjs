import { cp } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { resolve } from "node:path";

// Next's standalone server requires its static assets beside the traced server output.
// Next 独立服务需要静态资源与追踪后的服务输出一起交付。
const root = fileURLToPath(new URL("..", import.meta.url));
await cp(
  resolve(root, ".next/static"),
  resolve(root, ".next/standalone/.next/static"),
  { recursive: true },
);
await cp(resolve(root, "public"), resolve(root, ".next/standalone/public"), {
  recursive: true,
});
