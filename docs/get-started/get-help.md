---
title: Get help
description: Where to look first, how to report a bug or ask for a feature on GitHub, what to put in a bug report, and how to report a security problem privately.
---

This page says where to get help with SlashObserve, how to report a bug, and how to report a security problem.
SlashObserve is open source, and you send issues and security reports through its GitHub repository at https://github.com/slashobserve/slashobserve.

## Try these first

These pages answer most questions without a bug report:

- [Troubleshooting](../operate/troubleshooting.md) lists the common problems with their causes and fixes.
- [Known limitations](known-limitations.md) lists what SlashObserve does not do yet, so a missing feature might be a known gap.
- [Logging](../operate/logging.md) shows how to follow a failed request, run or startup in the server's log.
- [Glossary](../reference/glossary.md) defines the terms the docs use.
- `observe doctor` checks your setup, prints one row per check, and exits with 1 when a check fails; see [Check that your setup works](../use/cli.md#check-that-your-setup-works).

## Ask a question or report a bug

Search the [issues](https://github.com/slashobserve/slashobserve/issues) first, because someone might have reported your problem already.
If nobody has, open a new issue and choose a template:

| Template | Use it when |
| --- | --- |
| Bug report | Something doesn't work as the docs say it should. |
| Feature request | You want a change or an addition; check [Known limitations](known-limitations.md) first. |
| Grafana import failure | A Grafana dashboard imports with errors, missing panels or wrong output. |

The repository offers its issue templates and the private security route below as its contact channels, and blank issues are turned off.
Everyone who takes part must follow the [code of conduct](https://github.com/slashobserve/slashobserve/blob/main/CODE_OF_CONDUCT.md).

## What to include in a bug report

The bug report template asks for the following information:

- **Version.** The image tag, or the `version` field of the `starting slashobserve-server` log line.
  For the CLI, run `observe version`.
  The server binary also prints its version and commit when you run `slashobserve-server --version`.
- **How you run it.** The demo stack, your own deployment on a container, or a build from source.
- **What you expected and what happened.** Include the exact error text.
  For an agent request, include its id, which `observe status <request-id>` looks up.
- **Steps to reproduce.** The shortest steps that show the problem, including the prompt if the agent was involved.
- **Environment.** Datasource types and versions, the LLM provider and model, the identity provider, the browser and the operating system.
- **Server log lines.** The server doesn't log secrets, prompt text or query text, but remove anything private before you paste.

To find the right log lines, follow [Logging](../operate/logging.md).
Every line about a failure carries an `error_code` and the ids that locate it, such as `agent_request_id` or `request_id`.
For a Grafana import failure, attach the dashboard JSON with credentials, hostnames and private query text removed, and say which Grafana version made it and how you imported it.

## Report a security problem

Report a vulnerability privately, never in a public issue or pull request.
Open the repository's **Security** tab and select **Report a vulnerability**, or go to https://github.com/slashobserve/slashobserve/security/advisories/new.

Include what you found, the version or commit, the steps to reproduce it, and what an attacker gains.
Don't include real credentials or data from a system you don't own.
The maintainers confirm the problem, write a fix, and publish an advisory with the fixed release.
They credit you unless you ask them not to.

Only the latest release receives security fixes.
The [security policy](https://github.com/slashobserve/slashobserve/blob/main/SECURITY.md) lists what is in and out of scope, and [Security model](../operate/security-model.md) describes what the server protects.

## See also

- [Release notes](../reference/release-notes.md) says how releases are numbered and where the changelog lives.
- [Contributing to SlashObserve](https://github.com/slashobserve/slashobserve/blob/main/CONTRIBUTING.md) explains how to send a change.
