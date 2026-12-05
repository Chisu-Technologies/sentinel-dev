1. Call the `sentinel_verify_pull_request` tool with the pull request's number or URL
   in `pull_request`, and `qa_by_you: true`. Pass `base` only when it targets a
   branch other than the repository's default.
2. It returns a run id at once. Call `sentinel_run_status` with that id and `wait`
   true, again and again, until the run ends: each call answers when the run ends or a
   new session waits for you, and after about 50 seconds otherwise. Do not end your
   turn while the run is going. When the status lists sessions under
   `waiting_for_your_agent`, start one subagent per session, all at once, with its
   `session_id`: `sentinel-qa` for `qa`, `sentinel-reviewer-a` for `reviewer-a`,
   `sentinel-reviewer-b` for `reviewer-b`. The adversarial QA is the session with the
   role `reviewer-a`: it comes after the QA, only when it approves.
   When a subagent ends before its session is over, or fails on an error of its model,
   start another one for the same `session_id`. If that one finds the session
   `relay_session_taken`, start one again five minutes later: Sentinel hands a session
   to a new subagent once it has been quiet that long with no call running.
   When a subagent ends saying that its call waits for another session, start a subagent
   for that session if it has none, and when that one ends, continue the first with
   SendMessage, as its line asks.
3. Tell the user the verdict and what Sentinel found, exactly as it reports them,
   with the tests and the cost. Sentinel does not change the pull request and never
   merges it.
