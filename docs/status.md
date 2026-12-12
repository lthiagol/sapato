# How work is done


The orchestrator (the main Claude session) designs the work, writes `docs/tasks/NN-*.md` and amends `docs/spec.md` first. Then it runs the build/review loop in herdr. Each project gets its own herdr workspace, named after the project.

- **Builders:** `claude --model claude-haiku-5-5 --effort high --permission-mode auto`. Use a fresh builder every cycle.
- **Reviewer:** `claude --model claude-opus-5-5 --effort medium --permission-mode auto`. Use one reviewer per task, kept across that task's cycles.
- **Cycle notes:** builders and reviewers keep scratch notes under `.work/` (gitignored).
- **Cycle cap:** at most 5 cycles per task. If a task isn't approved after 5, escalate to the user.
- **Before committing:**
  - The orchestrator smoke-tests the real TUI in a split pane, using `make run`.
  - It then commits once per approved task and closes the builder and reviewer tabs.
  - Each task commit removes its item from `TODO.md` and adds an entry to `CHANGELOG.md`.
- **Never touch the real agent dirs or `~/.config/sapato`.** The user has neither a sapato config nor a vault yet.
