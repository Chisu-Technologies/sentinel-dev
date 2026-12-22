# Changelog

Notable changes are listed here, following
[Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/) and
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). While the version is
`0.y.z`, anything may change at any time.

## [Unreleased]

## [0.15.32] - 2026-12-22

### Changed

- The server that `sentinel up` runs moves to Sentinel 6597aff, with the changes below.
- Tests run on a runtime that their project still supports. The sandbox ran one image
  per language, most of them pinned in July and not refreshed since: among them Node
  20, out of support since April, .NET 8, out of support since November, Rust 1.79
  and Swift 5.10. Node now has one image for each supported line (26, 24 and 22). A
  project that declares one of them is tested on it, and a project that declares a
  line out of support, or none, is tested on 26. Go, Rust, Swift, Elixir and Dart
  move to their newest stable release. Python, PHP, Ruby and Java keep their line, at
  its latest patch. .NET moves to 10, and tests of older target frameworks run on it.
- The pull request names the runtime the tests ran on, in a new `Environment`
  section. When that is not the runtime the project declares, it says why and what
  to change.

### Fixed

- pnpm and yarn work on Node 26, whose image has neither corepack nor yarn: where
  corepack is missing, the sandbox and the live view install it first.
- The sandbox no longer removes the Python image it runs its own helpers on, when it
  is set to keep only the image of the selected toolchain. It had to download that
  image again to rebuild a workspace, and stopped when the registry refused the
  download.

### Security

- The command is built with Go 1.26.12. 0.15.31 was built with Go 1.26.11, the
  version the build machine had: three net/http vulnerabilities of that version
  reach the command (GO-2026-7049, GO-2026-7051, GO-2026-7052). `go.mod` now names
  the toolchain, and CI and every release fail when a known vulnerability reaches the
  command (`scripts/vulncheck.sh`).
- The server's images carry the fixes published since 14 December: the Go standard
  library (Go 1.26.12: CVE-2026-97044, -97047, -97048, -97049 and -97053) in the
  Docker command and the Compose plugin of `sentinel-worker`, `golang.org/x/net`
  (v0.64.0) in that Compose plugin, and shadow (CVE-2026-150246) in `sentinel-brain`
  and in the browser image.

## [0.15.31] - 2026-12-14

### Added

- `sentinel agents --remove` takes Sentinel out of the coding agents again: the server
  `sentinel agents` added to Claude Code, Codex, Gemini CLI, Cursor and the Claude app,
  the limit warning of Claude Code, and the copy it kept of each file it had changed.
  There was no way to undo it: on a reinstall each file was edited by hand, and one
  was missed. `--dry-run` says what it would remove.
- `sentinel doctor` looks at Docker, and at Sentinel where `sentinel up` installed it.
  The install guide ends with this command, and it said "All checks passed" after
  looking at git, the GitHub CLI and ssh. Now a container that is not running well
  fails the check and is named; a machine with no Docker, or a Sentinel that is
  stopped, gets a warning.

### Changed

- The server that `sentinel up` runs moves to Sentinel 5ea03eb, with the fix below.
- `sentinel update` also updates the Claude Code plugin, where Claude Code has it. The
  plugin is what tells Claude Code how to work with Sentinel, and only the person
  updated it: a machine with the latest command had the plugin of eight days before.
  It runs Claude Code's own two commands, says so when the plugin changed, and prints
  them when it could not.
- `sentinel uninstall --yes` takes Sentinel out of the coding agents too, so none goes
  on starting a command that reaches nothing. Of what stays it now names the command
  that removes the plugin's marketplace, and the copy of the command an update left
  next to it on Windows.

### Fixed

- The setup guide of a new installation does not cover the page where its step is
  done. It opens by itself over the bottom right of the panel, and in Settings >
  Repositories, where the install guide sends the person, it sat over the Add button:
  the first click on Add landed on the guide and added nothing. On the pages where a
  step is done the guide now waits in the menu until it is opened; everywhere else it
  still opens by itself.

## [0.15.30] - 2026-12-12

### Changed

- The server that `sentinel up` runs moves to Sentinel 9090e36, with the fixes below.

### Fixed

- The end of a stretch of work costs a task little more than its handover. A task works
  in stretches of 110 minutes and goes on from its saved work, and each end of a
  stretch was costing about half an hour. On the task that showed it the two ends cost
  30 min 41 s and 28 min 38 s; on a task of the same project on this server, 58 s and
  8 min 30 s. Three things change:
  - Tests that the end of a stretch cuts are not a round sent back. A run that got the
    14 seconds its stretch had left was read as tests that fail on the change, and the
    next implementer was told to find a hang that was not there. The task now pauses,
    and its next stretch runs them whole.
  - A step is not started when its stretch has less time left than that step has taken
    at its shortest in it. A verification that had taken 23 minutes was started with
    18 left, and its QA was cut inside its first command.
  - A stretch does not run the tests on the base again when its checkout stands on the
    commit the task saved. Each stretch measured a base the task had measured before.
- The agent whose session the end of a stretch closes is told so, and that the work is
  saved. Its call was answered that the session was done, and nothing else.

### Security

- The server's images carry the fixes published since 8 December: glibc
  (CVE-2026-136270) in `sentinel-brain` and in the browser image, util-linux
  (CVE-2026-53613) in `sentinel-brain`, dbus (CVE-2026-143951) in the browser image,
  and the compression module of the Compose plugin in `sentinel-worker`
  (CVE-2026-116591).

## [0.15.29] - 2026-12-08

### Changed

- The server that `sentinel up` runs moves to Sentinel 44c0dae, with the fixes below.

### Fixed

- A session your agent had taken when it stopped is offered to the agent that comes
  next. When Claude Code was closed or restarted in the middle of a task, the session
  its subagent was answering stayed taken: a new process that asked what waited was
  told nothing, and the task waited until that session expired, 30 minutes after its
  last call. A session that has been quiet for 5 minutes with no call pending is now
  in the list of what waits.
- The agents of a task are told the commit they work on. Their sandbox has no Git, and
  the only id in their instructions was the digest of the project context, which a
  report that had to name the revision it reviewed took for a commit. The supervisor,
  the implementer and the QA now read the commit of the checkout in their
  instructions.

## [0.15.28] - 2026-12-08

### Fixed

- A question a task paused with is shown whole. A supervisor stopped a task before
  any work and asked its user a question of 1,246 characters, with the three answers
  it offered. `sentinel_run_status` gave the user's agent the first 300 and "...",
  which ended before any of the answers, and `sentinel run` and `sentinel resume` cut
  it at the same place. The question is now shown up to the 2,000 characters the
  server keeps of one. Any other detail of a stopped task stays a short message.

## [0.15.27] - 2026-12-08

### Changed

- The server that `sentinel up` runs moves to Sentinel dac681d, with the fixes below.

### Fixed

- A finished task gives the count of its tests whatever runner the project uses. Only
  the summary pytest writes was read. A project tested with `node --test`, mocha or
  Python's unittest ended every task with no count, and with jest or vitest the count
  was of test files, not of tests. The summaries of those runners are now read, and a
  command that runs several suites has them added up.
- A failing test is the project's whatever runner ran it. A suite on vitest, mocha or
  the default reporter of Node 24 was not seen as one that had run, so the words of
  its tests were read as the environment's: a failing test named "a session without a
  token is unauthorized" was reported as an authentication failure of the model
  provider, and a mocha suite in which one test did not find a module stopped its task
  as a broken test environment.
- A task that reaches its time limit while its QA is checking the change pauses with
  its work saved and goes on by itself, as it does when the limit falls on its
  implementer or on its adversarial QA. It ended as a fatal error, in its third round
  in the task that showed it, and waited for a person to continue it. A question to
  the supervisor that the limit cuts short is no longer taken for a supervisor that
  does not answer, which also kept a task from going on.

## [0.15.26] - 2026-12-07

### Changed

- The server that `sentinel up` runs moves to Sentinel 53a4ffe, with the fix below.

### Fixed

- A QA approval is no longer read as a rejection the QA did not make. A finding rated
  medium that names an acceptance criterion says that criterion is not met, and an
  approval that carries one is refused. Nothing the QA read said so. In one task the
  QA approved with every criterion satisfied and a medium finding that named one of
  them, a gap the task had left out of its scope: the approval was refused, the
  adversarial QA did not run, and the supervisor stopped the task to ask its user.
  The QA is now told what a medium finding that names a criterion does, and an
  approval that says both is asked, in its own session, which it means: the criterion
  is not met and the change is rejected, or it is met and the finding is a note. The
  rule is the one it was: an approval that keeps both is still refused.

## [0.15.25] - 2026-12-07

### Changed

- The server that `sentinel up` runs moves to Sentinel fb90f24, with the fix and the
  change below.
- When a round is sent back, the supervisor has the same fault corrected in all of
  the change. A reviewer names the place where it saw a fault, and the supervisor
  passed that place on: in one task the same omission from a list was rejected three
  times, each from a different source, and in another the adversarial QA rejected the
  next round for the same fault in a second method. The supervisor is now told that a
  reviewer's next pass looks where this one did not, and to have the implementer look
  for the same fault in everything the change adds or modifies. It is about the
  change: nothing tells the supervisor to widen the task.

### Fixed

- The adversarial QA's pass that checks a correction is told what the supervisor
  asked for. When the supervisor sends back a finding its reviewers approved the
  change with, that pass was told the finding and nothing of what the supervisor had
  told the implementer to do about it. In one task the supervisor had a comment
  reworded and said not to edit the documentation; the next pass rejected the change
  because the documentation was untouched, and a round went on it. That pass now
  reads each finding with the supervisor's reason for sending it back and what the
  supervisor told the implementer, and that a finding corrected as the supervisor
  asked no longer holds. It stays free to reject for what is left: it gives it as a
  reason of its own and says why what was asked is not enough.

## [0.15.24] - 2026-12-07

### Changed

- The server that `sentinel up` runs moves to Sentinel 23f1582, with the fixes below.

### Fixed

- What a reviewer rejects a change for reaches its team whole. The supervisor and the
  implementer were told the first 512 characters of the QA's summary and none of its
  findings, and the QA's next pass was told nothing: 10 of its 12 rejections in six
  days were cut. In one task a finding nobody received was approved a round later and
  sent back the round after. Of the adversarial QA's reasons, five and 1,200
  characters went back, which cut all 14 of its rejections. A rejection now goes back
  as its summary and every finding with the reviewer's own rating, and the QA's next
  pass is told what its last pass rejected. What does not fit is counted and said.
- The notes an adversarial QA leaves beside a rejection are not dropped. Nobody was
  told them and the pull request did not show them: in one task, three notes on a
  database migration. They now go back with the rejection, named as notes, and the
  next pass says of each whether it still holds. One that does is a finding of that
  pass, which the supervisor decides and the pull request lists.

## [0.15.23] - 2026-12-06

### Changed

- The adversarial QA answers one question: would it merge the change as it is. A
  "no" names everything that has to change before the merge, all of it in one answer;
  a "yes" leaves the rest as notes for the person who merges. It approved changes
  with findings it rated low, 16 of its 26 approvals in five days, and it rejected
  others round after round with new reasons each time. There is no rating between
  a reason not to merge and a note any more, and what the task asks for and the
  change leaves undone is a reason.
- A new Anthropic key starts on Claude Opus 5.5 (`claude-opus-5-5`). The panel
  proposed whichever model came first in the account's list, and an organization with
  a key and no saved choice ran on Claude Sonnet 5. A model somebody saved is not
  changed, and an account that does not offer Claude Opus 5.5 keeps what it had.
- The server that `sentinel up` runs moves to Sentinel 0f444e7, with the changes
  above and the fixes below.

### Fixed

- A task both reviewers approved no longer stops before its pull request. The summary
  of its tests read a piece of text as a duration, "in .sentinel.yaml" from a hint
  Sentinel itself writes, and the task ended as an internal error with both approvals
  and no pull request. Only a number is read as a duration now.
- A QA opens the change in a browser whether it asks before or after writing its own
  tests. 0.15.22 stopped refusing the preview as out of date, and the copy the
  preview runs on still carried the QA's tests, which its check does not count: the
  preview started only for a QA that had not written a test yet. The copy now leaves
  them out too.

## [0.15.22] - 2026-12-06

### Fixed

- A QA opens the change in a browser after it has written its own tests. Once a QA
  had written a test, every preview it asked for was refused as out of date, so a
  page was approved or rejected without being seen: all thirteen previews of the five
  QA sessions of one task. The tests a QA writes are no longer counted as a change to
  the code it verifies.
- A task that reaches its time limit while a reviewer is answering goes on by itself.
  The reviewer was asked once more with no time left for an answer, that empty session
  was recorded as one whose cost is unknown, and the task stopped with no pull request
  until a person continued it. The reviewer is no longer asked again at the limit, and
  a session that asked no model for anything is recorded as costing nothing.
- The supervisor sends a change back only for what makes it wrong. It sent back
  changes both reviewers had approved for details that would only make them more
  precise, and each round brought the next reviewer's new detail: five of the nine
  rounds of one document. It is now told what a round costs and what it is for, and
  delivers the rest with its reason in the pull request, where the person who merges
  reads it and can still ask for it.

### Changed

- The server that `sentinel up` runs moves to Sentinel 2026724, with the fixes
  above.

## [0.15.21] - 2026-12-06

### Fixed

- What a reviewer approves a change with is decided, not dropped. The QA and the
  adversarial QA wrote down things they rated minor and approved, and those reached
  nobody: tests that run copies of the code, a view the task names that was not
  built, a page that lost one of its two languages. The supervisor of the task now
  decides each of them before the pull request: it sends the change back to the
  implementer, or delivers it with a reason. The pull request lists each finding
  with who left it, what was decided and why.
- Every session of a run is answered on Claude Opus 5.5 (`claude-opus-5-5`) when
  Claude Code answers it: the supervisor, the implementer, the QA and the adversarial
  QA, in the plugin and in `sentinel attend`. They ran on the model of the session
  that sent the task or on an alias, and an older Claude Code answered both with
  models two generations old without saying so; the supervisor, the senior of each
  task, was the smallest model of its team. A Claude Code older than 2.1.280 now
  refuses the model and says which version it needs. `sentinel attend --model`
  still names another.
- The supervisor holds the rules its QA has. It told an implementer to replace a test
  that could not reach a database with one that reads the SQL, and passed on the
  language Sentinel asks its own answers in as a requirement of the product. It is
  now told what the team delivers, how each thing about the running code is shown,
  and that it never tells a step to prove less than the task says.
- The team is told what the sandbox can do. Agents looked for a database with
  commands of their own, which have no way out to the network, and concluded that a
  migration could not be run. They are now told that a dependency the task needs (a
  test runner, a database that runs inside the test) is declared in the project's
  manifest, and that Sentinel installs it when the tests run.
- An implementer learns in its session which check failed. A result handed over with
  a failed check as its last one was taken and then sent back with no command and no
  output named, three times in a row on one task, which stopped for lack of
  progress. The result is now refused in the session, with the command, its exit
  code and the end of its output.
- The browser check does not fail a page for a request the page itself cancelled. A
  page that redirects a visitor who is not signed in answered correctly and failed
  the check, because the browser reports the request the redirect replaced as
  aborted. Such a request is counted in the check's report and does not fail it; a
  request that failed still does.

### Changed

- The server that `sentinel up` runs moves to Sentinel 9274402, with the fixes
  above.

## [0.15.20] - 2026-12-06

### Fixed

- What the adversarial QA says breaks reaches the implementer. It answers with
  findings and with the criteria it marks failed, and the reasons of a rejection were
  read from a field its answer does not have: a migration it rejected twice, each time
  because the migration was never run, stopped as rejected without a reason, and its
  implementer never heard why. A rejection's findings of severity critical, high or
  medium and its failed criteria now go back to the implementer.
- The adversarial QA's next pass checks what its last one rejected. Each pass started
  without the one before: a pass rejected tests that run copies of a page's logic, the
  implementer kept them, and the next pass called the same thing minor and approved.
  The pass after a rejection is now told what it said, and approves only when each
  point is fixed or shown to be wrong.

### Changed

- The server that `sentinel up` runs moves to Sentinel 02dd5b8, with both fixes above.

## [0.15.19] - 2026-12-05

### Fixed

- A task the user gives goes to Sentinel as they wrote it. Handed tasks with their
  acceptance criteria, the agent sent Sentinel a sentence or two, as the verify skill
  asked, and each task lost criteria that nobody then checked: a dossier was approved
  with no list of risks, the one thing its task asked for by name. The skill and the
  `task` of `sentinel_run_task` now say that a task the user gave goes whole, with
  every acceptance criterion, requirement and verification step word for word.
- Every requirement a task states reaches QA. The supervisor's lists became at most
  ten criteria, and the rest were dropped without anyone seeing it: a migration that
  had to run up and down on an empty database was approved with a test that only reads
  its SQL, because that requirement was the eleventh. Every item the supervisor lists
  is now a criterion.
- A test that reads the text of a file does not show what the code does when it runs.
  A migration and a dashboard were approved with tests that match their source text,
  and the dashboard showed the share of tasks done as a score. QA, the adversarial QA
  and the implementer are now told that a criterion about what the code does when it
  runs is met only when that code runs, and that when the repository cannot run it,
  that criterion fails with that as its reason.

### Changed

- The server that `sentinel up` runs moves to Sentinel 1b4c49f, with the last two
  fixes above.

## [0.15.18] - 2026-12-05

### Fixed

- A question a run asks the user is asked of the user. A run paused with a question
  (`needs_input`) for the person, and the agent that started it answered the question
  itself and resumed the run with that answer. The verify skill and the description
  of `sentinel_resume_run` now say that the question is the user's: the agent ends its
  turn asking it as Sentinel wrote it, and resumes with the user's answer.
- A change that restates what other files of the repository say (a summary, an
  index, a dossier) is checked against them. A dossier copied from a scope document
  what a later approval record of the same repository had changed, and left out
  decisions those records keep open; neither QA opened a file it cites. The QA, the
  adversarial QA and the implementer now read the files it cites and the decision or
  approval records that change them, and a contradiction or a list that leaves out
  one of them fails the change.
- The supervisor of a task is told that Sentinel refuses every write under a
  protected path, counted from the repository's root, a new folder included, and
  that nobody in the run can lift that. A supervisor read "do not touch migrations/"
  as allowing a new `migrations/` folder, the writes were refused twice, and the run
  stopped asking the user to lift the rule.

### Changed

- The server that `sentinel up` runs moves to Sentinel 9b1c5ab, with the last two
  fixes above.

## [0.15.17] - 2026-12-05

### Fixed

- The QA and the implementer of a code change get the guidance of their role again.
  Since every task runs under a verification contract, the first message gave the
  contract's lines in place of the role's: no QA was told that a test proves a
  criterion by what it asserts, and no implementer was told to work test-first. A QA
  marked "runs UP ... runs DOWN" as met beside its own note that the test did not run
  the migration. The contract's lines now come in addition to the role's guidance.
- A value the change shows a person as a fact (a source, a date, a score, a
  confidence) and that the code writes as a constant, or copies from an example in a
  design, fails the change. A dashboard showed a source, a date and a confidence
  copied from its design whatever the data said, and both QAs let it through.

### Changed

- The server that `sentinel up` runs moves to Sentinel 2bce151f, with the fixes above.

## [0.15.16] - 2026-12-05

### Fixed

- A subagent whose call waits for a session nobody answers wakes the agent that
  started it. An implementer consulted the task's supervisor while the agent that
  started it had ended its turn, nobody took the supervisor's session, and the run
  stopped 30 minutes later. When a call is still running after four minutes and
  another session of the same run waits for your agent, the answer lists that session
  and tells the subagent to end its turn with a line for its agent; the roles and the
  skills say to answer that session and then continue the subagent.
- An agent whose call Sentinel answers late still has its time to go on. Its 30
  minutes ran from the moment it placed the call, so a call that waited for another
  session left it none, and the run stopped while the subagent waited for that very
  answer. The wait now starts again when the answer is written.
- A call on a session that ended says so: Sentinel answers `relay_session_expired` or
  `relay_session_done`, and the roles stop. It answered `relay_session_not_yours`,
  which said the session was someone else's.

### Changed

- The server that `sentinel up` runs moves to Sentinel c5ac78ff, with the fixes above.

## [0.15.15] - 2026-12-02

### Fixed

- A task handed to Sentinel is not taken for a Sentinel plan. A request that said to
  use "my Claude plan" for its sessions started the plan skill, which asked for a plan
  id and ended with no run. The plugin's skills call the subscription "the user's
  Claude subscription"; the plan skill says it is not for one task and hands one it is
  given to the verify skill, which says it takes a task the user describes.

## [0.15.14] - 2026-12-02

### Fixed

- A session's calls send the token the session was opened with. A subagent copied
  its 43-character token with one character missing, Sentinel answered that the
  session was not its own, the subagent stopped as its role says, and the run waited
  out the session for 30 minutes. The command keeps the token of each session it
  opens; the token a call gives is used only for a session opened elsewhere, and
  `token` is no longer required.

## [0.15.13] - 2026-12-02

### Fixed

- `sentinel resume` continues a run on whoever answered it. A run answered by your
  coding agent that stopped was resumed on Sentinel's own model, and with no model
  set up it ended in 40 seconds with "no_eligible_model". It now waits for your
  agent again, with the supervisor when the run had one.
- A run that stops because your agent did not answer a session in 30 minutes says
  that the run kept its work and how to continue it. It said to send the change
  again, and named the review when the session was the implementer's.
- When a subagent stops in the middle of a session (it failed on an error of its
  model's API), the plugin's skills start another for the same session, and a subagent
  that finds the session taken, or given to another, stops. The session waited 30
  minutes for its first subagent until it expired. The runtime now hands a session
  quiet for five minutes, with no call running, to the next subagent.

### Changed

- The server that `sentinel up` runs moves to Sentinel a2f06726, with the fixes
  above. Its images carry their license at `/usr/share/licenses/sentinel/LICENSE`
  and in the `org.opencontainers.image.licenses` label, and are published without
  the build's provenance, which carried the details of the commits that built them.
  The browser image is pinned by the digest of its index for linux/amd64 and
  linux/arm64.

## [0.15.12] - 2026-12-02

### Added

- `sentinel uninstall --yes` removes Sentinel from this machine: its containers,
  volumes and networks in Docker, Live View's included, its folder with the data and
  the secrets, and the sign-in of this command. There was no way to: a reinstall
  needed each of them removed by hand. Without `--yes` it removes nothing and says
  how to keep a copy first.

### Changed

- The README, the roadmap and "How it works" say what is open source and what is free
  to run, as it is today: the command and the plugin are Apache-2.0, and the runtime
  runs from public images at no cost, with its source not published. They said the
  open edition was Apache-2.0 as a whole.
- The README describes what runs today: Sentinel in Docker on your own computer, with
  your coding agent sending it work, how to start and what it needs. It opened with
  "the rest of this page is the planned design", and showed a runtime installed on a
  server over ssh, which is not finished.

## [0.15.11] - 2026-12-02

### Fixed

- A run that stopped can be continued on your coding agent. `sentinel resume` takes
  `--qa-by-agent` and `--supervisor-by-agent`, and the new tool `sentinel_resume_run`
  lets the agent do it. A run does not inherit who answered the one it continues: on
  a Sentinel with no model of its own, the run that continued one answered by the
  agent ended at once with "inference gateway request failed (no_eligible_model)",
  and the agent, with no tool for it, told its user to send the task again.

## [0.15.10] - 2026-12-02

### Fixed

- A subagent that asks its supervisor is answered at once. `sentinel mcp` answered
  one call at a time, and one agent starts several subagents on it: the call of an
  implementer that waited for its supervisor kept the supervisor's own calls behind it
  until it gave up, four minutes later, and then again. The calls that can wait now
  run beside the others; the calls of one session keep their order.
- The agent that sends a run stays until it ends. `sentinel_run_status` and
  `sentinel_waiting_sessions` take `wait`: they answer when the run ends or a new
  session waits for the agent, and after about 50 seconds otherwise, and the skills of
  the plugin ask for it. They said "about once a minute", which an agent has no way to
  do: one asked 70 times in the 11 minutes of a run, and three of five ended their
  turn while their run was going.
- `sentinel logout` names the file it removed. On Windows, when the only sign-in was
  one written before 0.15.9, it named the file of the home folder, which did not exist.

## [0.15.9] - 2026-12-02

### Fixed

- On Windows, the sign-in of `sentinel login` is kept in `.sentinel` in your home
  folder, beside the installation `sentinel up` keeps there. A desktop app installed
  from the Microsoft Store gives the processes it starts a private copy of `%AppData%`:
  when an agent of such an app signed in, the key was written there and your own
  terminal answered that it needed a sign-in. A sign-in written before is still read,
  and `sentinel logout` removes both.
- `sentinel run` and `sentinel verify` say where to add a repository that Sentinel does
  not have. The first task sent to a new installation was answered with an error that
  said neither what to do nor where; it now names the repository and the page of the
  panel that adds it. The install guide has that step.
- A session call that names both a tool and a call number is told which to leave out,
  and the instructions of every role say that a new call takes no call number. Two
  adversarial QAs numbered their own calls: one sent the same refused request eight
  times, and the other never got a tool to run, so its run waited for an answer that
  did not come.
- `sentinel agents` leaves a Claude Code that has the Sentinel plugin as it is. The
  install guide's own steps gave Claude Code the same server twice, under two names;
  the guide now installs the plugin first.

### Changed

- The install guide says that Claude Code can answer the QA and the adversarial QA on
  the plan you already use, with no key.

## [0.15.8] - 2026-12-02

### Fixed

- A request your coding agent gets wrong is told what was wrong with it. A request for
  a preview's logs or for a browser action that lacked a field, or carried one too
  many, got back only an error code, and the agent went on guessing. One QA sent ten
  forms of the same request, and no session ever read a log. The answer now names the
  field and says what that action takes, and the two tools say it up front.
- A browser request that lacks a field is no longer reported as a browser failure, and
  the browser is not started for it.
- The supervisor's instructions to a step say when they were cut. A long message was
  cut at 4,000 characters in the middle of a word, and the step took what it got for
  its whole instructions. A cut message now ends by saying that there was more, and
  the supervisor is told the limit.

## [0.15.7] - 2026-12-01

### Fixed

- A task your coding agent works on keeps its work when it runs out of time. When the
  agent had not answered a step by the time the task had to stop, the task waited past
  its time limit. The task was then cut off without saving anything, so continuing it
  started again from the beginning, even after its QA had approved the change. The
  task now stops waiting at its time limit, pauses with its work saved, and continues
  from there.
- The reviewer that tries to break a change no longer gets the QA's account of its
  browser check cut mid-word. A long criterion used to leave little room for what the
  QA saw. The criterion and the QA's account are now limited separately. Each is cut
  at a word, and a cut is marked with "…".

## [0.15.6] - 2026-12-01

### Fixed

- A frontend task that asks for a check in the browser can reach its pull request. The
  QA checks the change in its browser, but the reviewer that tries to break the change
  has no browser. Until now it saw nothing of that check, so it failed that criterion
  on any change. It now gets Sentinel's record of the QA's browser actions on that exact
  change, next to the QA's account of what each screenshot showed.

## [0.15.5] - 2026-12-01

### Fixed

- A preview of a dev server opens. A dev server builds a page the first time someone
  asks for it, and every preview starts cold. With the sandbox's limits, a Next.js
  app took 18 to 24 seconds to answer its first page in a bare container. Inside a
  preview it took longer than 30 seconds, which is when the preview gave up. The
  preview now waits up to 120 seconds for the app's health path. A preview whose app
  never answers still fails, just later.

## [0.15.4] - 2026-12-01

### Added

- The agent can open a page in dark mode: the browser's `open` takes `color_scheme`,
  `light` or `dark`, which the page sees as the system's preference. An `open`
  without it is light, as every page was before. A QA can now check a change that
  makes a page follow the system's dark mode.

### Fixed

- A frontend task's browser opens. Before, every browser action of the task was
  refused: the browser lets the agent click at a point of the page wherever it lets
  it click an element, and the check that admits the browser did not count that
  extra action, so no task's policy matched it.

## [0.15.3] - 2026-12-01

### Added

- `sentinel run --frontend`, and `frontend: true` on `sentinel_run_task`, say a task
  is a change to a web frontend. Its implementer and QA then get a preview of the
  app and a browser to check it in. A task sent without it gets neither, as before.
  The `verify` skill passes it for a frontend change.

### Fixed

- A frontend task gets its browser. Before, the browser refused to start for any task
  on this edition, because the task's policy was never stored where the browser
  checks it. The first task after the update stores it, once.
- A preview of an app that a workspace lists, such as `apps/web` in
  `pnpm-workspace.yaml` or in the `workspaces` field of `package.json`, installs from
  the workspace's root with the root's package manager and lockfile. Before, it
  installed in the app's own folder with npm and no lockfile, and failed.
- When a preview's health check gets a redirect, for example from `/` to `/login`,
  the agent is told to check the page the redirect points to instead.

## [0.15.2] - 2026-11-30

### Fixed

- QA can open in the browser an app that has registry dependencies. Before, a
  preview prepared with no network, so `pnpm install` or `npm ci` could not run and
  the preview failed before it started. Preparation now goes through the same package
  proxy as the build, which reaches only the package registries it allows. The
  preview server itself still runs with no network.
- A preview finds the package manager its project declares in `packageManager`. Its
  install and caches stay in the preview's own copy of the workspace, and the caches
  are removed once the install ends.

## [0.15.1] - 2026-11-30

### Fixed

- A task whose QA asks for a browser no longer fails for lack of one. The bundle now
  pins the browser's image; before, an installation had none. If the browser cannot
  start, the task now stops and says so.
- `sentinel up` downloads that browser. The worker starts it, not Compose, so
  `compose pull` left it out and the first task that needs a browser would have
  downloaded it in the middle of its run.
- A task that changes a JavaScript project's dependencies keeps a lockfile that matches
  them. When the install says the lockfile is out of date, Sentinel refreshes it with
  the project's package manager (npm, pnpm, Yarn 2 or later, or Bun), keeps it in the
  change, and installs again. A Yarn 1 lockfile is not refreshed.

### Security

- The `sentinel-brain` image carries the zlib fix for CVE-2026-85091.

## [0.15.0] - 2026-11-29

### Added

- A question that pauses a task can come with two to four answers, the recommended one
  first, that you pick with a click on the task's or the run's page. You can still
  write your own, and nothing resumes until you press the button. The question starts
  with what it asks.
- A task that stops because your ChatGPT plan reached its usage limit goes on by itself
  from its saved work: after half an hour, then after 1, 2, 4 and 8 hours, up to five
  times. Its run's page says until when it waits. After the fifth, you resume it.
- "Fix failing checks by itself", in Settings: when a check of a pull request Sentinel
  opened fails, Sentinel corrects it on the same branch, at most twice for each pull
  request, and then waits for you. It starts off.

### Changed

- The instructions of the plugin's subagents and skills live once, inside the
  `sentinel` binary, and the plugin's files are short stubs that fetch them when they
  start, through the new read-only MCP tool `sentinel_instructions` (`kind`, `name`,
  and `part` for long text). The plugin updates apart from the binary, so an old plugin
  no longer runs a newer Sentinel with stale instructions. An installed plugin from
  before keeps its full text and works as it did; a new plugin with an older
  `sentinel` says that `sentinel update` fixes it.
- When a task stops, its supervisor is told how its last step stopped, as one of a
  short fixed list, and the end of what that step wrote, so its account of the stop is
  about what happened.
- A lesson can only be one of Sentinel's fixed texts, so nothing written in a pull
  request, a diff or a comment becomes one, and at most 60 are listed or reach an
  agent.
- The server that `sentinel up` runs is Sentinel 0cf9a7f5.

### Fixed

- A plan that stopped on a failed task before 0.14.0 lets the tasks that do not depend
  on it go on from its next failure, as plans started since then do.

## [0.14.0] - 2026-11-29

### Added

- `sentinel attend` answers every session that waits for your agent with your own
  coding agent, in a terminal of its own, with no chat open: Claude Code (the default),
  Codex through its app-server, or with `--agent` one of the agents that speak the
  Agent Client Protocol (Copilot, Cursor, OpenCode, Grok, Qwen Code and others). The
  agent runs without a terminal on your plan, with Sentinel's MCP server and the
  plugin's instructions for the session's role, and its own configuration is not
  changed. It continues an agent that stopped before its session's
  end, leaves a session after three stops, and waits for your plan's limit to reset.
- An agent can attend Sentinel and answer the work its panel starts, not only the runs
  it sent: the MCP tool `sentinel_waiting_sessions`, which lists every session that
  waits for the agent, and the plugin skill `attend`. It needs the option "Your coding
  agent answers" turned on in the panel's Settings.
- The tasks of a plan of the Architect can be run with your agent's own subagents:
  the MCP tools `sentinel_plan_status` and `sentinel_plan_run` (with `qa_by_you` and
  `supervisor_by_you`) and the plugin skill `plan`. A task assigned to a person stays
  for the person to approve in the panel. A Sentinel older than this refuses the
  request.

### Changed

- The server that `sentinel up` runs is Sentinel fb9d30a7.
- A run your agent answers (`qa_by_you`, `--qa-by-agent`) can have its task's
  supervisor answered by your agent too: `supervisor_by_you` on `sentinel_run_task`,
  `--supervisor-by-agent` on `sentinel run`, and the new subagent
  `sentinel-supervisor`. Until now Sentinel called its own model for the supervisor
  in those runs. The plugin asks for it, starts its subagents in the background and
  keeps checking the run, because a session can consult the supervisor while it is
  being answered. An agent that does not ask for it, such as an older plugin, keeps
  Sentinel's model for the supervisor; so does an older Sentinel.
- A task that stopped after its QA approved the change continues after that QA when
  it is resumed, instead of running the QA again. It does so only for the change QA
  approved, on the commit it started from.
- On a small screen the bar at the bottom has a tab for the runs.
- A change QA approved is reviewed by one adversarial QA. The pairs of reviewers it
  replaced are gone, and with them the choice of a second reviewer's model in
  Settings.
- A task of a plan that fails, or that waits for your answer, stops only the tasks
  that depend on it; the rest of the plan runs. The plan stops when nothing else can
  move, and your retry, or the task's return to the backlog, starts it again. A
  failure of the credentials or of a policy still stops the whole plan.
- The QA runs the tests it writes in any language. In Rust, Java, PHP, Ruby, .NET,
  Elixir, Swift, Dart, or with a test command in `.sentinel.yaml`, the project's
  whole suite ran in their place and none of the QA's files did; the QA now names
  the command that runs them and where each file goes, beside the project's.
- A run that has written nothing in its log for 30 minutes says for how long, on its
  page, instead of showing the last thing it was doing.

### Fixed

- A session whose instructions, or a tool's answer, are long reaches your agent whole.
  `sentinel_session_open` and `sentinel_session_call` hand a long answer over in parts,
  which your agent asks for with `part`. Claude Code saves a large tool answer to a
  file and shows its first 2 KB; a subagent of the plugin has only those two tools and
  could not read the rest, so it worked from a fragment of its instructions or
  reported itself blocked.
- In a Node repository whose `test` script is not a test runner (a chain of
  validators, a linter), the tests QA writes of its own are run, with `node --test`
  after the project's install. They were handed to that script, which ignored them,
  and the run said they had passed.
- The tests QA writes are shown in the pull request in any language, with the output
  of running them. Only Python files were shown.
- The search the agents locate code with understands the regular expressions and
  globs it is described with. It answered "no matches" to `(a|b)`, to `a+` and to a
  glob such as `*.{js,ts}` over files that matched, and it searched `.git/`.
- A paused task of a plan, answered from its run's page, is answered through its
  plan. The answer started a run the plan did not follow: its work could be merged
  while the plan still showed the task stopped. `sentinel resume` of a run a plan
  started now says to answer it from the plan.
- A stopped task that names another task, such as `task-63`, shows the name whole.
  It was shown as `ta[REDACTED]`.
- `sentinel login --chatgpt` signs in and the server keeps the sign-in. It answered
  401 to the command, so the panel went on offering "Continue with ChatGPT".
- A ChatGPT plan lists its models and a task can use them. The server read the plan's
  list in another shape and left the plan with no model to choose, and it did not
  record that those models call tools, so every request of a task was refused.
- A request the plan refuses because it is overloaded is asked again. The task stopped
  on an unknown inference cost, with a provider that charges nothing.
- A task that stops because no model of the provider in use can take a request says
  so, and says to refresh the provider's models or choose another. It stopped on an
  unknown inference cost.

## [0.13.0] - 2026-11-26

### Added

- `sentinel resume --reply "<text>"` answers the question a run was paused with, or
  says what changes in the task. A run paused with a question prints it, with the
  command that answers it, where a blocked run prints its reason; `sentinel resume`
  without `--reply` on such a run prints the question and sends nothing. It needs a
  server that takes a reply: one that does not has the new run stopped at once.

### Changed

- The server that `sentinel up` runs is Sentinel 296443e1.
- A task has a supervisor. It prepares the task, answers a step that is stuck, hears why
  work was sent back, and pauses the task with a question when only you have what is
  missing. Its journal is on the run's page, where a paused run can also be answered.
- A change is checked by QA and then by an adversarial QA, which tries to break it.
- What bounds a task is its spending limit. A task that stops keeps its work and can be
  continued, and one that outlasts a stretch of work goes on by itself.
- The agent and QA can run commands of their own in the sandbox.
- When the Architect proposes an adjustment to a task of an approved plan, you confirm
  it on a card that shows the note. The note then prevails over the original request.
- `sentinel resume` continues toward the branch the stopped run targeted, on a server
  that keeps it. Before, without `--base` the new run's pull request targeted the
  default branch. `--base` with another branch than the one the run targeted is
  refused.
- The documentation describes a run with a supervisor, QA and adversarial QA, and says
  what bounds a run: its spending limit. It also says that the agent and QA can run
  commands of their own in the sandbox, and that a task that outlasts one stretch of
  work goes on by itself.
- `sentinel run` and `sentinel verify`, when they stop waiting for a run that is still
  going, print the command that follows it again: `sentinel watch <run id>`.
- `sentinel resume` no longer says which stops can be continued by listing them: a run
  can be continued whatever stopped it, except one a person stopped, one the
  organization's rules refused, and one that waits on its pull request.

### Fixed

- A command in the sandbox that took more than ten minutes was cut, and a project's
  tests that took longer were reported as a failed container. A command now has the
  time its task's stretch of work has left.
- A command of the agent's could not find the tools its image keeps outside the standard
  folders, such as `go` in a Go project.
- A round was sent back with nothing to fix when the last thing the agent ran, after
  its tests passed, was a command of its own that ended with an error.
- A QA approval that arrived incomplete stopped the task with a reason that read as a
  failed criterion. QA, the session that continues and the stopped task now say what
  was missing.

## [0.12.7] - 2026-11-25

### Changed

- The server that `sentinel up` runs is Sentinel 4eb45f6f.
- `sentinel resume` also continues a run that ended because a reviewer's verdict could
  not be used: QA had approved the change, one reviewer answered with an incomplete
  verdict, and the task ended blocked with its change written. The new run reviews it
  again from the work the run kept.

### Fixed

- A task is no longer blocked as a failure of the model provider or of the sandbox
  because of what its tests print. When your tests ran and failed, the failure goes back
  to the agent whatever they say. Before, words such as `unauthorized`, `HTTP 401`,
  `rate limit`, `permission denied` or `403 Forbidden` in the name or the message of a
  failing test were read as that kind of failure; a test named `...Unauthorized...`
  ended its task with "Automatic recovery is not allowed for this failure".
- When your tests do not finish in the sandbox's time, the agent now gets what they had
  printed until then, and a message that says so. Before it got only a timeout notice,
  with nothing to tell which test was waiting, and ran them again.

## [0.12.6] - 2026-11-25

### Changed

- The server that `sentinel up` runs is Sentinel 7f19905b.
- `sentinel resume` also continues a run that used up its rounds: one that ended because
  QA or the reviewers still turned the change down when no round was left. The new run
  starts from the work the run kept and from what was left to correct, with rounds
  again. Before, only a run that paused at its budget or its time limit could be
  resumed, and this one had to be done again from the start.

### Fixed

- A task that runs for more than an hour keeps its access to the model. Its permission
  lasted one hour while a task may run for 110 minutes, so the server refused its next
  call at minute 61 and the task ended blocked, saying "Reconcile unknown inference cost
  before more paid work".

## [0.12.5] - 2026-11-24

### Changed

- The server that `sentinel up` runs is Sentinel e74c2102.
- Sentinel's verdict is also the commit status `sentinel/verification`: of the commit a
  verification checked (success, failure, or error when it could not conclude) and of
  each commit Sentinel publishes. A branch rule can require it, which it cannot do with
  a comment.
- The section a correction round adds to its pull request ends with the `git revert`
  that undoes the round.
- QA and the reviewers are told that the tool calls of one response run together, as
  the implementer was. They made a single call in 70 % and 76 % of their turns.

### Fixed

- A change its reviewers reject goes back to the implementer with what they said, as
  one QA rejects does. The task ended there, with the change written, approved by QA
  and not delivered. If the budget is spent by then, the task pauses with what was left
  to correct, and `sentinel resume` goes on from it.
- A task its reviewers block says what the reviewer that rejected it said. It quoted
  the first reviewer of the pair, whichever of the two had rejected.
- A pull request whose checks GitHub did not start, as when the account's Actions
  budget has run out, ends the task blocked at once with what GitHub said. Sentinel
  took those checks for a failure of the change and paid the implementer to correct
  code nothing was wrong with.
- The page of a task blocked after QA approved the change says why it is blocked. Under
  "Blocked" it showed QA's approval and no reason, as happened with those checks.

## [0.12.4] - 2026-11-23

### Changed

- The server that `sentinel up` runs is Sentinel ee0f439b.
- The reviewers of a change run at the same time instead of one after another. In the
  task measured, the four of them took 10 minutes where their sessions add up to 25.
  `SENTINEL_REVIEWERS_SIDE_BY_SIDE=0` goes back to one after another.
- A task has 110 minutes on this machine, where it had 45.
- The implementer has 48 turns, where it had 28. It is told how many it has and when
  10 and 5 are left.
- Two tasks of a plan run at the same time only when the plan puts them in the same
  parallel group. A plan with no groups runs one task at a time; the automatic mode
  ran two, whatever files they changed.
- This machine runs as many tasks at once as its CPUs hold: one per CPU, less 15 %.
  It ran as many as fit in memory. The rest wait in line.

### Fixed

- A task that runs out of turns or of time keeps its work. It stops by itself five
  minutes before its time is up, saves what it wrote and a note for the session that
  continues it, and `sentinel resume` goes on from there. It ended blocked with nothing
  saved, once two seconds after it had opened its pull request.
- A session that continues an unfinished task gets the notes of the one before it, up
  to three times. It got a diff and read the same files again.
- The Go files a task writes are formatted with `gofmt` before QA sees them. A pull
  request failed its checks on formatting the implementer had no tool to fix.
- The board does not show as failed a task that is only waiting for another to end.

## [0.12.3] - 2026-11-23

### Changed

- The server that `sentinel up` runs is Sentinel 8d75fc11.
- The implementer and QA ask the model for medium reasoning effort, with the Claude
  models that accept the setting. Every other role keeps the model's default.

### Fixed

- With the Claude models that accept it, QA and the reviewers can only send a verdict
  that has all its parts and is about the criteria of the task. A verdict that says
  neither approved nor rejected is asked for again. It read as a rejection, and a
  change every check had passed could end blocked.
- A plan the Architect is writing does not end because two commands of one answer were
  wrong: both get the one correction a plan has.
- A long plan is no longer cut while the model is still answering. It failed with
  `plan_compiler_activity_failed`.
- When the pull request of an approved plan fails on something only a person can
  change in the repository, the task says what it is.

## [0.12.2] - 2026-11-23

### Changed

- The server that `sentinel up` runs is Sentinel 9fbe9940.

### Fixed

- In a Go repository, the tests QA writes are run. The command that ran them skipped
  their folder, so it answered with the project's own tests and QA spent its turns
  finding out why.
- When QA approves a change but leaves part of its verdict out, QA is asked again. The
  task went back to the implementer, which had nothing to change.
- When a reviewer approves a change but its verdict has a part too many or too few, the
  reviewer is asked to correct it. The task ended blocked.
- A task of a stopped run reads as stopped. It read "The processing activity failed:
  Cancelled".
- `sentinel run` and `sentinel verify` show what the run cost when its story was cut
  short by a stop or by the server's time limit. They printed $0.00: the story's own
  figure is written by the work that was cut.

## [0.12.1] - 2026-11-22

### Changed

- The server that `sentinel up` runs is Sentinel 0e7e6d62.

### Fixed

- A task on a Go repository whose `go.mod` asks for Go 1.26 no longer starts from a red
  base: the sandbox's Go is 1.26.11, it was 1.22.12. When a `go.mod` asks for a newer Go
  than the sandbox has, the task stops as a broken test environment; before, Sentinel
  started a repair of the repository.
- A stopped run no longer keeps its spinners or reads $0.00: its unfinished stories end
  as stopped, and the run shows what its model calls cost.
- A stop reaches the agent sooner: the worker's heartbeat, which brings the stop, is held
  back 10 seconds at most; it was 60, and the agent kept calling the model meanwhile.
- While a run is under way, its page shows the phase it is in, what it has spent and the
  attempt it is on. It read "Preparing the repository", "$0.00" and "0 of 5" until the
  story ended.
- "Sessions so far" lists each session's role, attempt and outcome.
- The live timeline shows the first run of the tests, and says when a run waits for
  another task, such as a Brain digest, to finish.
- A Brain digest that ended well no longer shows as rejected in the worker's log.

## [0.12.0] - 2026-11-22

### Added

- Where Docker has Kata Containers, each command of the agent can run in its own
  microVM: `sentinel up` says how to turn it on, and before starting Sentinel it checks
  with a test container that the runtime set in `.env` works. If it does not, that run
  uses runc and says why. See "Each command in its own microVM" in
  `docs/security-model.md`.

### Changed

- The server that `sentinel up` runs is Sentinel 6bc7ae7f, whose sandbox reaches the
  package proxy from inside a Kata microVM.

## [0.11.0] - 2026-11-22

### Added

- While you hold the agent from the run's "Live" tab, you can run commands in its
  sandbox, with the same rules as the agent's own, and click on the picture of its
  browser. When you give it back, the agent reads what you did before going on, and
  the pull request counts your commands and clicks.

### Changed

- The server that `sentinel up` runs is Sentinel 838f8ea9.

### Fixed

- `sentinel update` on Windows no longer fails with "Access is denied" when an editor still
  runs `sentinel mcp` from the binary an earlier update replaced: that binary is moved to a
  name of its own and removed by a later update.

## [0.10.0] - 2026-11-21

### Added

- From the run's "Live" tab you can pause the agent before its next step, for up to 15
  minutes, and give it back; the pull request says how long it was held.
- With `qa_by_you`, the fixes a run needs after its QA or checks send it back are made
  by your own agent too, through the new subagent `sentinel-implementer`: a run you
  send calls no model of Sentinel's. The signed attestation says so.
- `sentinel_verify_pull_request` now has Sentinel's reviewers check the pull request
  after its QA approves, as for a run, and its verdict and comment say what they found.

### Changed

- The server that `sentinel up` runs is Sentinel 22ab9ff4.

## [0.9.0] - 2026-11-21

### Added

- The run's "Live" tab in the panel shows the agent's terminal as it works.

### Fixed

- Verifying a pull request (`sentinel:verify-pr`) reaches GitHub through the `gh` session
  that `sentinel up` uses. Before, every verification stopped before reading the pull
  request.
- A pull request's verification checks its tests against the pull request's base, so a
  test that proves the change counts as such. Before, the differential always said
  `NO_NEW_TESTS`.
- The comment on the pull request counts the tests the QA wrote, and links the signed
  receipt only when the Sentinel has a public address. Before, it said "0 tests written"
  and printed an empty link.

### Changed

- The server that `sentinel up` runs is Sentinel c5af1277.

## [0.8.0] - 2026-11-20

### Added

- Live View on this machine: the Sentinel that `sentinel up` runs starts a repository's
  app in an isolated container and opens it in a tab of its own, at
  `http://lv-<name>.localhost:<port>`. `sentinel up` chooses a free port from 8421, keeps it
  as `SENTINEL_LIVE_VIEW_PORT` and says it. The app reaches the internet, never this
  machine, Sentinel or your network.

### Changed

- The server that `sentinel up` runs is Sentinel e5e46501: it serves Live View from this
  machine, with its own gateway on `127.0.0.1:<port>`.

## [0.7.2] - 2026-11-20

### Changed

- `sentinel update` checks who built the release as the installers do: with `gh` signed in,
  GitHub's attestation of the archive, before cosign. When the check fails, nothing is
  changed. Before, it only used cosign and said the signature was not checked without it.

## [0.7.1] - 2026-11-20

### Fixed

- `sentinel login` with no address signs in to the Sentinel that `sentinel up` installed on
  this machine, as the panel's setup guide says to do. Before, it asked for `--url`.

## [0.7.0] - 2026-11-20

### Added

- Your own coding agent can answer the QA and the reviewers of the runs it sends, on its
  own plan instead of a key: `qa_by_you` on `sentinel_verify_pull_request` and
  `sentinel_run_task` (`--qa-by-agent` on `sentinel verify` and `sentinel run`), the
  sessions waiting for it in `sentinel_run_status`, and the tools `sentinel_session_open`
  and `sentinel_session_call`. Sentinel still runs every tool in its sandbox and decides
  the verdict. The Claude Code plugin does it by itself with three subagents:
  `sentinel-qa`, `sentinel-reviewer-a` (Opus) and `sentinel-reviewer-b` (Sonnet). The
  signed attestation of such a run says your agent did the QA and the reviews.

### Changed

- The installers check who built the release without cosign: with `gh` signed in, they
  ask GitHub for the attestation of the archive that each release now carries. When the
  check fails, nothing is installed. A `gh` without a session is not asked; cosign still
  works as before, and `SENTINEL_REQUIRE_SIGNATURE=1` accepts either.
- The server that `sentinel up` runs is Sentinel 32fafe19: it takes the QA and the reviews
  from your own agent, and its first steps explain how to use Sentinel from a coding agent.

## [0.6.0] - 2026-11-20

### Added

- `sentinel agents` also adds Sentinel to the Claude desktop app, by editing its
  `claude_desktop_config.json` after a backup, as it does for Cursor. It finds the folder of the
  app from the Microsoft Store, of the other Windows installer and of macOS.
- `sentinel agents` also adds Sentinel to Codex when only the Codex or ChatGPT desktop app is
  installed, with no `codex` command: those apps read the same `~/.codex/config.toml`.
- A Claude Code plugin, `sentinel@chisu-sentinel`, in this repository's marketplace: the
  `sentinel mcp` server and three skills (`verify`, `verify-pr`, `runs`) that tell Claude Code
  when to send a change to Sentinel and how to follow it until its pull request.
- [INSTALL.md](INSTALL.md): the steps an AI agent follows when someone gives it this repository
  and asks it to install Sentinel; the README and AGENTS.md point to it.
- `sentinel mcp` has two more tools, `sentinel_list_repos` and `sentinel_brain`, so the agent can
  ask which repositories Sentinel has and what its Brain knows of one. They need a Sentinel
  that lets the key of `sentinel login` read them.
- Your own MCP servers: in Settings > External tools, the Sentinel that `sentinel up` runs
  takes any MCP server (on this machine, on your network or on the internet) and gives its
  tools to the agents a task's contract allows. Tools that may change data start off.
  Composio Connect works as one of them. See [docs/mcp-servers.md](docs/mcp-servers.md).
- `sentinel up` writes the key that signs each run's access to those tools, and adds it
  to an installation made before.

### Changed

- `sentinel agents` ends by saying what to do now: which agents have Sentinel, a few things to ask
  them in your own words, and Sentinel's tools. In Claude Code, `/mcp` lists them.
- `sentinel login --chatgpt` is one command: if this CLI has no sign-in yet and `sentinel up`
  installed Sentinel here, it signs in to that one first, approved in its panel, then
  continues with ChatGPT.
- `sentinel login --url` opens the approval page in the browser too.
- The server that `sentinel up` runs gives agents the MCP servers you add in Settings >
  External tools, lets the key of `sentinel login` read your repositories and the Brain, and
  carries containerd with the fix for CVE-2026-95839.

### Fixed

- `sentinel login --chatgpt` keeps the client OpenAI issued even when OpenAI refuses the code
  exchange, as OpenAI asks, and says what to check: lending a ChatGPT plan needs ChatGPT Plus
  or Pro on the chosen workspace. Signing in again then shows OpenAI's own reason instead of
  registering a new client each time.

## [0.5.0] - 2026-11-19

### Added

- `sentinel models add <name> <address>` lets the Sentinel on this machine use a model served
  here (Ollama, LM Studio, vLLM). `localhost` becomes `host.docker.internal`; plain HTTP is
  only for this machine or a private address. `sentinel models` lists them and
  `sentinel models remove <name>` removes one. It needs a Sentinel release with local models.
- `sentinel session` plans a change with the Architect of a Sentinel server in the
  terminal, then runs it as the mode says: `plan` (the default) runs nothing, `edit`
  asks before each task, `auto` runs every task. It needs a server that lets the
  sign-in of `sentinel login` talk to the Architect.

### Changed

- The server that `sentinel up` runs accepts models served on this machine, adds Groq,
  Mistral AI, Cerebras, Together AI and DeepInfra as model providers, lets you pick the
  model of the second reviewer, and lets `sentinel session` talk to its Architect.

## [0.4.0] - 2026-11-18

### Changed

- The server that `sentinel up` runs accepts `sentinel login --chatgpt`, learns only
  from lessons you approve, runs the checks a repository declares in `.sentinel.yaml`
  before it commits, and shows which runs are reviews of a plan you sent directly.

### Added

- `sentinel mcp` serves Sentinel's tools to a coding agent over MCP (stdio): verify a
  pull request, send a task with this working tree, follow a run, list runs and stop
  one. The agent writes with its own model and sign-in; Sentinel verifies and signs.
  In Claude Code: `claude mcp add --transport stdio sentinel -- sentinel mcp`.
- `sentinel agents` adds `sentinel mcp` to the coding agents it finds: Claude Code,
  Codex and Gemini CLI through their own command, Cursor by editing
  `~/.cursor/mcp.json` after keeping a copy. `--dry-run` changes nothing.
- `sentinel login --chatgpt` lets your Sentinel use your ChatGPT plan, through OpenAI's
  "Sign in with ChatGPT". The sign-in runs on this machine and goes to the Sentinel you
  are signed in to; no token is printed or kept here. It needs a Sentinel release with
  the ChatGPT plan.
- `sentinel run --from-claude-code` hands Sentinel the work a Claude Code session left
  in this folder, for example when Claude Code reached its limit. The task is what you
  asked in the newest session there, newest request first and at most 4000 characters;
  Claude's answers and the tools' output are never read. `--dry-run` shows it first.
- `sentinel agents` also adds to Claude Code (`~/.claude/settings.json`, after keeping a
  copy) a `StopFailure` hook for `rate_limit`: when Claude Code stops at its limit, a
  desktop notification suggests `sentinel run --from-claude-code`. The terminal must
  show OSC 9 notifications (Windows Terminal, iTerm2, ConEmu, WezTerm).
- `sentinel backup` and `sentinel restore --yes <backup>` back up and restore the Sentinel
  on this machine: its three databases as `pg_dump` custom dumps with a `SHA256SUMS`, the
  way central's own backups are made. A restore checks the sums before it stops anything.

## [0.3.4] - 2026-11-17

### Added

- `sentinel login --url <address>` signs in to a Sentinel server: an owner or admin
  approves the code it prints in the panel, and the command keeps an API key for you,
  readable by you only. `sentinel logout` forgets it. `SENTINEL_URL` and
  `SENTINEL_API_KEY` still win. It needs a server that supports it.
- `sentinel pull <run id>` fetches the pull request of a run into the local branch
  `sentinel/<run id>` and switches to it. It refuses uncommitted changes, and an
  existing branch only moves forward.
- `sentinel resume <run id>` continues a run that paused at its budget, from the work
  it kept if any, with `--budget` for the new limit. It needs a server that resumes runs.
- `sentinel stop --yes` stops every run of the server and refuses new ones until the
  owner allows them again in the panel. It needs a server that accepts it from an API
  key.
- `sentinel update` replaces the command with the latest release after the same checks
  as the installer; `--check` only says whether there is one.

### Changed

- The server that `sentinel up` runs accepts `sentinel login`, `sentinel resume` and
  `sentinel stop`, and its QA knows which part of a change is your local work. A run
  that paused at its budget before writing anything can be resumed too: the task
  starts again under the new budget.

### Fixed

- `sentinel run` no longer leaves out of the patch an edit of the same size made in
  the same instant as the last git command, which it could on a fast machine.

## [0.3.3] - 2026-11-17

### Added

- `sentinel run "<task>"` sends the task and a patch of your working tree to a Sentinel
  server, waits, and prints the pull request. It stops the run when the server did not
  take the patch, as a server without support for local work would do the task
  without it. `--dry-run` still sends nothing.
- The server that `sentinel up` runs accepts a task together with your uncommitted
  work, which `sentinel run` uses.
- A task that reaches its budget pauses instead of failing, and resumes with a larger
  limit or on another model.
- The owner can stop every run of the installation at once; only the owner allows runs
  again.
- Every change gets a security review and a scan for secrets and insecure code before it
  is approved.

### Changed

- The patch of a task is limited to 128 KiB, the limit of the server, and a changed
  file whose text is not UTF-8 is refused before anything is sent.
- The panel uses a side menu, also on a phone.
- A task that does not fit in the machine's memory waits for room instead of failing.

### Fixed

- `sentinel verify` accepts a server that queues the run, which answers `202 Accepted`
  instead of `201 Created`.
- Receipts are signed again. `sentinel up` wrote a signing key the server could not
  load, so every receipt showed as not signed; each `up` now replaces such a key and
  says so, keeping every other setting.
- The Brain works on one machine: it answered that the shared Brain was disabled.
- Architect plans move past their first step on one machine.
- An approved plan no longer waits forever for checks on a repository that has no
  workflow running on pull requests; merging the plan's pull request is still yours.
- A message to a failed, completed or cancelled plan is refused with a clear reason
  instead of leaving the Architect's turn open.


## [0.3.2] - 2026-11-15

### Added

- `sentinel setup <destination>` runs Sentinel on your server over ssh: it checks the
  server, installs the same release of `sentinel` there and runs `sentinel up` with the
  GitHub CLI session of this machine, passed on the standard input of `ssh`.
- `sentinel up --github-token-stdin` reads the GitHub token from the standard input,
  for a machine without the GitHub CLI.
- Sentinel follows its pull requests by asking GitHub once a minute, so merges and
  review comments reach the run without a webhook or a public address.
- Settings > Repositories can open Sentinel's pull requests as a bot. One click
  creates a private GitHub App on your account and you choose the repositories it
  may use; its pull requests come from `<app>[bot]`, so you can review and approve
  them. It is optional: without it, Sentinel keeps using your GitHub CLI session.

### Changed

- Settings shows the open edition and this installation where it used to show
  billing and a hosted machine, which do not exist in the open edition.
- Each model call asks only for the output the run's remaining budget can pay for,
  and a run stops before a call it cannot pay for instead of after it.

### Fixed

- Runs started on a local installation failed before they did any work: the worker
  could not reach the local model broker, and after that every run stopped at its
  first model call because the installation had no price list. Both work now.
- Runs use the model you choose in Settings > AI keys. Before, they always used
  the default model.

## [0.3.1] - 2026-11-14

### Fixed

- `sentinel up` no longer creates an empty `tenant-releases` folder next to the
  installation: the bundle stops mounting a folder the open edition never reads.
- When GitHub is not set up, the panel says to run `sentinel up` again with the GitHub
  CLI signed in, instead of pointing to a token setting that no longer exists.

## [0.3.0] - 2026-11-14

### Changed

- `sentinel up` needs the GitHub CLI signed in to github.com. Sentinel reaches GitHub
  with that session and with nothing else: `sentinel up` reads its token, keeps it in
  the installation's `.env`, reads it again on every run and prints the account.
  Without the GitHub CLI or a session, or with a session that cannot work on
  repositories, it stops and says what to run.
- The end-to-end workflow signs the GitHub CLI in before `sentinel up`, with a token
  kept as a repository secret. Without that secret it skips `sentinel up` and says so
  in a warning, instead of passing as if it had run.

## [0.2.3] - 2026-11-13

### Changed

- On Linux and macOS, the installer puts its folder on the `PATH` of new terminals,
  with one line in the startup file of your shell, and prints the line to use
  `sentinel` in the same terminal. `SENTINEL_NO_MODIFY_PATH=1` leaves the files alone.
- On Linux, when your user may not use Docker, `sentinel up` says so and gives the
  command that fixes it, instead of reporting that Docker is not running.

### Added

- An end-to-end workflow that installs `sentinel` with the one-line installer on a clean
  Ubuntu machine, runs `sentinel up`, signs in as the owner, and runs `sentinel down`
  and `up` again. On macOS it checks the install and a new terminal only: GitHub's macOS
  machines have no Docker that holds up through the image download.

## [0.2.2] - 2026-11-13

### Fixed

- The installers ask GitHub which release is the latest and download that tag. Right
  after a release, the address they used went on serving the previous one for minutes.

### Changed

- On Windows, the installer adds its folder to your user `PATH`, so `sentinel` works
  without any step of your own. `SENTINEL_NO_MODIFY_PATH=1` leaves the `PATH` alone.

## [0.2.1] - 2026-11-13

### Fixed

- `sentinel up` keeps its files in `.sentinel/local` in the home folder. On Windows it
  used a folder under `AppData`, which Docker Desktop did not see: the first `up`
  failed while starting the package proxy.

## [0.2.0] - 2026-11-13

### Added

- `sentinel up`: runs the open edition of Sentinel on this machine with Docker, and
  prints a link to sign in to its panel. `sentinel down` stops it and keeps its data.

### Changed

- `sentinel watch` prints each event of the run log as one short line: the time, who
  acted and what it did. `--raw` prints the log as the server gives it, one JSON
  event per line, as 0.1.0 did.

## [0.1.0] - 2026-11-13

The first release.

### Added

- `sentinel doctor`: checks git, the GitHub CLI and ssh on this machine.
- `sentinel doctor <destination>`: checks a server over ssh before installing on it.
- `sentinel run --dry-run "<task>"`: shows what a task would send from the current
  repository, and sends nothing.
- `sentinel verify <pull request>`: asks a Sentinel server to verify an existing pull
  request, waits, and prints the verdict. It reads `SENTINEL_URL` and
  `SENTINEL_API_KEY` from the environment.
- `sentinel runs`: lists the latest runs of a Sentinel server, as a table or as JSON.
- `sentinel watch <run id>`: follows a run until it ends, printing its status changes
  and the new lines of its log, and exits `0` only when the run completed.
- `sentinel cancel <run id>`: asks a Sentinel server to stop a run that is still going.
  It needs a server that accepts an API key for stopping a run.
- `sentinel version`.
- Installers for Linux, macOS (`scripts/install.sh`) and Windows
  (`scripts/install.ps1`), and a release workflow that builds one archive per system
  and signs their checksums.

### Changed

- The project is now the open edition of Sentinel: a command-line client and a runtime
  you install on your own server. The earlier design, a plugin with a local program
  and a hosted account, is withdrawn; nothing of it was released.
- The license is Apache-2.0 instead of MIT.
