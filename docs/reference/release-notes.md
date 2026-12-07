---
title: Release notes
description: How SlashObserve releases are numbered and tagged, what a release publishes, which releases are supported, and where the changelog with every release's changes lives.
---

This page says how SlashObserve releases are numbered and where to read what changed in each one.
The full list of changes is the changelog, which this page links to and does not copy.

## Read the changelog

The [changelog](https://github.com/slashobserve/slashobserve/blob/main/CHANGELOG.md) is the file `CHANGELOG.md` in the repository.
It follows the [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format, with one section per release and an `Unreleased` section at the top for changes not yet released.
A release that breaks something lists it under "Breaking changes" with what to do.

The release workflow takes each release's notes from its changelog section, so the notes on the release page and in the changelog are the same text.
It refuses to publish a version that has no section in the changelog.

Read the sections for every release between your version and the new one before you upgrade; see [Upgrades and backups](../operate/upgrades-and-backups.md).

## How releases are numbered

A release is a Git tag named `vMAJOR.MINOR.PATCH`, such as `v0.1.6`, optionally followed by a prerelease suffix such as `-rc.1`.
The release workflow runs when such a tag is pushed, and it refuses a tag that does not match this pattern.
It also refuses a tag whose commit is not on `main`.

SlashObserve is pre-1.0, so the dashboard format, the HTTP API, the settings and the database schema can change between releases.
Only the latest release is supported: fixes go into the next release, never into an older one, and there is no upgrade path from a release before 0.1.6.
See [Supported releases](../operate/upgrades-and-backups.md#supported-releases).

## What a release publishes

A release publishes these artifacts:

| Artifact | What it is |
| --- | --- |
| Container image | `ghcr.io/slashobserve/slashobserve`, built for `linux/amd64` and `linux/arm64`, signed with cosign, with an SPDX software bill of materials and a build provenance attestation. |
| `observe` archives | The CLI for macOS, Linux and Windows on `amd64` and `arm64`, as `.tar.gz` archives and `.zip` on Windows, named `observe_VERSION_OS_ARCH`, with a signed `checksums.txt` and an SBOM per archive. |
| GitHub release | The release page, with the notes taken from the changelog. A tag with a prerelease suffix is marked a prerelease. |

In the archive name, `VERSION` is the release version without the leading `v`.
The image gets these tags:

| Release | Image tags |
| --- | --- |
| A full release, such as `0.1.6` | `0.1.6`, `0.1` and `latest`. |
| A prerelease, such as `0.2.0-rc.1` | Its full version only. |

Pin the full version in a deployment; see [Choose an image tag](../get-started/install.md#choose-an-image-tag).
[Verify the image](../get-started/install.md#verify-the-image) shows how to check the signature.

## Find your version

- The server logs its version in the `starting slashobserve-server` line, and `slashobserve-server --version` prints it with the commit.
- `observe version` prints the CLI's version, and `observe doctor` warns when the CLI and the server are different releases.

## See also

- [Upgrades and backups](../operate/upgrades-and-backups.md) covers backing up Postgres, upgrading and going back.
- [Get help](../get-started/get-help.md) says how to report a problem in a release.
