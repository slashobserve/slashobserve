import {
  useId,
  useState,
  type ReactNode,
  type RefObject,
  type SubmitEvent,
} from "react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { isOneOf } from "@/lib/parse"

import {
  a2aFormProblems,
  a2aRoles,
  authKinds,
  secretLabel,
  writeModes,
  type A2AConnection,
  type A2AForm,
  type A2AFormProblems,
} from "./a2a"

type Props = {
  formId: string
  initial: A2AForm
  stored?: A2AConnection
  serverError: string | null
  firstInputRef?: RefObject<HTMLInputElement | null>
  onSubmit: (form: A2AForm) => void
  children?: ReactNode
}

const authValues = authKinds.map((k) => k.value)
const roleValues = a2aRoles.map((r) => r.value)
const writeModeValues = writeModes.map((m) => m.value)

function Field({
  id,
  label,
  error,
  hint,
  children,
}: {
  id: string
  label: string
  error?: string | undefined
  hint?: string | undefined
  children: ReactNode
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id} className="text-13 font-medium">
        {label}
      </Label>
      {children}
      {hint === undefined ? null : (
        <p className="text-xs text-muted-foreground">{hint}</p>
      )}
      {error === undefined ? null : (
        <p id={`${id}-error`} className="text-xs text-destructive">
          {error}
        </p>
      )}
    </div>
  )
}

function secretHint(form: A2AForm, stored?: A2AConnection) {
  if (stored?.secret_set === true && form.authKind === stored.auth_kind) {
    return "Leave it empty to keep the stored one. It is stored encrypted and never shown again."
  }
  return "It is stored encrypted and never shown again."
}

export function A2AFormFields({
  formId,
  initial,
  stored,
  serverError,
  firstInputRef,
  onSubmit,
  children,
}: Props) {
  const baseId = useId()
  const [form, setForm] = useState(initial)
  const [problems, setProblems] = useState<A2AFormProblems>({})
  const change = (patch: Partial<A2AForm>) =>
    setForm((current) => ({ ...current, ...patch }))

  function submit(event: SubmitEvent) {
    event.preventDefault()
    const found = a2aFormProblems(form, stored)
    setProblems(found)
    if (Object.keys(found).length === 0) onSubmit(form)
  }

  return (
    <form
      id={formId}
      noValidate
      onSubmit={submit}
      className="flex flex-col gap-4"
    >
      <Field
        id={`${baseId}-card`}
        label="Agent card URL"
        error={problems.cardUrl}
        hint="The card itself, or the agent's base URL, where the server reads /.well-known/agent-card.json."
      >
        <Input
          id={`${baseId}-card`}
          ref={firstInputRef}
          autoComplete="off"
          spellCheck={false}
          placeholder="https://agent.example.com"
          className="font-mono narrow:h-11"
          value={form.cardUrl}
          aria-invalid={problems.cardUrl !== undefined}
          onChange={(event) => change({ cardUrl: event.target.value })}
        />
      </Field>
      <Field id={`${baseId}-auth`} label="Sign-in">
        <Select
          items={authKinds}
          value={form.authKind}
          onValueChange={(pick) => {
            if (isOneOf(authValues, pick)) {
              change({ authKind: pick, secret: "", clientId: "" })
            }
          }}
        >
          <SelectTrigger id={`${baseId}-auth`} className="w-full narrow:h-11">
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false} align="start">
            {authKinds.map((kind) => (
              <SelectItem key={kind.value} value={kind.value}>
                {kind.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      {form.authKind === "oauth2_client_credentials" ? (
        <Field
          id={`${baseId}-client`}
          label="Client ID"
          error={problems.clientId}
          hint={
            stored?.auth_kind === form.authKind
              ? "Leave it empty to keep the stored one."
              : undefined
          }
        >
          <Input
            id={`${baseId}-client`}
            autoComplete="off"
            spellCheck={false}
            className="font-mono narrow:h-11"
            value={form.clientId}
            aria-invalid={problems.clientId !== undefined}
            onChange={(event) => change({ clientId: event.target.value })}
          />
        </Field>
      ) : null}
      {form.authKind === "" ? null : (
        <Field
          id={`${baseId}-secret`}
          label={secretLabel(form.authKind)}
          error={problems.secret}
          hint={secretHint(form, stored)}
        >
          <Input
            id={`${baseId}-secret`}
            type="password"
            autoComplete="off"
            spellCheck={false}
            className="font-mono narrow:h-11"
            value={form.secret}
            aria-invalid={problems.secret !== undefined}
            onChange={(event) => change({ secret: event.target.value })}
          />
        </Field>
      )}
      <Field
        id={`${baseId}-role`}
        label="Role in this workspace"
        hint="What the agent may do when it reads and writes through this server's tools."
      >
        <Select
          items={a2aRoles}
          value={form.role}
          onValueChange={(pick) => {
            if (isOneOf(roleValues, pick)) change({ role: pick })
          }}
        >
          <SelectTrigger id={`${baseId}-role`} className="w-full narrow:h-11">
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false} align="start">
            {a2aRoles.map((role) => (
              <SelectItem key={role.value} value={role.value}>
                {role.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <div className="flex flex-col gap-1.5">
        <p id={`${baseId}-changes`} className="text-13 font-medium">
          Its changes
        </p>
        <RadioGroup
          aria-labelledby={`${baseId}-changes`}
          value={form.writeMode}
          onValueChange={(value) => {
            if (isOneOf(writeModeValues, value)) change({ writeMode: value })
          }}
        >
          {writeModes.map((mode) => (
            <label
              key={mode.value}
              className="flex min-h-8 cursor-pointer items-center gap-2.5 text-13 narrow:min-h-11"
            >
              <RadioGroupItem value={mode.value} />
              {mode.label}
            </label>
          ))}
        </RadioGroup>
      </div>
      <label className="flex min-h-8 cursor-pointer items-center gap-2.5 text-13 narrow:min-h-11">
        <Checkbox
          checked={form.allowPrivate}
          onCheckedChange={(checked) => change({ allowPrivate: checked })}
        />
        Allow private network addresses
      </label>
      {children}
      {serverError === null ? null : (
        <Alert variant="destructive">
          <AlertDescription>{serverError}</AlertDescription>
        </Alert>
      )}
    </form>
  )
}
