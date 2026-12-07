# Public links

The one writer of `public_links`, `EffectiveSelections` and the stored RCA view, which never touches the live observation.

- Only `public.Handler` and `proxyhttp.PublicData` register on `/api/v1/public` (no session, `Cache-Control: no-store`, the path token as the only credential).
  A middleware (`public.Handler.InLinkWorkspace`, passed as `server.Options.PublicWorkspace`) first puts the link's workspace on the request, found by the token's hash in each workspace the server serves, or only in the named one under a base.
- Creating, listing and revoking a link needs Manage on the folder and `public.Service` decides: a personal folder answers 409 `personal_folder`, a version reading `${__user.*}` 422 `user_scoped`.
