Sentinel can be set so that everything its panel starts waits for the user's coding
agent: each model session of that work sits in a mailbox until a subagent takes it.
Here your own subagents answer them, whoever started the work. Sentinel still runs
every tool in its sandbox and decides by its own rules. It never merges.

1. Tell the user in one line that you are attending Sentinel and that they can now
   start tasks from the panel. This needs "Your coding agent" turned on in the
   panel's Settings, under Model access; if nothing ever waits, tell the user to check
   it.
2. Call `sentinel_waiting_sessions` with `wait` true, again and again. It lists every
   session that waits, each with its `id`, its `run_id` and its `role`, and answers
   when a new one waits, and after about 50 seconds otherwise. Do not end your turn
   between two calls: nobody else answers the sessions.
3. For each session listed that you have not started a subagent for, start one
   subagent in the background and give it the `session_id`: `sentinel-supervisor` for
   the role `supervisor`, `sentinel-qa` for `qa`, `sentinel-reviewer-a` for
   `reviewer-a`, `sentinel-reviewer-b` for `reviewer-b` and `sentinel-implementer` for
   `implementer`. Never start a second subagent for a session that already has one.
   When a subagent ends before its session is over, or fails on an error of its model,
   start another one for the same `session_id`. If that one finds the session
   `relay_session_taken`, start one again five minutes later: Sentinel hands a session
   to a new subagent once it has been quiet that long with no call running.
   When a subagent ends saying that its call waits for another session, start a subagent
   for that session if it has none, and when that one ends, continue the first with
   SendMessage, as its line asks.
4. Keep checking while they work: a session can consult the supervisor, and that
   opens another session that waits for you. Sentinel stops a run whose session
   nobody takes within 30 minutes.
5. Keep attending until the user tells you to stop. When they do, say how many
   sessions you answered.

Never merge a pull request yourself, and never approve a task that waits for a person:
both are the user's decision, in the panel.

If the `sentinel_*` tools are missing, Sentinel is not set up on this computer: tell
the user to install it (see https://github.com/Chisu-Technologies/sentinel-dev) and
run `sentinel up`, then `sentinel login`. A Sentinel older than this plugin may not
list sessions: say so, and do not try to answer the work another way.
