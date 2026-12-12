import { createFileRoute } from "@tanstack/react-router"

export const Route = createFileRoute("/_authed/_shell/_chat/chats/$chatId/")({
  staticData: {
    crumbs: [{ label: "Chats", to: "/chats" }],
    pageTitle: true,
    phoneHeader: true,
  },
  component: () => null,
})
