import { createFileRoute, Link } from "@tanstack/react-router"

import { RoleGate } from "@/components/role-gate"
import { PageHeader } from "@/components/page-header"
import { buttonVariants } from "@/components/ui/button"
import { useDocumentTitle } from "@/lib/document-title"
import { pagingOf, validatePagingSearch } from "@/lib/paging"
import { cn } from "@/lib/utils"
import { InviteButton } from "@/people/invite-dialog"
import { InvitesTable } from "@/people/invites-table"
import { PeopleTable } from "@/people/people-table"
import { RoleLegend } from "@/people/role-legend"
import { SignInBanner } from "@/people/sign-in-banner"
import { TeamsCard } from "@/people/teams-card"

export const Route = createFileRoute("/_authed/_shell/people")({
  staticData: { crumbs: [{ label: "People" }] },
  validateSearch: validatePagingSearch,
  component: PeoplePage,
})

function PeoplePage() {
  useDocumentTitle("People - SlashObserve")
  const { page, pageSize } = pagingOf(Route.useSearch())
  return (
    <RoleGate min="admin">
      <PageHeader
        title="People"
        about="Your identity provider still decides who can sign in. An invite only sets the role for a first sign-in."
        actions={<InviteButton />}
      />
      <div className="mb-4">
        <SignInBanner
          action={
            <Link
              to="/settings"
              hash="sign-in"
              className={cn(
                buttonVariants({ variant: "outline" }),
                "font-normal"
              )}
            >
              Sign-in settings
            </Link>
          }
        />
      </div>
      <InvitesTable />
      <RoleLegend />
      <PeopleTable page={page} pageSize={pageSize} />
      <TeamsCard />
    </RoleGate>
  )
}
