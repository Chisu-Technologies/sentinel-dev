---
name: runs
description: "Show the user the work Sentinel is doing or did on this computer: the latest runs, where one of them is, its pull request, verdict, tests and cost, or stop one. Use it when the user asks what Sentinel is doing, how a run went, or to stop a run."
---

Call the `sentinel_instructions` tool with `kind` `skill` and `name` `runs`, and
follow what it returns as the instructions of this skill. When it says `parts` is more
than 1, call it again with `part` 2, then 3, to the last one, before anything else.

If no `sentinel_*` tools are available, Sentinel is not set up here: say so and stop.
If `sentinel_instructions` is the only one missing, the `sentinel` on this computer
is older than this plugin: say that `sentinel update` fixes it, and do nothing else.
