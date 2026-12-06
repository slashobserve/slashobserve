import { screen, waitFor, within } from "@testing-library/react"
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
    ...overrides,
  })
}

const environment = {
  provider: "anthropic",
  host: null,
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
  return renderApp("/settings#models", {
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
    [{ models: " " }, { models: "List at least one model." }],
    [{ models: "a a" }, { models: "A model is listed twice." }],
    [{ kind: "openai" as const }, { apiKey: "Enter the provider's API key." }],
  ])("refuses %j", (patch, problems) => {
    expect(providerProblems({ ...valid, ...patch }, undefined)).toMatchObject(
      problems
    )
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
      await screen.findByRole("heading", { name: "Server provider" })
    ).toBeInTheDocument()
    expect(screen.getByText("SLASHOBSERVE_LLM_PROVIDER")).toBeInTheDocument()
    expect(screen.getByText("claude-sonnet-5-5")).toBeInTheDocument()
    expect(await screen.findByText("Local vLLM")).toBeInTheDocument()
    expect(screen.getByText("llama, qwen")).toBeInTheDocument()
    expect(screen.getByText("No key")).toBeInTheDocument()
  })

  it("explains an unconfigured server and blocks adding", async () => {
    modelsPage({
      "GET /model-providers": { environment: null, providers: [] },
    })
    expect(await screen.findByText(/Not configured/)).toBeInTheDocument()
    expect(
      screen.getByRole("button", { name: "Add provider" })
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
      await screen.findByRole("button", { name: "Add provider" })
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
      await screen.findByRole("button", { name: "Add provider" })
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
