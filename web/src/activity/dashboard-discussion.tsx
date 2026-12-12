import { RequestCommentAccess } from "@/access/request-comment-access"
import { DiscussionFeed } from "@/discussion/discussion"

export function DashboardDiscussion({
  dashboardId,
  apiId,
  focusedThreadId,
}: {
  dashboardId: string
  apiId: string
  focusedThreadId: string | undefined
}) {
  return (
    <DiscussionFeed
      target={`dashboard:${dashboardId}`}
      hint="Everyone who can see this dashboard sees it"
      placeholder="Message everyone, or @ an agent"
      emptyText="No messages yet. Ask a question or leave a note."
      focusedThreadId={focusedThreadId}
      readOnlyAction={
        <RequestCommentAccess object={{ kind: "dashboard", id: apiId }} />
      }
    />
  )
}
