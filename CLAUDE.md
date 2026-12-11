# agent-ci: for an AI assistant working in this clone

Read this first. It says what the repository is, what to read, and the rules of a session here. Everything you
need is in the repository: no earlier conversation is assumed.

## What this is

A reusable GitHub Actions workflow that reviews pull requests with a Claude model, and the two Go programs it
runs. Other repositories call it at a pinned commit, with their own secrets, on `pull_request_target`. A flaw
here matters in every repository that calls it, so its safeguards come before convenience.

The repository is **public**. Nothing private goes into a commit, a pull request or a comment: no machine name,
no address, nothing from a private repository.

## What to read

| To learn | Read |
|---|---|
| What the reviewer does, how a project calls it, why it is safe, the Claude Code pin, the layout | [README.md](README.md), top to "Layout" |
| How to change this repository: checks, what a change must keep, updates | [README.md, "Develop"](README.md#develop) |
| When and how a release is made | [README.md, "Releases"](README.md#releases) |
| Which versions get security fixes | [SECURITY.md](SECURITY.md) |
| What each job of CI holds | The header comments of `.github/workflows/*.yml` |

## Rules of a session

They hold unless the maintainer says otherwise in the session.

1. **The maintainer pushes, merges and tags.** You edit, run the checks and commit on a branch. You do not push,
   open or merge a pull request, tag, or write to any repository on GitHub. You hand over the commands
   ([README, "Handing over a pull request"](README.md#handing-over-a-pull-request)).
2. **No credential.** `gh` with the maintainer's own login is for reading (`gh pr view`, `gh pr checks`,
   `gh run view`). Public data is read without a credential.
3. **A branch, never `main`, never a detached HEAD:** a `git worktree` on a new branch from `origin/main`,
   removed when the commits are made, so the clone stays on `main` and clean.
4. **A test first.** A change of behaviour comes with a test that fails without it; run it and see it fail before
   you write the code.
5. **One commit for each part of a change, and one for each fix of a failing check.**
6. **Ask before a download.** A Go toolchain or a module that is not in the module cache, a linter's release:
   say what would be downloaded and wait. `go` fetches the toolchain `go.mod` names by itself when yours is
   older, so run `GOPROXY=off go test -race ./...` first: it downloads nothing, and fails if something is
   missing. Then ask.
7. **Never weaken a safeguard to make a change fit.** `tests/check-workflows.sh` pins the workflows' triggers,
   permissions, environment, checkouts and offline build. If a change needs one of its lines changed, stop and
   ask before making it: that is a change to the security model, and the maintainer's decision.
8. **Say what ran.** Name each check you ran and its result, and each one you did not run and why.

A comment in the code that cites "CLAUDE.md rule N" means shift2eu's `CLAUDE.md`, where the code came from, not
this file.

When something here and the code disagree, the code is right: say so, and correct this file in the same change.
