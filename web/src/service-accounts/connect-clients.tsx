import { useQuery } from "@tanstack/react-query"

import { loadProblemText } from "@/api/errors"
import { instanceQuery } from "@/api/instance"
import { LoadProblem } from "@/components/load-problem"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"

import { CodeSnippet } from "./code-snippet"
import { claudeSnippet, cliSnippet, openCodeSnippet } from "./snippets"

export function ConnectClients({ open }: { open: boolean }) {
  const query = useQuery(instanceQuery())

  return (
    <details open={open} className="mb-4 rounded-card border">
      <summary className="cursor-pointer px-4 py-3">
        <span className="text-sm font-semibold">Connect a client</span>
        <span className="ml-2.5 text-xs text-muted-foreground">
          Put the key in OBSERVE_TOKEN, then use the snippet for Claude Code,
          OpenCode or the observe CLI. The key itself never goes in a file.
        </span>
      </summary>
      <div className="px-4 pb-4">
        {query.isPending ? (
          <Skeleton className="h-24 w-full" />
        ) : query.data === undefined ? (
          <LoadProblem
            title="Could not load the server address"
            detail={loadProblemText(query.error)}
            retrying={query.isFetching}
            onRetry={() => void query.refetch()}
          />
        ) : (
          <Tabs defaultValue="claude">
            <TabsList
              variant="line"
              activateOnFocus
              aria-label="Client"
              className="mb-3 w-full border-b"
            >
              <TabsTrigger value="claude">Claude Code</TabsTrigger>
              <TabsTrigger value="opencode">OpenCode</TabsTrigger>
              <TabsTrigger value="cli">observe CLI</TabsTrigger>
            </TabsList>
            <TabsContent value="claude">
              <CodeSnippet
                code={claudeSnippet(query.data.mcp_url)}
                label="Claude Code setup"
              />
            </TabsContent>
            <TabsContent value="opencode">
              <CodeSnippet
                code={openCodeSnippet(query.data.mcp_url)}
                label="OpenCode configuration"
              />
            </TabsContent>
            <TabsContent value="cli">
              <CodeSnippet
                code={cliSnippet(query.data.public_url)}
                label="observe CLI commands"
              />
            </TabsContent>
          </Tabs>
        )}
      </div>
    </details>
  )
}
