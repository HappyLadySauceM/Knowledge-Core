import Markdown from "react-markdown";
import gfm from "remark-gfm";
import highlight from "rehype-highlight";
export default function Answer({ text }: { text: string }) {
  return (
    <div className="chat-answer">
      <Markdown
        skipHtml
        disallowedElements={["img", "a", "input"]}
        unwrapDisallowed
        remarkPlugins={[gfm]}
        rehypePlugins={[highlight]}
      >
        {text}
      </Markdown>
    </div>
  );
}
