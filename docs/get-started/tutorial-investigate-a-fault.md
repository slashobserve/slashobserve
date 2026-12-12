---
title: Investigate a fault in the demo
description: Switch on a payment fault in the demo shop, see it on the dashboard, ask the agent why payments fail, read its answer and the evidence, and keep the answer as an observation.
---

## Overview

In this tutorial, you break the demo shop on purpose and find out why with the built-in agent.
This tutorial is for someone who has the demo running and a model connected, and who wants to see an investigation from the first symptom to a saved answer.
It assumes that you know what a dashboard is and have signed in to the demo once.

By the end of this tutorial, you can:

- switch a fault on and off in the demo shop;
- see the fault as errors on the dashboard;
- ask the agent a question with `/investigate` and read its answer and evidence;
- open an evidence panel in the explorer and keep the answer as an observation.

## Background

The demo is the OpenTelemetry Astronomy Shop beside a SlashObserve server that reads its telemetry.
A fault is a feature flag in the shop: when you switch on `paymentFailure`, the `payment` service fails that share of the charges.
[The demo](../operate/demo.md#faults) lists every flag.

An investigation asks the agent a question instead of asking it for a dashboard.
The agent reads your datasources, then ends by saving an answer, a short written conclusion with evidence panels.
An answer asked from a chat stays private to you until you save it as an observation; [Investigate](../use/investigate.md) describes the whole flow.

## Before you start

You need the following:

- The demo running at http://localhost:8080, started with `make demo`; the [quick start](quick-start.md) shows how.
- A model provider set before `make demo`, because the agent answers prompts only with a model; see [Turn on the agent](../operate/demo.md#turn-on-the-agent).
- A sign-in as `admin@example.com` with the password `password`.
- The dashboard **Astronomy Shop overview** in the **Demo** folder, which appears a few minutes after the start.

## Look at the healthy shop

1. Open **Astronomy Shop overview** in the **Demo** folder.
2. Find three places that report on payments: the **Payment errors** stat, the **Error ratio by service** chart and the **Payment charges per minute by outcome** chart.
3. Note what they show now, so you can compare after the fault.

The **Payment charges per minute by outcome** chart has two series, `charged` and `failed`.
The **Payment errors** stat shows the share of the `payment` service's server spans that ended in an error.

## Switch on the fault

1. In a terminal at the root of the repository, switch on `paymentFailure` at 50%:

   ```sh
   make demo-fault FLAG=paymentFailure VARIANT=50%
   ```

   The command prints `paymentFailure is now 50%; flagd reloads the file within a few seconds`.
2. Wait a minute or two, then reload the dashboard.
   The `payment` service returns errors for about half of the charges, so the `failed` series rises, and so does the **Payment errors** stat.
   Error spans appear on `payment` and on `checkout` above it.

To see every flag with its current variant, run `make demo-fault` with no flag.

## Ask the agent why

1. Open **Home** at `/`.
2. Enter `/investigate`, a space, and your question, with the window that you care about:

   ```text
   /investigate why are payments failing in the last 15 minutes
   ```

   The box's bottom row selects **Investigate**.
3. Press **Enter**.
   The page opens a chat for the question, and the turn shows its steps like a build, with the status "Investigating" while the run lasts.

The agent reads your datasources with its read tools, which in the demo are `prom`, `ch`, `loki`, `tempo` and `jaeger`.

## Read the answer

When the run ends, the turn shows the answer: the conclusion, the evidence panels, and when and over which window it was found.

1. Read the conclusion, and compare it with what you saw on the dashboard.
   The agent's wording depends on the model, so judge it against the evidence panels, not by its text alone.
2. Look at the evidence panels.
   They always show the answer's own window, not the dashboard's current range.
3. On a panel, select **Open in Explore**.
   The panel's query opens on its datasource over that window in Metrics, Logs or Traces, so you can change the query and check the answer yourself.

If the agent ends without an answer, the turn says where the run stopped and offers **Try again**.
A narrower question that names the service and the time range usually helps; [Troubleshooting](../operate/troubleshooting.md#an-investigation-ends-without-an-answer) lists the other causes.

## Keep the answer

The answer from a chat is private to you until you save it.

1. On the answer, select **Create observation**.
   The app saves the answer as an observation in your default folder, a page that you can open at `/o/<id>`.
2. Open the observation to see the discussion in the centre, and the conclusion and the evidence panels in the run's block in the panel on the right.

From the observation you can add text and panels, ask the agent more in its discussion, and move it to a shared folder; see [Observations](../use/observations.md).

## Switch the fault off

1. Switch `paymentFailure` off:

   ```sh
   make demo-fault FLAG=paymentFailure VARIANT=off
   ```

2. Wait a minute, then reload the dashboard.
   The error spans stop a minute after you switch the flag off.

To set every flag back to the variant of the upstream release, run `make demo-fault-reset`.

## Summary

In this tutorial, you learned how to:

- switch a demo fault on and off with `make demo-fault`;
- find the fault on the **Astronomy Shop overview** dashboard;
- ask the agent a question with `/investigate` and read its answer;
- open an evidence panel in the explorer, and keep an answer as an observation.

## Next steps

- [Investigate](../use/investigate.md) covers pinning an answer to a dashboard, making a dashboard from it and replaying a past incident.
- [Observations](../use/observations.md) covers working a question on a page and publishing it as an RCA.
- [The demo](../operate/demo.md#let-the-agent-read-the-shops-code) shows the agent reading the shop's source with `make demo-code`.
- [Faults](../operate/demo.md#faults) lists the other flags to try.
- [CLI](../use/cli.md) starts the same investigation from a terminal with `observe investigate`.
