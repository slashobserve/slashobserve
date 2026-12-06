export function WorkspaceMark({ name }: { name: string }) {
  const letter = Array.from(name.trim())[0] ?? "?"
  return (
    <span
      aria-hidden="true"
      className="grid size-5 flex-none place-items-center rounded-chip bg-workspace-mark text-[11px] leading-none font-semibold text-foreground"
    >
      {letter.toLocaleUpperCase()}
    </span>
  )
}
