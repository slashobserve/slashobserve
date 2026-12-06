import { Outlet, createFileRoute, redirect } from "@tanstack/react-router"

import { markHomeChecked } from "@/home/home-dashboard"
import { getSession } from "@/lib/auth"
import { OutsideWorkspace } from "@/shell/outside-workspace"
import { SkipLink } from "@/shell/skip-link"

function AuthedLayout() {
  return (
    <>
      <SkipLink />
      <Outlet />
    </>
  )
}

export const Route = createFileRoute("/_authed")({
  beforeLoad: async ({ location }) => {
    const session = await getSession()
    if (!session.authenticated) {
      throw redirect({
        to: "/login",
        search: { return_to: location.publicHref },
      })
    }
    if (session.principal === null) throw new OutsideWorkspace()
    if (location.pathname !== "/") markHomeChecked()
    return { principal: session.principal }
  },
  component: AuthedLayout,
})
