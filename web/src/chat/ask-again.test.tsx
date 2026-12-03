import { screen, waitFor } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { completing } from "@/test/api-fixtures"
import { renderWithProviders } from "@/test/render"

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

import { AskAgainButton, useAskInChat } from "./ask-again"
import { must } from "@/test/must"

function stubCreate() {
  const fetch = vi.fn<(request: Request) => Promise<Response>>(() =>
    Promise.resolve(
      new Response(JSON.stringify({ request: { id: "r2", prompt: "q" } }), {
        status: 202,
        headers: { "Content-Type": "application/json" },
      })
    )
  )
  vi.stubGlobal("fetch", completing(fetch))
  return fetch
}

function render(props: Partial<Parameters<typeof AskAgainButton>[0]> = {}) {
  const onSent = vi.fn()
  const result = renderWithProviders(
    <DropdownMenu>
      <DropdownMenuTrigger>Answer actions</DropdownMenuTrigger>
      <DropdownMenuContent>
        <AskAgainButton
          prompt="which logs exist"
          disabled={false}
          onSent={onSent}
          {...props}
        />
      </DropdownMenuContent>
    </DropdownMenu>,
    { route: { path: "/", url: "/" } }
  )
  async function askAgain() {
    await result.user.click(
      await screen.findByRole("button", { name: "Answer actions" })
    )
    await result.user.click(
      await screen.findByRole("menuitem", { name: /^Ask again/ })
    )
  }
  return { ...result, onSent, askAgain }
}

function Investigator({ onSent }: { onSent: () => void }) {
  const { ask } = useAskInChat({ chatId: "c1", onSent })
  return (
    <button
      type="button"
      onClick={() =>
        void ask("Investigate what started at 20:41", {
          from: "1764792000000",
          to: "1764795600000",
        })
      }
    >
      Investigate
    </button>
  )
}

afterEach(() => vi.unstubAllGlobals())

describe("AskAgainButton", () => {
  it("sits in the answer's menu", async () => {
    stubCreate()
    const { askAgain } = render({ chatId: "c1" })
    expect(screen.queryByRole("button", { name: "Ask again" })).toBeNull()
    await askAgain()
  })

  it("sends the same question as a follow-up of the chat and appends it", async () => {
    const fetch = stubCreate()
    const { askAgain, onSent } = render({ chatId: "c1" })
    await askAgain()
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(must(onSent.mock.calls[0])[1]).toBe("same")
    const sent = (await must(fetch.mock.calls[0])[0].json()) as Record<
      string,
      unknown
    >
    expect(sent).toMatchObject({
      prompt: "which logs exist",
      kind: "ask",
      chat_id: "c1",
    })
  })

  it("hands focus on once the question is sent", async () => {
    stubCreate()
    const afterSent = vi.fn()
    const { askAgain, onSent } = render({ chatId: "c1", afterSent })
    await askAgain()
    await waitFor(() => expect(afterSent).toHaveBeenCalledOnce())
    expect(onSent).toHaveBeenCalledBefore(afterSent)
  })

  it("asks it again about the dashboard the chat is about", async () => {
    const fetch = stubCreate()
    const { askAgain, onSent } = render({
      subject: { kind: "dashboard", id: "d1" },
    })
    await askAgain()
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    const sent = (await must(fetch.mock.calls[0])[0].json()) as Record<
      string,
      unknown
    >
    expect(sent).toMatchObject({
      prompt: "which logs exist",
      kind: "ask",
      dashboard_id: "d1",
    })
  })

  it("stays off while another run goes on", async () => {
    const fetch = stubCreate()
    const { user } = render({ disabled: true })
    await user.click(
      await screen.findByRole("button", { name: "Answer actions" })
    )
    const item = await screen.findByRole("menuitem", { name: /^Ask again/ })
    expect(item).toHaveAttribute("aria-disabled", "true")
    await user.click(item)
    expect(fetch).not.toHaveBeenCalled()
  })
})

describe("useAskInChat", () => {
  it("starts an investigation in the chat over the window it is given", async () => {
    const fetch = stubCreate()
    const onSent = vi.fn()
    const { user } = renderWithProviders(<Investigator onSent={onSent} />, {
      route: { path: "/", url: "/" },
    })
    await user.click(await screen.findByRole("button", { name: "Investigate" }))
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    const sent = (await must(fetch.mock.calls[0])[0].json()) as Record<
      string,
      unknown
    >
    expect(sent).toMatchObject({
      prompt: "Investigate what started at 20:41",
      kind: "investigate",
      chat_id: "c1",
      from: "1764792000000",
      to: "1764795600000",
    })
  })
})
