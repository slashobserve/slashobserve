---
title: Observe SlashObserve
description: The internals dashboard that watches the server itself, what each row answers, and how compose and the Helm chart provision it.
---

This page helps an operator add the internals dashboard, which watches the server itself.
The dashboard shows the server's own [metrics](metrics.md): its API, the agent and the model provider, the query proxy, the database pool, the scheduler, and the fleet.
Use it to see whether the server is answering quickly, whether agent runs succeed, and whether several servers share the work.
The dashboard is an ordinary provisioned dashboard titled **SlashObserve internals**, in the folder **SlashObserve**.

## Before you start

Make sure you have:

- A datasource with uid `prom` that is a Prometheus scraping the server's `/metrics`.
  [Scrape the metrics](metrics.md#scrape-the-metrics) shows the scrape job.
- A [provisioning directory](provisioning.md) on the server, unless you run the Helm chart, which provisions the dashboard by default.

## Add the dashboard to your server

1. Create a `SlashObserve` directory in the server's [provisioning directory](provisioning.md).
2. Copy `deploy/helm/slashobserve/dashboards/SlashObserve/internals.json` into the `SlashObserve` directory.
   On Kubernetes, the Helm chart does this for you; see [Add it with the Helm chart](#add-it-with-the-helm-chart).
3. Wait for the first scrapes.
   The dashboard appears in the folder **SlashObserve** within a minute or two of the first scrape.

Until Prometheus has scraped the server a few times, the panels return no data and the server doesn't save the dashboard.
The provisioner tries again every 30 seconds.
Until then, `GET /api/v1/provision` lists the file with its error.

The server provisions the dashboard like any other file.
The next time the file changes, the server replaces an edit made in the app, and the edit stays in the version history.

## Add it with the Helm chart

The Helm chart holds the file, which is the one copy in the repository, and mounts it as the folder `SlashObserve` while `provisioning.internals` is `true`, which is the default.
For the chart's other values, see [Run on Kubernetes](kubernetes.md).
Under `datasources`, add a datasource with uid `prom` that points at a Prometheus scraping the pod.

## View the dashboard in the replicas stack

The replicas stack of the repository's load test mounts the chart's `deploy/helm/slashobserve/dashboards/SlashObserve` directory as its provisioning directory.
Its Prometheus scrapes both servers as the `slashobserve` job behind the `prom` datasource.
The [demo](demo.md) doesn't provision the dashboard, because its Prometheus doesn't scrape the server.

## Reference

### What it needs

Every panel queries the datasource with uid `prom`, so that datasource must be a Prometheus that scrapes the server's `/metrics`.
The queries have no `job` selector, so a Prometheus that scrapes several SlashObserve servers shows their sum.

### What each row answers

The top line of the dashboard holds six stats:

- API requests per second.
- The share of API requests that failed with a server error.
- The 95th percentile request time.
- Agent runs in the dashboard's range.
- Model tokens in the dashboard's range.
- The share of the database pool in use.

The following table lists each row and what it shows.

| Row | What it shows |
| --- | --- |
| Is the API answering quickly? | Requests per second by status, request time, and the 95th percentile request time by route. |
| Is the agent working? | Agent runs and model calls per minute by outcome, the 95th percentile model call time by model, and model tokens per minute by direction. |
| Are datasource queries fast? | The 95th percentile datasource query time by datasource type, queries per second by outcome, and result cache lookups by hit or miss. |
| Is the database pool keeping up? | Pool connections by state, acquires per second, and the average wait for a connection. |
| Is the scheduler running its jobs? | Scheduled job runs in the range by job and outcome, and the jobs running now. |
| Are the servers sharing the work? | The number of live servers, datasource slots in use against their limit by datasource, and the 95th percentile time agent requests wait for a worker. |

A server with no model configured shows zero agent runs and model calls instead of empty panels.
The scheduler panels group by `exported_job`, because Prometheus renames the `job` label of the scheduler series when the label clashes with the scrape job; see [Labels](metrics.md#labels).

## See also

- [Metrics](metrics.md) lists every series the panels query.
- [Provisioning](provisioning.md) explains how the server turns files into dashboards.
- [Run on Kubernetes](kubernetes.md) installs the chart that provisions the dashboard.
