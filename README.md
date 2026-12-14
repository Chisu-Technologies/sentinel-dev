<!-- Insert new languages in order by language code. -->
English · [Español](README.es.md)

[![ci](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/ci.yml/badge.svg)](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/ci.yml)
[![policy](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/policy.yml/badge.svg)](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/policy.yml)

# Sentinel

**Your coding agent writes the change. Sentinel runs it in a sandbox, has a QA that did
not write it test it, and opens a pull request that you merge.**

> **Let your agent install it.** Tell Claude Code, Codex, the Claude or ChatGPT app or
> Cursor: *"Install Sentinel on this computer from
> https://github.com/Chisu-Technologies/sentinel-dev, following its INSTALL.md."*
> [INSTALL.md](INSTALL.md) has the steps it follows.

Sentinel runs on your computer, in Docker. You hand it a task, or a change your agent
made. It works in a sandbox that never holds your keys, a QA that did not write the
change tests it, and an adversarial QA tries to break it. The result is a pull request
for you to review; the agent cannot merge.

A code review reads your change. Sentinel runs it: your tests run against your branch
and against its base, the QA writes the test that was missing, and the pull request
carries the evidence. Its verdict is the commit status `sentinel/verification`, which
a branch rule can require.

> **Pre-alpha.** What this page describes runs on one computer. The command is tested
> on Linux, macOS and Windows; Sentinel as a whole has been installed from scratch on
> Windows only. Running it on a server over ssh, and what the
> [roadmap](docs/roadmap.md) lists, is not finished.

## How it works

```console
$ sentinel up --email you@example.com      # start Sentinel on this computer
$ claude plugin install sentinel@chisu-sentinel
> Send this change to Sentinel             # ask Claude Code, in your repository
```

- **The `sentinel` command** starts Sentinel in Docker and connects your coding agents
  to it. It runs on Linux, macOS and Windows.
- **Sentinel** runs in Docker on the same computer: a panel at http://localhost:8080
  and a sandbox for each task. It works on your repositories with the session of the
  GitHub CLI.
- **Your coding agent** sends it work. With Claude Code and the plugin, the plan you
  already pay for answers the agents of each task, the QA included. A model key, your
  ChatGPT plan or a model on this computer can do it instead.
- **GitHub** receives a pull request, opened only after the QA passed.

Read [how it works](docs/how-it-works.md) and the [commands](docs/commands.md).

## What it is built around

- **A pull request that was checked.** A QA agent separate from the one that wrote the
  change runs the tests and checks it against the task, and another one tries to break
  it, before the pull request opens.
- **Runs that are not lost.** Each step of a run is saved when it completes. A run that
  stops, at its limit or because a session was not answered, continues from the work
  it kept: `sentinel resume`, or your agent.
- **Rules that are on without configuring anything.** A spending limit per run, a
  hardened sandbox and the ban on merging. A run that reaches its limit pauses, and you
  resume it with a larger limit or another model.

## Get started

You need Docker running and the [GitHub CLI](https://cli.github.com) signed in
(`gh auth login`). [INSTALL.md](INSTALL.md) has every step; in short:

On Linux and macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/Chisu-Technologies/sentinel-dev/main/scripts/install.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/Chisu-Technologies/sentinel-dev/main/scripts/install.ps1 | iex
```

```bash
sentinel up --email you@example.com
```

```bash
sentinel login
```

Add the repository you want Sentinel to work on in the panel, under Settings ›
Repositories. Then, in Claude Code:

```bash
claude plugin marketplace add Chisu-Technologies/sentinel-dev
```

```bash
claude plugin install sentinel@chisu-sentinel
```

Open Claude Code in that repository and ask it to send a change to Sentinel.
`sentinel doctor` checks this machine, `sentinel runs` lists the runs, and
`sentinel uninstall --yes` removes Sentinel again.

What the installer does, and how to check a download, is in
[installing the command](docs/install.md). With Go 1.26 or newer you can also build it:
`go install github.com/Chisu-Technologies/sentinel-dev/cmd/sentinel@latest`.

## Editions

| Edition | For | Paid with |
| --- | --- | --- |
| Open | One person or a small team, on their own server, with their own model keys | Nothing |
| Hosted | People who do not want to run a server | A subscription |
| Teams | Several servers, single sign-on, audit, a central key vault, limits per team | A yearly license |
| Enterprise | On-premises or private cloud, also without internet access | A contract |

QA, durable runs and the ban on merging are part of the open edition. The paid editions
are planned and are not in this repository.

In the open edition, the `sentinel` command and the Claude Code plugin, which are this
repository, are Apache-2.0. The runtime they start, with its panel, API, worker and
sandbox, runs from public images at no cost. Its source is not published; whether it
will be is not yet decided.

## What leaves your machine

In the open edition your code and your prompts go to three places: your server, GitHub
and the model provider you choose. The Sentinel service will receive a GitHub sign-in
and usage counts, such as how many runs there were, how long they took, which model
they used and how they ended. It will not receive prompts, code or diffs. The exact
list is not final; it will be on the [privacy page](docs/privacy.md) before the first
release, and what is not on it will not be sent.

Today `sentinel cancel`, `sentinel pull`, `sentinel resume`, `sentinel run`,
`sentinel runs`, `sentinel stop`, `sentinel verify` and `sentinel watch` are the
commands that contact a Sentinel server, the one in `SENTINEL_URL`. They send your API
key, and the repository name and pull request number (`verify`), a run id (`cancel`,
`pull`, `resume`, `watch`), nothing more (`stop`), or the task, the repository name,
the commit GitHub already has and a patch of your working tree (`run`); they read back
the state of your runs, and `watch` their recent log lines. Only `sentinel run` reads
your working tree and sends it, as the patch that `sentinel run --dry-run` lists.
`sentinel update` contacts only GitHub, for the latest release of the command; where
Claude Code has the Sentinel plugin, it has Claude Code update it from this repository.
`sentinel attend` asks your server, with your API key, which sessions wait for your
agent, and starts your own coding agent on each (Claude Code, Codex or another you name);
what the agent sends is what it sends whenever you use it.

## Requirements

- Docker: Docker Desktop on Windows and macOS, Docker Engine on Linux.
- git, and the GitHub CLI (`gh`) signed in to the account whose repositories Sentinel
  works on.
- Something to answer the agents of a task: Claude Code with the plugin, on your plan;
  a model key; your ChatGPT plan; or a model served on this computer.
- Memory: measured on Windows with one task running, Sentinel's containers used about
  2 GB, the task's sandbox included.

To run it on a server over ssh (`sentinel setup`): Ubuntu 22.04, Ubuntu 24.04 or
Debian 12, on x86_64 or arm64, with root or sudo without a password. It has not been
measured on a clean server yet.

## License and contributing

This repository is Apache-2.0; see [LICENSE](LICENSE), [NOTICE](NOTICE) and
[THIRD_PARTY-NOTICES.md](THIRD_PARTY-NOTICES.md). The runtime's images are free to
use, and their source is not in this repository. Report vulnerabilities privately as
described in [SECURITY.md](SECURITY.md). Contributions need a DCO sign-off; see
[CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md).

---

Sentinel is not related to Microsoft Sentinel.
