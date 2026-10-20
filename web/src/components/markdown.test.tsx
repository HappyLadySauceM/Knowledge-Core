import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Markdown, headings } from "./markdown";

describe("shared Markdown trust boundary", () => {
  it("drops scripts, raw HTML and executable URLs", () => {
    const { container } = render(
      <Markdown
        source={
          "## 安全标题\n\n<script>alert(1)</script>\n\n[危险链接](javascript:alert(1))\n\n**正常文字**"
        }
      />,
    );
    expect(container.querySelector("script")).toBeNull();
    expect(container.innerHTML).not.toContain("javascript:");
    expect(screen.getByRole("heading", { name: "安全标题" })).toHaveAttribute(
      "id",
      "section-安全标题",
    );
    expect(screen.getByText("正常文字")).toBeInTheDocument();
  });
  it("makes code and table scroll regions keyboard reachable", () => {
    render(
      <Markdown
        source={"```text\nlong-code\n```\n\n| A |\n| --- |\n| value |"}
      />,
    );
    expect(
      screen.getByRole("region", { name: "代码块" }),
    ).toHaveAttribute("tabindex", "0");
    expect(
      screen.getByRole("region", { name: "表格横向滚动" }),
    ).toHaveAttribute("tabindex", "0");
  });
  it("does not treat fenced code as a table-of-contents heading", () => {
    expect(
      headings("## 正文\n```md\n## 代码\n```\n### 小节").map((h) => h.text),
    ).toEqual(["正文", "小节"]);
  });
});
