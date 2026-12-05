Sentinel runs on this computer and verifies a change outside your own session: it
applies the work to the repository's last commit on GitHub, runs the tests in a
sandbox, has a QA and an adversarial QA that are not you check it, records whether
the new tests fail without the fix, signs the result and opens a pull request. It
never merges.

1. Make sure the change is complete and the repository's own tests pass where you
   can run them. Do not commit or push: Sentinel takes the work as it is in the
   folder, including what is not on GitHub yet.
2. Call the `sentinel_run_task` tool with a `task`. When the user handed you the task,
   pass it as they wrote it: its title on the first line, then the rest whole, with
   every acceptance criterion, requirement and verification step word for word.
   Sentinel's supervisor and QA check the change against that text, and what you
   leave out of it is checked by nobody. When it is your own change, a sentence or two
   that says what it does, the way a person would describe it in a pull request. Pass
   `qa_by_you: true` and `supervisor_by_you: true`, so your subagents answer its
   supervisor, its QA and its adversarial QA, and make the fixes they ask for, on the
   user's plan instead of a key. If the tool refuses `supervisor_by_you`, the
   `sentinel` on this machine is older than this plugin: send the run without it, and
   that Sentinel calls its own model for the supervisor. Pass `base` only when the
   pull request should target a branch other than the repository's default. When the
   change is to a web frontend, what a person sees in a browser, also pass
   `frontend: true`: its implementer and QA then get a preview of the app and a
   browser to check it in.
3. It returns a run id at once. Call `sentinel_run_status` with that id and `wait`
   true, again and again, until the run ends (`completed`, `blocked`, `failed`,
   `stopped` or `cancelled`). Each call answers when the run ends or a new session
   waits for you, and after about 50 seconds otherwise. Do not end your turn while the
   run is going: nobody else answers its sessions. Do not start a second run for the
   same change while one is going.
   When the status lists sessions under `waiting_for_your_agent`, start one subagent
   per session, all at once, and give each its `session_id`: `sentinel-supervisor`
   for the role `supervisor`, `sentinel-qa` for `qa`, `sentinel-reviewer-a` for
   `reviewer-a` (the adversarial QA), `sentinel-reviewer-b` for `reviewer-b` and
   `sentinel-implementer` for `implementer`. Start them in the background and go back
   to checking the status while they work: the implementer and the QA consult the
   task's supervisor as they go, and each consultation is a new `supervisor` session
   that waits for you while theirs waits for its answer. Sentinel stops the run if no
   subagent takes an implementer, QA or adversarial QA session within 30 minutes; a
   `supervisor` session nobody takes in that time ends without an answer, and the
   task goes on without it.
   When a subagent ends before its session is over, or fails on an error of its model,
   start another one for the same `session_id`. If that one finds the session
   `relay_session_taken`, start one again five minutes later: Sentinel hands a session
   to a new subagent once it has been quiet that long with no call running.
   When a subagent ends saying that its call waits for another session, start a subagent
   for that session if it has none, and when that one ends, continue the first with
   SendMessage, as its line asks.
4. Tell the user what Sentinel reports, exactly: the final status, the pull request
   link, the QA verdict, the tests that passed out of the total, and the cost.
5. When the run is `blocked` or the verdict is not approved, read what Sentinel says
   in its status. When it stopped because a session was not answered in time
   (`agent_did_not_answer`), or at a limit, call `sentinel_resume_run` with its id,
   `qa_by_you: true` and `supervisor_by_you: true`: the run that continues it starts
   from the work it kept, and you follow it as in step 3. When it paused with a
   question (its reason is `needs_input`), the question is the user's to answer, not
   yours: end your turn asking it as Sentinel wrote it, and when the user answers,
   call `sentinel_resume_run` with their answer as `reply`. Do not answer it yourself,
   and never write that the user said what they did not. Otherwise fix what it says
   in the folder and send it again. Never merge the pull request yourself: merging is
   the user's decision.

If the `sentinel_*` tools are missing, Sentinel is not set up on this computer: tell
the user to install it (see https://github.com/Chisu-Technologies/sentinel-dev) and
run `sentinel up`, then `sentinel login`.
