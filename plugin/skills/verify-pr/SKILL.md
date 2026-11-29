---
name: verify-pr
description: "Have Sentinel verify an existing pull request of this repository, without changing it: tests in its sandbox, an independent QA and an adversarial QA, and a signed verdict. Use it when the user asks to review, check or verify a pull request with Sentinel."
---

Call the `sentinel_instructions` tool with `kind` `skill` and `name` `verify-pr`, and
follow what it returns as the instructions of this skill. When it says `parts` is more
than 1, call it again with `part` 2, then 3, to the last one, before anything else.

If no `sentinel_*` tools are available, Sentinel is not set up here: say so and stop.
If `sentinel_instructions` is the only one missing, the `sentinel` on this computer
is older than this plugin: say that `sentinel update` fixes it, and do nothing else.
