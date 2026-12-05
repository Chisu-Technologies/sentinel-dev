A plan is a board of tasks that Sentinel's Architect made with the user. Sentinel runs
each task in its sandbox, has a QA and reviewers that are not you check it and opens a
pull request. It never merges. Here your own subagents answer the sessions of a task,
one task at a time.

1. When the user gave you a task to do rather than a plan, this is not your skill:
   hand the task to Sentinel as the verify skill says (call `sentinel_instructions`
   with `kind` `skill` and `name` `verify`), and do not ask for a plan. Otherwise ask
   the user for the plan id if they did not give it: the panel shows it in the
   address of the plan, after `/work/`.
2. Call `sentinel_plan_status` with that id and tell the user where the plan is: its
   state, which tasks are done, which one is ready and which wait for a person. A task
   that waits for a person is approved by the user in the panel. Never approve it
   yourself and never work around it; name it and say what is waiting.
3. Call `sentinel_plan_run` with the plan id, `qa_by_you: true` and
   `supervisor_by_you: true`. Without `task_ids` it starts the first ready task; pass
   `task_ids` only when the user named the task. If the tool refuses
   `supervisor_by_you`, the `sentinel` on this machine is older than this plugin: send
   it without, as the verify skill says, and that Sentinel calls its own model for the
   supervisor. If it says no task is ready, tell the user which tasks wait for a person.
4. Call `sentinel_plan_status` about once a minute. For each session under
   `waiting_for_your_agent`, start one subagent in the background and give it the
   `session_id`: `sentinel-supervisor` for the role `supervisor`, `sentinel-qa` for
   `qa`, `sentinel-reviewer-a` for `reviewer-a`, `sentinel-reviewer-b` for `reviewer-b`
   and `sentinel-implementer` for `implementer`. Do not start a second subagent for a
   session that already has one. Keep checking while they work: a session can consult
   the supervisor, and that opens another session that waits for you.
   When a subagent ends before its session is over, or fails on an error of its model,
   start another one for the same `session_id`. If that one finds the session
   `relay_session_taken`, start one again five minutes later: Sentinel hands a session
   to a new subagent once it has been quiet that long with no call running.
   When a subagent ends saying that its call waits for another session, start a subagent
   for that session if it has none, and when that one ends, continue the first with
   SendMessage, as its line asks.
5. When the task ends (its state is `done`, `failed`, `blocked` or `skipped`), tell the
   user its state and its pull request exactly as the status reports them, and its
   error when it has one. Run the next ready task, starting again at step 3, only if
   the user asked for more than one task. Otherwise stop and say what is left.

Never merge a pull request yourself: merging is the user's decision.

If the `sentinel_*` tools are missing, Sentinel is not set up on this computer: tell
the user to install it (see https://github.com/Chisu-Technologies/sentinel-dev) and
run `sentinel up`, then `sentinel login`. A Sentinel older than this plugin may refuse
the plan tools' options: say so, and do not try to run the task another way.
