---
name: plan
description: "Run or continue a plan of Sentinel's Architect, a board of tasks made in Sentinel's panel, with your own subagents: Sentinel starts one task of the plan at a time and your subagents answer its sessions, on the user's Claude subscription instead of a key. Use it when the user asks to run, continue or finish a Sentinel plan. Not for one task the user describes: that is the verify skill."
---

Call the `sentinel_instructions` tool with `kind` `skill` and `name` `plan`, and
follow what it returns as the instructions of this skill. When it says `parts` is more
than 1, call it again with `part` 2, then 3, to the last one, before anything else.

If no `sentinel_*` tools are available, Sentinel is not set up here: say so and stop.
If `sentinel_instructions` is the only one missing, the `sentinel` on this computer
is older than this plugin: say that `sentinel update` fixes it, and do nothing else.
