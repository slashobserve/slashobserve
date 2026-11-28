type ApiSchemas = typeof import("./schema.zod.gen")

let loading: Promise<ApiSchemas> | undefined

export function loadApiSchemas(): Promise<ApiSchemas> {
  loading ??= import("./schema.zod.gen")
  return loading
}
