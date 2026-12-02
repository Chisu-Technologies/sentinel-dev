---
name: attend
description: "Attend Sentinel: answer, with your own subagents, every session that waits for your agent, including the work the user starts from Sentinel's panel, on the user's Claude subscription instead of a key. Use it when the user asks you to attend Sentinel, or to answer what they start from Sentinel's panel."
---

Call the `sentinel_instructions` tool with `kind` `skill` and `name` `attend`, and
follow what it returns as the instructions of this skill. When it says `parts` is more
than 1, call it again with `part` 2, then 3, to the last one, before anything else.

If no `sentinel_*` tools are available, Sentinel is not set up here: say so and stop.
If `sentinel_instructions` is the only one missing, the `sentinel` on this computer
is older than this plugin: say that `sentinel update` fixes it, and do nothing else.
