import * as z from "zod/mini"

export function validItems<T>(item: z.ZodMiniType<T>) {
  return z.pipe(
    z.array(z.unknown()),
    z.transform((items) =>
      items.flatMap((value) => {
        const result = z.safeParse(item, value)
        return result.success ? [result.data] : []
      })
    )
  )
}
