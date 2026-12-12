import { cannotOpenChatText, cannotOpenChatTitle } from "@/observe/not-openable"

export function RequestNotFound({ removed }: { removed: boolean }) {
  const text = removed ? "This chat no longer exists." : cannotOpenChatText
  return (
    <p role="alert" className="text-13 text-muted-foreground">
      {cannotOpenChatTitle}. {text}
    </p>
  )
}
