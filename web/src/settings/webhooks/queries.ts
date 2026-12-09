import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { webhookKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { pageOffset, type PageSize } from "@/lib/paging"

export type Webhook = components["schemas"]["Webhook"]
export type WebhookDelivery = components["schemas"]["WebhookDelivery"]
export type CreateWebhookBody = components["schemas"]["CreateWebhookRequest"]
export type UpdateWebhookBody = components["schemas"]["UpdateWebhookRequest"]

const webhooksPollMs = 5000

export function webhooksQuery() {
  return queryOptions({
    queryKey: webhookKeys.list(),
    queryFn: ({ signal }) =>
      api
        .GET("/webhooks", { signal })
        .then(unwrap)
        .then((body) => body.webhooks),
    refetchInterval: webhooksPollMs,
  })
}

function deliveriesPageQuery(id: string, page: number, pageSize: PageSize) {
  return queryOptions({
    queryKey: webhookKeys.deliveriesPage(id, page, pageSize),
    queryFn: ({ signal }) =>
      api
        .GET("/webhooks/{id}/deliveries", {
          params: {
            path: { id },
            query: { limit: pageSize, offset: pageOffset(page, pageSize) },
          },
          signal,
        })
        .then(unwrap),
    refetchInterval: webhooksPollMs,
    placeholderData: (previous) => previous,
  })
}

export function useDeliveriesPage(
  id: string,
  page: number,
  pageSize: PageSize
) {
  return useQuery(deliveriesPageQuery(id, page, pageSize))
}

export function useCreateWebhook() {
  const queryClient = useQueryClient()
  return useMutation({
    gcTime: 0,
    mutationFn: (body: CreateWebhookBody) =>
      api.POST("/webhooks", { body }).then(unwrap),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: webhookKeys.list() }),
  })
}

export function useUpdateWebhook() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateWebhookBody }) =>
      api
        .PATCH("/webhooks/{id}", { params: { path: { id } }, body })
        .then(unwrap),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: webhookKeys.list() }),
  })
}

export function useRotateSecret() {
  const queryClient = useQueryClient()
  return useMutation({
    gcTime: 0,
    mutationFn: (id: string) =>
      api
        .POST("/webhooks/{id}/secret", { params: { path: { id } } })
        .then(unwrap),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: webhookKeys.list() }),
  })
}

export function useTestWebhook() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) =>
      api
        .POST("/webhooks/{id}/test", { params: { path: { id } } })
        .then(unwrap),
    onSettled: (_result, _error, id) =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: webhookKeys.deliveries(id) }),
        queryClient.invalidateQueries({ queryKey: webhookKeys.list() }),
      ]),
  })
}

export function useSkipWebhookEvent() {
  const queryClient = useQueryClient()
  return useMutation({
    gcTime: 0,
    mutationFn: (id: string) =>
      api
        .POST("/webhooks/{id}/skip", { params: { path: { id } } })
        .then(unwrap),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: webhookKeys.all }),
  })
}

export function useDeleteWebhook() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) =>
      api.DELETE("/webhooks/{id}", { params: { path: { id } } }).then(unwrap),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: webhookKeys.all }),
  })
}
