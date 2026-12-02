import Markdown, { type Components } from "react-markdown"
import remarkGfm from "remark-gfm"

import {
  commentRehypePlugins,
  components,
  MarkdownLink,
  markdownRehypePlugins,
} from "@/panels/text/html"
import { safeUrl } from "@/panels/text/safe-url"

const paragraph: Components["p"] = ({ children, style }) => (
  <p style={style} className="my-2 first:mt-0 last:mb-0">
    {children}
  </p>
)

const personComponents: Components = { ...components, p: paragraph }

const agentComponents: Components = {
  ...components,
  p: paragraph,
  img({ src, alt, title }) {
    if (typeof src !== "string" || src === "") return <>{alt}</>
    return (
      <MarkdownLink href={src} title={title}>
        {alt !== undefined && alt !== "" ? alt : src}
      </MarkdownLink>
    )
  },
}

export function FindingMarkdown({
  markdown,
  agent,
}: {
  markdown: string
  agent: boolean
}) {
  return (
    <div className="min-w-0 wrap-anywhere">
      <Markdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={agent ? commentRehypePlugins : markdownRehypePlugins}
        urlTransform={(url) => safeUrl(url)}
        components={agent ? agentComponents : personComponents}
      >
        {markdown}
      </Markdown>
    </div>
  )
}
