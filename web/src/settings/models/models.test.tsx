import { screen, waitFor, within } from "@testing-library/react"
import { toast } from "sonner"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { problem, renderApp, type Routes } from "@/test/web-app"

import {
  createBody,
  emptyInput,
  inputOf,
  modelList,
  providerProblemText,
  providerProblems,
  updateBody,
  type ProviderInput,
} from "./provider-problems"
import { ApiError } from "@/api/errors"

type Provider = ReturnType<typeof componentSchemas.ModelProvider.parse>

function provider(overrides: Partial<Provider> = {}) {
  return fixture(componentSchemas.ModelProvider, {
    id: "00000000-0000-4000-8000-0000000000a1",
    uid: "prov-k3f9a2x7",
    kind: "openai_compatible",
    label: "Local vLLM",
    base_url: "http://vllm.internal:8000/v1",
    key_set: false,
    models: ["llama", "qwen"],
    default_effort: null,
    provisioned: false,
    model_list: noList,
    ...overrides,
  })
}

const noList = { models: [], hidden: [], fetched_at: null, error: null }

const environment = {
  provider: "anthropic",
  host: null,
  typed_models: ["claude-sonnet-5-5"],
  model_list: noList,
  models: [
    fixture(componentSchemas.ModelEntry, {
      id: "anthropic/claude-sonnet-5-5",
      provider: "anthropic",
      environment: true,
      model: "claude-sonnet-5-5",
      label: "claude-sonnet-5-5",
    }),
  ],
}

function modelsPage(routes: Routes = {}) {
  return renderApp("/settings#agents-and-models", {
    routes: {
      "GET /model-providers": { environment, providers: [provider()] },
      ...routes,
    },
  })
}

const valid: ProviderInput = {
  ...emptyInput,
  label: " Local vLLM ",
  baseURL: " http://vllm.internal:8000/v1 ",
  models: "llama\nqwen, llama-2",
}

describe("provider problems", () => {
  it("accepts a complete provider and splits the model list", () => {
    expect(providerProblems(valid, undefined)).toEqual({})
    expect(modelList("a b,c\n\nd")).toEqual(["a", "b", "c", "d"])
    expect(createBody({ ...valid, defaultEffort: "low" })).toEqual({
      kind: "openai_compatible",
      label: "Local vLLM",
      base_url: "http://vllm.internal:8000/v1",
      models: ["llama", "qwen", "llama-2"],
      default_effort: "low",
    })
  })

  it.each([
    [{ label: " " }, { label: "Enter a name." }],
    [
      { label: "x".repeat(61) },
      { label: "The name can be at most 60 characters." },
    ],
    [
      { baseURL: "" },
      { baseURL: "Enter the address the provider is called at." },
    ],
    [
      { baseURL: "ftp://x.example.com" },
      { baseURL: "The URL must start with http:// or https://." },
    ],
    [
      { models: Array.from({ length: 51 }, (_, i) => `m${i}`).join("\n") },
      { models: "List at most 50 models." },
    ],
    [{ models: "a a" }, { models: "A model is listed twice." }],
    [{ kind: "openai" as const }, { apiKey: "Enter the provider's API key." }],
  ])("refuses %j", (patch, problems) => {
    expect(providerProblems({ ...valid, ...patch }, undefined)).toMatchObject(
      problems
    )
  })

  it("needs no typed model, because the provider's own list is fetched", () => {
    expect(providerProblems({ ...valid, models: "" }, undefined)).toEqual({})
  })

  it("keeps a stored key unless a new one is entered or it is cleared", () => {
    const stored = provider({
      kind: "anthropic",
      key_set: true,
      base_url: null,
    })
    const input = inputOf(stored)
    expect(providerProblems(input, stored)).toEqual({})
    expect(updateBody(input, stored)).toEqual({})
    expect(updateBody({ ...input, apiKey: " sk-new " }, stored)).toEqual({
      api_key: "sk-new",
    })
    expect(updateBody({ ...input, clearKey: true }, stored)).toEqual({
      api_key: "",
    })
  })

  it("sends only what changed", () => {
    const stored = provider()
    expect(
      updateBody(
        {
          ...inputOf(stored),
          label: "Renamed",
          models: "llama",
          defaultEffort: "high",
        },
        stored
      )
    ).toEqual({ label: "Renamed", models: ["llama"], default_effort: "high" })
  })

  it.each([
    [
      "secret_key_missing",
      "Set SLASHOBSERVE_SECRET_KEY on the server and restart.",
    ],
    ["label_taken", "Another provider already has that name."],
    [
      "too_many_model_providers",
      "At most 20 providers can be added. Remove one first.",
    ],
  ])("words %s", (code, text) => {
    expect(providerProblemText(new ApiError(409, code, "x"))).toBe(text)
  })
})

describe("Models settings", () => {
  it("shows the server's provider read only, then the added providers", async () => {
    modelsPage()
    expect(
      await screen.findByRole("heading", { name: "Model providers" })
    ).toBeInTheDocument()
    expect(
      await screen.findByText("SLASHOBSERVE_LLM_PROVIDER")
    ).toBeInTheDocument()
    expect(screen.getByText("claude-sonnet-5-5")).toBeInTheDocument()
    expect(await screen.findByText("Local vLLM")).toBeInTheDocument()
    expect(screen.getByText("llama, qwen")).toBeInTheDocument()
    expect(screen.getByText("No key")).toBeInTheDocument()
  })

  it("marks an unconfigured server and blocks adding", async () => {
    modelsPage({
      "GET /model-providers": { environment: null, providers: [] },
    })
    expect(await screen.findByText("Not configured")).toBeInTheDocument()
    expect(screen.getByText("SLASHOBSERVE_LLM_PROVIDER")).toBeInTheDocument()
    expect(screen.queryByText(/No providers added/)).toBeNull()
    expect(
      screen.getByRole("button", { name: "Add a provider" })
    ).toHaveAttribute("aria-disabled", "true")
  })

  it("marks a provider from the file and leaves it unchangeable", async () => {
    modelsPage({
      "GET /model-providers": {
        environment,
        providers: [provider({ provisioned: true, key_set: true })],
      },
    })
    expect(
      await screen.findByText("Set by the model providers file")
    ).toBeInTheDocument()
    expect(
      screen.getByRole("button", { name: "Edit Local vLLM" })
    ).toBeDisabled()
    expect(
      screen.getByRole("button", { name: "Remove Local vLLM" })
    ).toBeDisabled()
  })

  it("adds a provider with a write-only key", async () => {
    const { user, calls } = modelsPage({
      "POST /model-providers": provider({
        id: "00000000-0000-4000-8000-0000000000a2",
        label: "OpenAI",
        kind: "openai",
        key_set: true,
      }),
    })
    await user.click(
      await screen.findByRole("button", { name: "Add a provider" })
    )
    const panel = await screen.findByRole("complementary", {
      name: "Add a provider",
    })
    await user.click(
      within(panel).getByRole("button", { name: "Add provider" })
    )
    expect(within(panel).getByText("Enter a name.")).toBeInTheDocument()
    await user.type(within(panel).getByLabelText("Name"), "OpenAI")
    await user.type(
      within(panel).getByLabelText("Base URL"),
      "http://gw.example.com"
    )
    await user.type(within(panel).getByLabelText("API key"), "sk-secret")
    await user.type(within(panel).getByLabelText("Models"), "gpt-5")
    await user.click(
      within(panel).getByRole("button", { name: "Add provider" })
    )
    expect(await screen.findByText("Added OpenAI")).toBeInTheDocument()
    expect(calls("POST", "/model-providers")[0]?.body).toEqual({
      kind: "openai_compatible",
      label: "OpenAI",
      base_url: "http://gw.example.com",
      api_key: "sk-secret",
      models: ["gpt-5"],
    })
    await waitFor(() => {
      expect(
        screen.queryByRole("complementary", { name: "Add a provider" })
      ).not.toBeInTheDocument()
    })
  })

  it("shows the server's reason when adding is refused", async () => {
    const { user } = modelsPage({
      "POST /model-providers": problem(
        403,
        "outbound_domain_not_allowed",
        "vllm.internal is not on the outbound allowlist."
      ),
    })
    await user.click(
      await screen.findByRole("button", { name: "Add a provider" })
    )
    const panel = await screen.findByRole("complementary", {
      name: "Add a provider",
    })
    await user.type(within(panel).getByLabelText("Name"), "x")
    await user.type(
      within(panel).getByLabelText("Base URL"),
      "http://vllm.internal"
    )
    await user.type(within(panel).getByLabelText("Models"), "m")
    await user.click(
      within(panel).getByRole("button", { name: "Add provider" })
    )
    expect(
      await within(panel).findByText(/is not on the outbound allowlist/)
    ).toBeInTheDocument()
  })

  it("edits only what changed and never shows the key", async () => {
    const { user, calls } = modelsPage({
      "PATCH /model-providers/00000000-0000-4000-8000-0000000000a1": provider({
        label: "Renamed",
      }),
    })
    await user.click(
      await screen.findByRole("button", { name: "Edit Local vLLM" })
    )
    const panel = await screen.findByRole("complementary", {
      name: "Edit Local vLLM",
    })
    expect(within(panel).getByLabelText("API key")).toHaveValue("")
    const name = within(panel).getByLabelText("Name")
    await user.clear(name)
    await user.type(name, "Renamed")
    await user.click(
      within(panel).getByRole("button", { name: "Save provider" })
    )
    expect(await screen.findByText("Saved Renamed")).toBeInTheDocument()
    expect(
      calls("PATCH", "/model-providers/00000000-0000-4000-8000-0000000000a1")[0]
        ?.body
    ).toEqual({ label: "Renamed" })
  })

  it("names the effort an Anthropic provider applies when none is set", async () => {
    const { user } = modelsPage({
      "GET /model-providers": {
        environment,
        providers: [
          provider({ kind: "anthropic", label: "Claude", base_url: null }),
          provider({
            id: "00000000-0000-4000-8000-0000000000a2",
            uid: "prov-m2m2m2m2",
          }),
        ],
      },
    })
    await user.click(await screen.findByRole("button", { name: "Edit Claude" }))
    const panel = await screen.findByRole("complementary", {
      name: "Edit Claude",
    })
    expect(
      within(panel).getByRole("combobox", { name: "Default effort" })
    ).toHaveTextContent("Medium (default)")
  })

  it("removes a provider after confirming and keeps the dialog open when it is in use", async () => {
    const { user, calls } = modelsPage({
      "DELETE /model-providers/00000000-0000-4000-8000-0000000000a1": problem(
        409,
        "provider_in_use",
        "A saved agent names llama."
      ),
    })
    await user.click(
      await screen.findByRole("button", { name: "Remove Local vLLM" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove Local vLLM?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Remove provider" })
    )
    expect(
      await within(dialog).findByText("A saved agent names llama.")
    ).toBeInTheDocument()
    expect(
      calls("DELETE", "/model-providers/00000000-0000-4000-8000-0000000000a1")
    ).toHaveLength(1)
  })
})

describe("Fetched model lists", () => {
  const fetchedAt = "2026-12-06T10:00:00Z"
  const fetched = {
    models: [
      { id: "claude-sonnet-5-5", label: "Claude Sonnet 5.5", hidden: false },
      { id: "claude-opus-5-5", label: "Claude Opus 5.5", hidden: true },
      { id: "claude-new", label: "claude-new", hidden: false },
    ],
    hidden: ["claude-opus-5-5"],
    fetched_at: fetchedAt,
    error: null,
  }
  const listed = {
    environment: { ...environment, model_list: fetched },
    providers: [
      provider({
        model_list: { ...fetched, models: [fetched.models[2]!], hidden: [] },
      }),
    ],
  }

  it("shows what was fetched and always offers the typed models", async () => {
    modelsPage({ "GET /model-providers": listed })
    const server = within(
      await screen.findByRole("region", { name: "Model providers" })
    )
    expect(await server.findByText("Claude Opus 5.5")).toBeInTheDocument()
    expect(server.getByText(/3 models\s+fetched/)).toBeInTheDocument()
    expect(server.getByText(/1 hidden/)).toBeInTheDocument()
    expect(
      server.getByRole("checkbox", { name: /Claude Opus 5.5/ })
    ).not.toBeChecked()
    expect(
      server.getAllByRole("checkbox", { name: /claude-new/ })[0]
    ).toBeChecked()
    const typed = server.getByRole("checkbox", { name: /Claude Sonnet 5.5/ })
    expect(typed).toBeChecked()
    expect(typed).toHaveAttribute("aria-disabled", "true")
    expect(screen.getAllByText("Always offered")).toHaveLength(1)
  })

  it("hides and shows a fetched model of the server's provider", async () => {
    const { user, calls } = modelsPage({
      "GET /model-providers": listed,
      "PUT /model-providers/environment/hidden-models": listed,
    })
    const server = within(
      await screen.findByRole("region", { name: "Model providers" })
    )
    await user.click(
      (await server.findAllByRole("checkbox", { name: /claude-new/ }))[0]!
    )
    await waitFor(() => {
      expect(
        calls("PUT", "/model-providers/environment/hidden-models")[0]?.body
      ).toEqual({ models: ["claude-opus-5-5", "claude-new"] })
    })
    await user.click(server.getByRole("checkbox", { name: /Claude Opus 5.5/ }))
    await waitFor(() => {
      expect(
        calls("PUT", "/model-providers/environment/hidden-models")[1]?.body
      ).toEqual({ models: [] })
    })
  })

  it("keeps the hidden ids the current list no longer has", async () => {
    const stale = {
      ...listed,
      environment: {
        ...environment,
        model_list: {
          ...fetched,
          hidden: ["claude-opus-5-5", "retired-model"],
        },
      },
    }
    const { user, calls } = modelsPage({
      "GET /model-providers": stale,
      "PUT /model-providers/environment/hidden-models": stale,
    })
    const server = within(
      await screen.findByRole("region", { name: "Model providers" })
    )
    expect(await server.findByText(/1 hidden/)).toBeInTheDocument()
    await user.click(
      (await server.findAllByRole("checkbox", { name: /claude-new/ }))[0]!
    )
    await waitFor(() => {
      expect(
        calls("PUT", "/model-providers/environment/hidden-models")[0]?.body
      ).toEqual({ models: ["claude-opus-5-5", "retired-model", "claude-new"] })
    })
    await user.click(server.getByRole("checkbox", { name: /Claude Opus 5.5/ }))
    await waitFor(() => {
      expect(
        calls("PUT", "/model-providers/environment/hidden-models")[1]?.body
      ).toEqual({ models: ["retired-model"] })
    })
  })

  it("hides a fetched model of an added provider and shows the refusal", async () => {
    const id = "00000000-0000-4000-8000-0000000000a1"
    const { user, calls } = modelsPage({
      "GET /model-providers": listed,
      [`PUT /model-providers/${id}/hidden-models`]: problem(
        409,
        "provider_in_use",
        "A saved agent names claude-new."
      ),
    })
    const rows = await screen.findAllByRole("checkbox", { name: /claude-new/ })
    await user.click(rows[1]!)
    expect(
      await screen.findByText("A saved agent names claude-new.")
    ).toBeInTheDocument()
    expect(
      calls("PUT", `/model-providers/${id}/hidden-models`)[0]?.body
    ).toEqual({ models: ["claude-new"] })
  })

  it("says why the last fetch failed and that the earlier list is kept", async () => {
    modelsPage({
      "GET /model-providers": {
        environment,
        providers: [
          provider({
            model_list: {
              ...fetched,
              error: {
                code: "unauthorized",
                message: "the provider refused the key",
              },
            },
          }),
        ],
      },
    })
    expect(
      await screen.findByText(
        "The last fetch failed: the provider refused the key. The earlier list is kept."
      )
    ).toBeInTheDocument()
    expect(screen.getByText("No model list fetched yet.")).toBeInTheDocument()
  })

  it("refreshes every list and says when the agent is not running", async () => {
    const { user, calls } = modelsPage({
      "GET /model-providers": listed,
      "POST /model-providers/refresh": Response.json(listed),
    })
    await user.click(
      await screen.findByRole("button", { name: "Refresh models" })
    )
    expect(await screen.findByText("Model lists refreshed")).toBeInTheDocument()
    expect(calls("POST", "/model-providers/refresh")).toHaveLength(1)
  })

  it("counts the lists that failed to refresh", async () => {
    const failed = {
      ...fetched,
      error: {
        code: "unreachable" as const,
        message: "the provider did not answer",
      },
    }
    toast.dismiss()
    const { user } = modelsPage({
      "GET /model-providers": listed,
      "POST /model-providers/refresh": Response.json({
        environment: { ...environment, model_list: failed },
        providers: [
          provider({ model_list: failed }),
          provider({
            id: "00000000-0000-4000-8000-0000000000a2",
            uid: "prov-b2",
          }),
        ],
      }),
    })
    await user.click(
      await screen.findByRole("button", { name: "Refresh models" })
    )
    expect(
      await screen.findByText("2 of 3 model lists could not be refreshed")
    ).toBeInTheDocument()
    expect(screen.queryByText("Model lists refreshed")).not.toBeInTheDocument()
  })

  it("shows the server's reason when a refresh is refused", async () => {
    const { user } = modelsPage({
      "POST /model-providers/refresh": problem(
        503,
        "agent_unavailable",
        "the built-in agent is not running, so models cannot be listed"
      ),
    })
    await user.click(
      await screen.findByRole("button", { name: "Refresh models" })
    )
    expect(
      await screen.findByText(/the built-in agent is not running/)
    ).toBeInTheDocument()
  })

  it("blocks refreshing while the server has no provider", async () => {
    modelsPage({
      "GET /model-providers": { environment: null, providers: [] },
    })
    expect(
      await screen.findByRole("button", { name: "Refresh models" })
    ).toHaveAttribute("aria-disabled", "true")
  })
})
