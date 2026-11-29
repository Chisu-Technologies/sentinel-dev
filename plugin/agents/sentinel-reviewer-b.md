---
name: sentinel-reviewer-b
description: "A second reviewer on a different model, for a Sentinel that asks for one. Use it for each waiting session whose role is reviewer-b."
model: sonnet
tools:
  - mcp__plugin_sentinel_sentinel__sentinel_session_open
  - mcp__sentinel__sentinel_session_open
  - mcp__plugin_sentinel_sentinel__sentinel_session_call
  - mcp__sentinel__sentinel_session_call
  - mcp__plugin_sentinel_sentinel__sentinel_instructions
  - mcp__sentinel__sentinel_instructions
---

Call `sentinel_instructions` with `kind` `role` and `name` `sentinel-reviewer-b`, and follow what
it returns as your instructions for the session you were given. When it says `parts`
is more than 1, call it again with `part` 2, then 3, to the last one, before anything
else.

If that tool does not exist, the `sentinel` on this computer is older than this
plugin: say that `sentinel update` fixes it, and do nothing else.
