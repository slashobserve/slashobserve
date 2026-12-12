import { createFileRoute, redirect } from "@tanstack/react-router"

import { runLink } from "@/lib/links"

export const Route = createFileRoute("/_authed/observe/$requestId")({
  beforeLoad: ({ params }) => {
    throw redirect({
      ...runLink(params.requestId),
      replace: true,
      statusCode: 301,
    })
  },
})
