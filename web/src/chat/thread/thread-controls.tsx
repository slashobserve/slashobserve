import { useQueryClient } from "@tanstack/react-query"
import { CheckIcon } from "lucide-react"

import { chatKeys, observeKeys } from "@/api/keys"
import { sameWindow } from "@/bench/step-model"
import { Button } from "@/components/ui/button"
import type { ObserveRequest } from "@/observe/queries"
import { RunStopButton, StepRerunButton } from "@/observe/request-actions"

import { threadActions } from "./thread-model"
import { useSetThreadResolved, type ThreadState } from "./use-thread"

export function useThreadControls(
  chatId: string,
  threadId: string,
  state: ThreadState
) {
  const queryClient = useQueryClient()
  const setResolved = useSetThreadResolved(chatId, threadId)
  const { root, request } = state
  const actions =
    root === undefined
      ? { stop: false, resolve: false, reopen: false, rerun: false }
      : threadActions(root, request)
  return {
    actions,
    pending: setResolved.isPending,
    resolve: () => setResolved.mutate(true),
    reopen: () => setResolved.mutate(false),
    afterRerun: (next: ObserveRequest) => {
      void queryClient.invalidateQueries({
        queryKey: chatKeys.messages(chatId),
      })
      void queryClient.invalidateQueries({
        queryKey: chatKeys.thread(chatId, threadId),
      })
      void queryClient.invalidateQueries({
        queryKey: observeKeys.request(next.id),
      })
    },
  }
}

export type ThreadControls = ReturnType<typeof useThreadControls>

export function ResolveButton({
  controls,
  size,
}: {
  controls: ThreadControls
  size: "sm" | "default"
}) {
  const { actions } = controls
  if (!actions.resolve && !actions.reopen) return null
  return (
    <Button
      type="button"
      variant="outline"
      size={size}
      disabled={controls.pending}
      onClick={actions.resolve ? controls.resolve : controls.reopen}
    >
      <CheckIcon aria-hidden="true" />
      {actions.resolve ? "Resolve" : "Reopen"}
    </Button>
  )
}

export function ThreadActionButtons({
  request,
  controls,
}: {
  request: ObserveRequest | undefined
  controls: ThreadControls
}) {
  const window = request === undefined ? null : sameWindow(request)
  return (
    <>
      {request === undefined || !controls.actions.stop ? null : (
        <RunStopButton request={request} />
      )}
      <ResolveButton controls={controls} size="default" />
      {request === undefined ||
      window === null ||
      !controls.actions.rerun ? null : (
        <StepRerunButton
          request={request}
          label="Re-run"
          window={window}
          quiet
          onRerun={controls.afterRerun}
        />
      )}
    </>
  )
}
