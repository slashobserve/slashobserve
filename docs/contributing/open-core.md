---
title: Open-core rules
description: How this repository stays complete on its own while a separate fork can extend it, and the guards in lint and CI that keep the two apart.
---

This page helps contributors change SlashObserve Community Edition without breaking what a separate, private fork depends on.
The fork adds an edition on top of this repository, and the fork stays cheap to maintain only while a few rules hold.
Each rule has a check.

## Before you start

The rules protect three properties:

- The public repository builds, tests and ships without any code from the fork.
- Code from the fork never reaches the public repository.
- The fork changes no file that exists here, so merging upstream never conflicts.

## Follow the rules

Apply these rules to every change.

- Core never imports code under `ee/`.
  Put anything that an edition extends behind an interface in `pkg/extension`, with the open-source behavior as the default.
- The public repository never contains an `ee/` folder.
  The fork keeps its code there and in workflows named `ee-*`.
- The fork's code under `ee/` is its own Go module with its own `go.mod`, and its own npm packages, so a dependency that the fork adds never changes the root `go.mod`, `go.sum`, or `package.json` files.
- Extra database migrations live in their own set and their own migration table.
  The tables carry the set's prefix, so they never clash with a core table.
- Every seam has an open-source default and a test adapter that runs in upstream CI.
  Upstream CI tests the seam with the adapter, not only the fork.
- A core change that the fork needs lands in this repository first.
  The fork picks up the change by merging upstream, never by editing the file.

## Run the checks

These checks enforce the rules.

- `make lint-go` refuses an import of `github.com/slashobserve/slashobserve/ee/...` from any Go file outside `ee/`, through the `depguard` rule in `.golangci.yaml`.
- `make lint-web` and `make lint-harness` refuse an import of an `ee/` path from `web/` and `harness/`, through `no-restricted-imports` in their ESLint configs.
- The `changes` job in `.github/workflows/ci.yml` fails on `slashobserve/slashobserve` when an `ee/` folder exists.
  The same workflow runs in the fork, where the check is skipped.
- `scripts/fork-drift.sh` runs in the fork.
  It fails when a file outside `ee/` and `.github/workflows/ee-*` differs from the commit where the fork last merged `upstream/main`.
  The script counts uncommitted and untracked files too, so a local run fails where CI would.
  To compare against another ref, pass the ref as the only argument.
- The `Makefile` ends with `-include ee/ee.mk`, so the fork adds its targets without editing the file.
  The public repository ignores the include when the file is absent.

## See also

- [Testing](testing.md) shows how CI runs these checks.

