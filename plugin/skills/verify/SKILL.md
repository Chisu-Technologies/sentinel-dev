---
name: verify
description: "Send the change you made in this repository, or a task the user describes, to Sentinel, which runs the tests in its sandbox, has an independent QA and an adversarial QA check it, and opens a pull request. Use it when a change is ready, before you call it done, and when the user asks to verify, check or ship a change with Sentinel, or hands it a task."
---

Call the `sentinel_instructions` tool with `kind` `skill` and `name` `verify`, and
follow what it returns as the instructions of this skill. When it says `parts` is more
than 1, call it again with `part` 2, then 3, to the last one, before anything else.

If no `sentinel_*` tools are available, Sentinel is not set up here: say so and stop.
If `sentinel_instructions` is the only one missing, the `sentinel` on this computer
is older than this plugin: say that `sentinel update` fixes it, and do nothing else.
