---
title: Sign-in with OIDC
description: Connect an OpenID Connect identity provider so people can sign in to the web app, and decide which email addresses can sign in.
---

People sign in to SlashObserve through an OpenID Connect (OIDC) identity provider such as Dex, Keycloak, Okta or Microsoft Entra ID.
This page helps the person who runs the server connect that provider and decide which email addresses can sign in.
SlashObserve has no local passwords.
A server with no identity provider has no browser sign-in and takes only service-account keys; see [Run with no browser sign-in](../operate/service-account-keys.md#run-with-no-browser-sign-in).

## Before you start

Before you connect an identity provider, make sure that you have the following:

- An OIDC identity provider where you can create a client.
- The address that people use to reach SlashObserve, set as `SLASHOBSERVE_PUBLIC_URL`, because the server builds the redirect URI from it.
- Access to the server's environment, and the right to restart the server.

## Connect an identity provider

1. In your provider, create a client for SlashObserve that uses the authorization code flow.
   Register the redirect URI `PUBLIC_URL/api/v1/auth/callback`, where `PUBLIC_URL` is the value of `SLASHOBSERVE_PUBLIC_URL`.
2. Set these variables on the server.
   Set all of the first three or none of them.

   ```text
   SLASHOBSERVE_OIDC_ISSUER_URL=https://idp.example.com
   SLASHOBSERVE_OIDC_CLIENT_ID=CLIENT_ID
   SLASHOBSERVE_OIDC_CLIENT_SECRET=CLIENT_SECRET
   SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS=example.com
   ```

   Replace `CLIENT_ID` and `CLIENT_SECRET` with the values from your provider.

   `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS` is required whenever sign-in is on, so a deployment is never open by accident.
   [Decide who can sign in](#decide-who-can-sign-in) explains the values of that variable.
3. Start the server.
   The log has `oidc login configured` with the issuer.
4. Open the web app and select **Sign in**.
   Your provider asks you to authenticate, and then returns you to SlashObserve, signed in.

The first person to sign in becomes an Admin unless a role setting decides otherwise; see [Roles](../teams/roles.md#how-a-role-is-decided).

## Decide who can sign in

Set `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS` to one of these two values:

- A comma-separated list of domains, such as `example.com,example.org`.
  A person can sign in when the provider says that their email is verified and the email's domain is in the list.
  The match is exact, so `example.com` doesn't admit `sub.example.com`.
- `*`, which allows every account that the provider authenticates and that has an email address, verified or not.
  The server logs the warning `all identity-provider accounts may sign in` at startup.
  Use `*` only when the provider is itself the access control, for example a private tenant.
  You can't combine `*` with domains.

The server returns a refused person to the sign-in page with "This account is not allowed to sign in."
The log has `sign-in refused` with the `reason`, never the address.
For `domain_not_allowed` and `email_unverified`, the log also has the email's domain.
The reasons are `domain_not_allowed`, `email_unverified`, `email_too_long`, and `email_invalid`.
The server refuses a provider that sends no email address at all, whatever the setting.
That case shows "Sign-in failed. Try again." and logs `sign-in failed` with `error_code` `email_missing`.

An [invite](../teams/people.md#invite-people) doesn't change these rules.
You can't invite an email outside the list, and an invited role applies only to a first sign-in with a verified email.
An Admin can also [deactivate](../teams/people.md#deactivate-a-person) a person.
The server then refuses that person's next sign-in with "This account was deactivated by an Admin. Ask an Admin to reactivate it."

## Sign in when the server and browsers reach the provider differently

If the server reaches the provider at another address than browsers do, for example, by a Docker service name, set `SLASHOBSERVE_OIDC_INTERNAL_URL` to that origin.
Only the server's own calls to the provider use that origin.
The issuer and the browser redirects keep the public address.
The demo stack does this: browsers use `http://localhost:55556/dex` and the server uses `http://dex:5556`.

## Check why sign-in fails

The server fetches `ISSUER_URL/.well-known/openid-configuration` on the first sign-in attempt, not at startup.
Here, `ISSUER_URL` is the value of `SLASHOBSERVE_OIDC_ISSUER_URL`.
A provider that is down when the server boots doesn't stop the server.
While discovery fails, the sign-in page shows "The identity provider is unavailable. Try again shortly." and the log has `oidc discovery failed` with `error_code` `oidc_unavailable`.
Calls to the provider time out after 10 seconds.

Set `SLASHOBSERVE_OIDC_ISSUER_URL` to the issuer exactly as the provider reports it in its discovery document, because the server compares the two values exactly.

## Reference

### Settings

The server reads these variables:

| Variable | Default | Notes |
| --- | --- | --- |
| `SLASHOBSERVE_OIDC_ISSUER_URL` | none | Absolute `http` or `https` URL. |
| `SLASHOBSERVE_OIDC_CLIENT_ID` | none | Set with the issuer and the secret, or not at all. |
| `SLASHOBSERVE_OIDC_CLIENT_SECRET` | none | Set with the issuer and the client ID, or not at all. |
| `SLASHOBSERVE_OIDC_INTERNAL_URL` | none | Origin the server uses for its own calls. |
| `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS` | none | Required with sign-in. Domains or `*`. |
| `SLASHOBSERVE_AUTH_PROVIDER_NAME` | none | Up to 64 characters. |
| `SLASHOBSERVE_SESSION_TTL` | `168h` | From 5 minutes to 720 hours. |
| `SLASHOBSERVE_CLI_SESSION_TTL` | `12h` | From 5 minutes to `SLASHOBSERVE_SESSION_TTL`. |
| `SLASHOBSERVE_OIDC_GROUP_ROLES` | none | Maps groups to roles, and with several workspaces to a role in one workspace; see [Roles](../teams/roles.md#map-oidc-groups-to-roles). |

With none of the issuer, client ID and client secret set, the server refuses to start if `SLASHOBSERVE_OIDC_INTERNAL_URL`, `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS`, `SLASHOBSERVE_ADMIN_EMAILS`, `SLASHOBSERVE_OIDC_GROUP_ROLES`, or `SLASHOBSERVE_AUTH_PROVIDER_NAME` is set, because only browser sign-in reads them.
The server also refuses to start when you set only some of the three.

### What the server asks the provider for

The server uses the authorization code flow with PKCE (S256) and a nonce.
It asks for the `openid`, `email`, and `profile` scopes.
It also asks for `groups` when the provider lists it in `scopes_supported`, so that `SLASHOBSERVE_OIDC_GROUP_ROLES` can map groups to roles.
With `SLASHOBSERVE_WORKSPACES=multi`, one sign-in serves every workspace the person belongs to, and the groups it reports decide their role in each workspace a mapping names.

### Details of the email rules

Under a domain list, the provider must report the email as verified.
Under `*`, an unverified email can sign in, but it never makes a person an Admin through `SLASHOBSERVE_ADMIN_EMAILS`.
Such a sign-in logs the warning `admin email signed in unverified` with the person's user id.
With a provider that doesn't send `email_verified`, give Admin through a group instead; see [Roles](../teams/roles.md#how-a-role-is-decided).

### Users and sessions

Users are identified by the provider's issuer and subject, and are created on first sign-in.
A session lasts `SLASHOBSERVE_SESSION_TTL` from sign-in.
A person token from `observe login --browser` lasts `SLASHOBSERVE_CLI_SESSION_TTL`, 12 hours by default and never longer than a session, and is not renewed; see [CLI](../use/cli.md).
Set `SLASHOBSERVE_AUTH_PROVIDER_NAME` to the name people know the provider by.
The web app shows it in the account menu, on the People page and in the access dialogs.
**Settings** has a **Sign-in** card that shows the provider name, the identity provider, the allowed email domains and the session length, read-only.

## See also

- [Roles](../teams/roles.md) for how a person's role is decided, including the group mapping.
- [People](../teams/people.md) to invite, deactivate and remove people.
- [Configuration](../reference/configuration.md) for every server setting.
- [Security model](../operate/security-model.md) for how sessions and sign-in are protected.
