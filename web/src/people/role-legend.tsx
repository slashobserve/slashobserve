import { roleDescriptions, roleLabels, roles } from "@/lib/roles"

export function RoleLegend() {
  return (
    <dl
      aria-label="Roles"
      className="mb-4 grid grid-cols-4 gap-4 rounded-card border px-3.5 py-3 text-13 narrow:grid-cols-2"
    >
      {roles.map((role) => (
        <div key={role} className="min-w-0">
          <dt className="font-medium">{roleLabels[role]}</dt>
          <dd className="text-xs text-muted-foreground">
            {roleDescriptions[role]}
          </dd>
        </div>
      ))}
    </dl>
  )
}
