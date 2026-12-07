---
title: Run on Kubernetes
description: Install the server with the Helm chart, on an external Postgres, with every secret taken from a Secret you create.
---

This page helps an operator install the server on a Kubernetes cluster with the Helm chart in `deploy/helm/slashobserve`, and then configure, upgrade, and roll it back.
The chart runs the server as one Deployment with a Service, and it provisions the [internals dashboard](observe-slashobserve.md) by default.
It ships no Postgres and creates no Secret: you bring the database and the credentials, and the chart only references them.

## Before you start

Make sure you have:

- A Postgres database the cluster can reach, and its connection string.
  See [Upgrades and backups](upgrades-and-backups.md) for backing it up.
- Helm 3 or later and `kubectl` pointed at the cluster.
  The chart is an `apiVersion: v2` chart, and its checks run on Helm 4.
- A checkout of the release tag you run.
- For browser sign-in, an OIDC client at your identity provider with the redirect URI `PUBLIC_URL/api/v1/auth/callback`, where `PUBLIC_URL` is the `publicURL` value you set below; see [Sign-in with OIDC](../connect/oidc.md).
- A server that only tools use needs no OIDC client; see [Run with no browser sign-in](#run-with-no-browser-sign-in).
  The chart refuses an install that has neither sign-in nor a service-accounts Secret.
- A Prometheus that scrapes the pod, and a datasource with uid `prom` that reads from it, if you want the internals dashboard to show data.

## Install the chart

1. Write each secret value to a file, so it stays out of your shell history, and then create the Secrets in the release namespace:

   ```sh
   kubectl create namespace slashobserve
   kubectl -n slashobserve create secret generic slashobserve-database --from-file=url=./database-url
   kubectl -n slashobserve create secret generic slashobserve-oidc --from-file=client-secret=./oidc-client-secret
   kubectl -n slashobserve create secret generic slashobserve-secret-key --from-file=secret-key=./secret-key
   kubectl -n slashobserve create secret generic slashobserve-llm --from-file=api-key=./llm-api-key
   ```

   Delete the files afterward.
   [The Secrets](#the-secrets) lists what each Secret holds.

2. Write a values file.
   This example uses browser sign-in:

   ```yaml
   publicURL: https://slashobserve.example.com
   database:
     existingSecret: slashobserve-database
   oidc:
     issuerURL: https://idp.example.com
     clientID: slashobserve
     existingSecret: slashobserve-oidc
   auth:
     allowedEmailDomains: [example.com]
     adminEmails: [you@example.com]
   secretKey:
     existingSecret: slashobserve-secret-key
   datasources:
     datasources:
       - uid: prom
         type: prometheus
         name: Prometheus
         prometheus:
           url: http://prometheus.monitoring:9090
   ```

3. From a checkout of the release tag you run, install the chart:

   ```sh
   helm install slashobserve deploy/helm/slashobserve --namespace slashobserve -f values.yaml --wait
   ```

4. Check readiness.
   The chart's notes print the following commands, which port-forward the Service and request `/readyz`:

   ```sh
   kubectl -n slashobserve port-forward svc/slashobserve 8080:8080
   curl http://127.0.0.1:8080/readyz
   ```

   Once Postgres answers and every migration has run, the response starts with `{"status":"ok","checks":{"database":"ok","migrations":"ok"}`.

`values.schema.json` in the chart describes every value.
The install fails before it reaches the cluster when a required value is missing, or when the OIDC values are incomplete.
The values `image`, `publicURL`, and `database` are required.
`publicURL` must be `http` or `https` with a host and no path, and `database` needs `existingSecret` and `urlKey`.

## Set the image

The image defaults to `ghcr.io/slashobserve/slashobserve` at the chart's `appVersion`.
To run another tag, set `image.tag`.
To pin the digest too, set `image.digest`.

## Turn on the agent

To enable the built-in agent, set these values:

- `llm.provider`
- `llm.model`, when the provider needs one
- `llm.models`, the other models that people can pick for a run, if any
- `llm.apiKey.existingSecret`
- `llm.effort`, if you want a different effort level

For the values to use, see [LLM providers](../connect/llm-providers.md).
The chart mounts the key as a file for `SLASHOBSERVE_LLM_API_KEY_FILE`.
The server starts `slashobserve-harness` from the image whenever `llm.provider` is set.
That process makes the model calls from the pod, so the pod needs a network path to the provider.

## Set any other server setting

The chart sets the environment variables of the [configuration reference](../reference/configuration.md) from its values.
To add any other `SLASHOBSERVE_*` setting, put it under `env`, in Kubernetes `EnvVar` form.
For example, `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS` has no chart value, so set it under `env` with the number quoted, because `value` is a string.
The setting takes a whole number from 6 to 60.
When the setting is unset, the server picks a value by task type, from `12` to `30`.

```yaml
env:
  - name: SLASHOBSERVE_AGENT_INVESTIGATION_CALLS
    value: "24"
```

Each `env` name must start with `SLASHOBSERVE_`.

## Record the real client address

Set `trustedProxies` to the narrowest addresses or ranges that your Ingress controller connects from, not the pod network.
The audit trail then records the real client address; see [Put TLS in front](production.md#put-tls-in-front).
The following example trusts one range:

```yaml
trustedProxies:
  - 10.0.4.0/28
```

## Run with no browser sign-in

A server that only tools use can run without an identity provider, as [Run with no browser sign-in](service-account-keys.md#run-with-no-browser-sign-in) describes.
To run the chart this way, follow these steps:

1. Leave `oidc.issuerURL`, `oidc.clientID`, and `oidc.existingSecret` empty.
2. Create a service-accounts Secret and set `serviceAccounts.existingSecret`; see [Service accounts from a file](#service-accounts-from-a-file).

The following values show a server with no browser sign-in:

```yaml
publicURL: https://slashobserve.example.com
database:
  existingSecret: slashobserve-database
serviceAccounts:
  existingSecret: slashobserve-service-accounts
```

The chart then sets none of the three OIDC variables and references no client secret.
Every request authenticates with a key from the service-accounts file.

The render fails in these cases:

- Only some of the three OIDC values are set.
  The message names the missing values, because the server refuses to start with only some of them.
- All three are empty and `serviceAccounts.existingSecret` is empty, because nobody could sign in.
- All three are empty and `auth.allowedEmailDomains` or `auth.adminEmails` is set, because only browser sign-in reads them.

## Add datasources

`datasources.datasources` holds the entries of the [datasources file](../reference/datasources-file.md), which the chart renders into a ConfigMap.
`datasources.existingConfigMap` names a ConfigMap of your own instead, with the file under the key `datasources.key` (`datasources.yaml` by default).

The file never holds a secret.
Instead, reference a password by an `*Env` name and set that variable from a Secret under `env`:

```yaml
env:
  - name: SLASHOBSERVE_CLICKHOUSE_PASSWORD
    valueFrom:
      secretKeyRef:
        name: slashobserve-clickhouse
        key: password
```

The server reads the datasources file only at startup.
A change to the rendered ConfigMap changes a checksum annotation on the pod, so `helm upgrade` restarts the pod.
After a change to your own ConfigMap, run `kubectl rollout restart`.

The values and the file are optional.
Instead, an Admin can add datasources in the app, which stores them in Postgres.
That needs `secretKey.existingSecret` for their credentials; see [Add datasources in the app](../connect/datasources-in-the-app.md).

## Service accounts from a file

To create [service accounts with keys from files](service-account-keys.md#declare-service-accounts-in-a-file), put the service-accounts file and every key file in one Secret.
Follow these steps:

1. Write `service-accounts.yaml`, with a `serviceAccounts` list.
   Each `keyFile` names a path under `/etc/slashobserve/service-accounts`, where the chart mounts the Secret.

   ```yaml
   serviceAccounts:
     - name: deploy-bot
       role: editor
       keyFile: /etc/slashobserve/service-accounts/deploy-bot.key
   ```

2. Create the Secret:

   ```sh
   kubectl -n slashobserve create secret generic slashobserve-service-accounts \
     --from-file=service-accounts.yaml=./service-accounts.yaml --from-file=deploy-bot.key=./deploy-bot.key
   ```

3. Set `serviceAccounts.existingSecret` to the Secret.
   If the file's key in the Secret isn't `service-accounts.yaml`, also set `serviceAccounts.fileKey`.

The chart points `SLASHOBSERVE_SERVICE_ACCOUNTS_FILE` at the file.
The block in step 1 is the content of that file, not a chart value.

## Provision dashboards

The chart mounts an empty provisioning directory and one ConfigMap per folder beneath it, so each ConfigMap is one folder of [provisioned dashboards](provisioning.md).
Each key of the ConfigMap is a file name ending in `.json`, and its value is an ObserveSpec document.
To provision a folder, follow these steps:

1. Create a ConfigMap from a directory of dashboards:

   ```sh
   kubectl -n slashobserve create configmap payments-dashboards --from-file=dashboards/payments/
   ```

2. List it in your values:

   ```yaml
   provisioning:
     folders:
       - directory: Payments
         configMap: payments-dashboards
   ```

3. Run `helm upgrade`.

`directory` names the folder, with the same rules as a subdirectory of the provisioning directory.
Files directly in the provisioning directory, which would go to General, aren't available on Kubernetes, so put them in a folder.
`provisioning.internals: true`, the default, adds the internals dashboard as the folder `SlashObserve`.

Mount each folder as its own plain ConfigMap volume, as the chart does.
A projected volume that nests several ConfigMaps creates symlinked directories that the provisioner doesn't walk into, and a `subPath` mount never sees updates.
A changed ConfigMap reaches the pod within about a minute, and the provisioner saves the change within 30 seconds after that.

## Metrics

The server serves `/metrics` without sign-in; see [Metrics](metrics.md).
The pod carries `prometheus.io/scrape`, `prometheus.io/port`, and `prometheus.io/path` annotations for a Prometheus that discovers pods by annotation.
To remove the annotations, set `metrics.podAnnotations: false`.

With the Prometheus Operator, set `metrics.serviceMonitor.enabled: true`.
Under `metrics.serviceMonitor.labels`, add the label that your Prometheus selects ServiceMonitors by.
To change the scrape interval, set `metrics.serviceMonitor.interval` (30 seconds by default).

The Ingress in the next section doesn't route `/metrics`.
That path goes to a Service with no endpoints, so the controller answers with an error, and Prometheus reaches the pod or Service inside the cluster.
To route `/metrics` through the Ingress as well, set `ingress.exposeMetrics: true`, and then block the path at the controller or load balancer when the Ingress is public.

## Ingress

To create an Ingress for the host of `publicURL`, set `ingress.enabled: true`.
To add a TLS block, set `ingress.tlsSecretName`.
The Ingress adds a second Service, `RELEASE-no-metrics`, which only holds the `/metrics` path back and selects no pods.
In the Service's name, `RELEASE` is the Helm release name, or the release name followed by the chart name when the release name doesn't contain the chart name.

The controller must follow the proxy rules in [Run in production](production.md#put-tls-in-front).
That means no response buffering and no short read timeout on the four Server-Sent Events streams listed under [Keep live streams open](production.md#keep-live-streams-open), and request bodies of at least 8 MiB.
The following example is for ingress-nginx:

```yaml
ingress:
  enabled: true
  className: nginx
  tlsSecretName: slashobserve-tls
  annotations:
    nginx.ingress.kubernetes.io/proxy-buffering: "off"
    nginx.ingress.kubernetes.io/proxy-read-timeout: "3600"
    nginx.ingress.kubernetes.io/proxy-body-size: 8m
```

## Upgrade and roll back

Take a database backup before every upgrade, as [Upgrades and backups](upgrades-and-backups.md) describes, and then upgrade:

```sh
helm upgrade slashobserve deploy/helm/slashobserve --namespace slashobserve -f values.yaml --wait
```

The new pod runs pending migrations at startup and turns ready when they finish.
The chart sets no Deployment strategy, so Kubernetes uses its default rolling update.
For a moment, the old pod and the new one run together against the migrated database.

When a release's notes in [Upgrades and backups](upgrades-and-backups.md) say to stop the old servers first, follow these steps:

1. Scale the Deployment to 0 with `kubectl`.
2. Run `helm upgrade`.
3. Check that the Deployment has the replica count from your values.

To roll back, run `helm rollback slashobserve REVISION --wait`, where `REVISION` is the Helm revision to return to.
The command returns to the image and values of that revision.
The server runs migrations forward only, so a rollback across a release that ran a migration also needs the database restored from the backup that you took before the upgrade.

## Run more than one replica

Replicas share Postgres and behave as one server for jobs, events, agent runs, webhooks, tokens and provisioning.
Two servers behind PgBouncer are checked before each release that changes them.
See [Run more than one server](scaling.md) for what to set, the limits each server keeps, and how to check the servers share the work.

With `replicaCount` at 2 or more, the chart also creates a PodDisruptionBudget that lets a node drain or another voluntary disruption take down one pod at a time.
Kubernetes can always evict a pod that isn't ready, so a failing pod never holds a drain back.
To allow more pods down at once, set `podDisruptionBudget.maxUnavailable` as a number or a percentage.
To create no budget, set `podDisruptionBudget.enabled: false`.
With one replica, the chart creates no budget, because the budget would only delay the drain.

## Try it on kind

To try the chart locally, run `make helm-kind` in a checkout.
The command creates the local kind cluster `slashobserve-helm`, builds the server image from your checkout, and deploys a throwaway Postgres and Prometheus from `deploy/helm/kind`.
It then installs the chart with generated Secrets, which it never prints, and upgrades and rolls back the release.
After the install, it checks that `/readyz` answers, that `/metrics` serves the server's metrics, that Prometheus scrapes the server, and that the internals dashboard is provisioned.
After the upgrade and the rollback, it checks `/readyz` again.
The command needs only Docker and Go, because kind and Helm run as pinned Go tools and `kubectl` runs inside the cluster's node.
To delete the cluster, run `make helm-kind-down`.

## Reference

### The Secrets

The key names are the chart's defaults.
To change them, set `database.urlKey`, `oidc.clientSecretKey`, `secretKey.key`, and `llm.apiKey.key`.
The following table lists each Secret.

| Secret key | Holds |
| --- | --- |
| `url` in `slashobserve-database` | The connection string. Required. |
| `direct-url` in the same Secret | A connection string that bypasses your pooler. Optional. |
| `client-secret` in `slashobserve-oidc` | The client secret from your identity provider. Needed for browser sign-in. |
| `secret-key` in `slashobserve-secret-key` | The key that encrypts what the server stores for you. Optional. |
| `api-key` in `slashobserve-llm` | The model provider's key. Optional. |

Each Secret has these details:

- `url` looks like `postgres://slashobserve:PASSWORD@HOST:5432/slashobserve?sslmode=require`.
  Replace `PASSWORD` with the database password and `HOST` with the database host.
- `direct-url` goes in the same Secret with `--from-file=direct-url=./database-direct-url`.
  Name it with `database.directUrlKey: direct-url`; see [Behind a connection pooler](production.md#behind-a-connection-pooler).
- `secret-key` encrypts the credentials of datasources added in the app, Grafana connection tokens, and webhook signing secrets.
  Set it before anyone adds one, generate it with `openssl rand -hex 32`, and keep it with your database backups.
- `api-key` is mounted as a file for `SLASHOBSERVE_LLM_API_KEY_FILE`.

### Chart values

The following table lists the values that set one environment variable or the pod directly.

| Value | Sets |
| --- | --- |
| `logLevel` | `SLASHOBSERVE_LOG_LEVEL`, one of `debug`, `info`, `warn`, `error`. Default `info`. |
| `logFormat` | `SLASHOBSERVE_LOG_FORMAT`, `json` or `text`. Default `json`. |
| `outboundDomains` | `SLASHOBSERVE_OUTBOUND_DOMAINS`; see [Outbound access](outbound-access.md). |
| `trustedProxies` | `SLASHOBSERVE_TRUSTED_PROXIES`. |
| `metrics.enabled` | `SLASHOBSERVE_METRICS`. Default `true`. |
| `auth.allowedEmailDomains` | `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS`. Required with browser sign-in; list the domains or set `["*"]`. |
| `auth.adminEmails` | `SLASHOBSERVE_ADMIN_EMAILS`. |
| `replicaCount` | The Deployment's replica count. Default 1. |
| `terminationGracePeriodSeconds` | Seconds Kubernetes waits after `SIGTERM` before it kills the pod. Default 30; keep it at 15 or more, see [Shutdown and leases](upgrades-and-backups.md#shutdown-and-leases). |

The chart also has `imagePullSecrets`, `service.type` and `service.port` (default `ClusterIP` and 8080), `serviceAccount.create` and `serviceAccount.name`, `podAnnotations`, `resources`, `podDisruptionBudget`, `nodeSelector`, `tolerations`, and `affinity`.

### Pod defaults

The chart sets these defaults on the pod:

- The pod runs as the image's non-root user 65532 with a read-only root filesystem, every capability dropped and no Kubernetes API token mounted.
- The liveness probe requests `/healthz` and the readiness probe `/readyz`.
- On `SIGTERM`, the readiness probe starts failing at once and the server waits 5 seconds before it stops accepting requests, so the Service takes the pod out of rotation first and a rolling update drops no new connection.
- A startup probe on `/readyz` allows 5 minutes before the liveness probe starts, so a long migration at boot isn't mistaken for a hung server.
- The container requests 250m of CPU and 256 MiB of memory, and its memory is limited to 1 GiB.
  The numbers cover the server and its `slashobserve-harness` child together: the compose stacks and the load test run the server in 512 MB, and the limit leaves room for large query results and long agent runs.
  There is no CPU limit, because throttling would slow live streams and probes while the node has CPU to spare.
- To fit your load, set `resources`; the [load test](scaling.md#measure-your-own-hardware) reports the peak CPU and memory of each server.
  Your values merge into the defaults key by key, so a request that you leave out keeps its default.
  To remove a default, set its key to `null`, for example `resources.limits.memory: null`.
  Keep each request at or below its limit, or Kubernetes refuses the pod.

## See also

- [Run in production](production.md) covers TLS, trusted proxies, and the health endpoints.
- [Run more than one server](scaling.md) covers running more than one replica.
- [Upgrades and backups](upgrades-and-backups.md) covers backing up Postgres and going back to an older version.
- [Configuration](../reference/configuration.md) lists every `SLASHOBSERVE_*` setting the chart can pass on.
