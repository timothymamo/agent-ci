# agent-ci

Reusable CI for agent projects: an AI reviewer for pull requests, as a GitHub Actions workflow that any
repository can call, in any language. The reviewer and everything it runs with live here; a project carries
one small caller workflow and no reviewer code.

It comes from [shift2eu](https://github.com/timothymamo/shift2eu) (commit `b0e66e5`), where it reviewed
that one repository. The issue, PRD and ADR numbers in the code's comments are shift2eu's.

## What it does

On each pull request into a project's default branch (`main` below), the reviewer:

1. reads the pull request (title, body, changed files, diff) through the GitHub API, as data;
2. asks a Claude model for findings, through the Claude Code CLI with no tools, on the maintainer's Claude
   subscription: one run for most pull requests, up to four for a large diff split at file boundaries, and one
   more try per run after an unusable answer. Its instructions are the project's `CLAUDE.md` and its
   `review-change` and `security-audit` skills, read from the project's base branch: each skill's
   `SKILL.md` and, where the project has one, the `PROJECT.md` beside it (the project's own rules for
   that skill);
3. posts one review as the reviewer GitHub App: `COMMENT`, or `REQUEST_CHANGES` when a finding is blocking
   and the project allows it. It never approves.

The review is advice for the maintainer. Do not make it a required check: a failed run (GitHub or the
model failing, the subscription's usage limit, an expired token) shows as a failing check, never as a
silent pass. Two cases end with a passing check and a review that says the change was not reviewed:

- a diff too large: over 1,200,000 bytes as GitHub returns it, or, once the golden files of `testdata`
  directories are left out, not splittable into at most four parts of 300,000 bytes;
- two unusable answers from the model in a row.

Drafts, pull requests from forks and pull requests into any branch but the default one are not reviewed;
each shows as a skipped check.

### Known limits

- **The scan knows a project's own host names only from the `own-hosts` input.** Besides the model's
  review, a fixed-rule scan reads the lines added to golden files that were left out of the diff, and
  lists what may be real data (account IDs, IP addresses, host names, key-like strings) under "Found in
  the files not reviewed". Example domains and cloud providers' own endpoints are allowed. A project's
  own domain is allowed only when the caller names it in `own-hosts`, and then exactly: `example.org`
  does not allow `www.example.org`, and no name below a listed one is allowed. Without the input, a
  golden file that holds the project's domain is listed on every pull request that adds such a line.

## Use it in a project

### 1. The caller workflow

Add this file to the project as `.github/workflows/ai-review.yml`, on `main`:

```yaml
name: AI review

on:
  pull_request_target:
    types: [opened, reopened, ready_for_review, synchronize]
    branches: [main]

permissions: {}

jobs:
  review:
    permissions:
      contents: read
      pull-requests: read
    uses: timothymamo/agent-ci/.github/workflows/ai-review.yml@<COMMIT SHA OF THE TAG> # v0.2.2
    with:
      request-changes: false
      # The project's own host names, if its golden files show any; leave the line out otherwise.
      own-hosts: example.org www.example.org
    secrets:
      AI_REVIEWER_APP_CLIENT_ID: ${{ secrets.AI_REVIEWER_APP_CLIENT_ID }}
      AI_REVIEWER_APP_PRIVATE_KEY: ${{ secrets.AI_REVIEWER_APP_PRIVATE_KEY }}
      CLAUDE_CODE_OAUTH_TOKEN: ${{ secrets.CLAUDE_CODE_OAUTH_TOKEN }}
```

Every line matters:

- **`branches: [main]`** names the project's default branch; change it if the project's is not `main`.
  The called job reviews pull requests into the default branch only, whatever this line says.
- **`pull_request_target`**, not `pull_request`. It runs `main`'s copy of this file whatever the pull
  request changes, and it is the only event under which the review runs: on any other event the called
  job is skipped.
- **The commit SHA**, with the tag in a comment. Replace `<COMMIT SHA OF THE TAG>` with the 40-character
  commit of an agent-ci release (`git ls-remote https://github.com/timothymamo/agent-ci 'refs/tags/v0.2.2^{}'`,
  or without `^{}` when that prints nothing). Renovate then moves the SHA and the comment together. Never
  call it by a branch or a tag alone.
- **`permissions`** on the job: exactly `contents: read` and `pull-requests: read`. A called workflow can
  only lower what its caller grants, and the called job asks for these two. With less, the run fails
  before it starts.
- **`secrets`**, passed by name. See [how the secrets reach the job](#how-the-secrets-reach-the-job).
- **No `concurrency` and no `environment`** on the caller's job, and it needs no `if`. The called job sets
  all three itself.

Inputs:

| Input | Type | Default | Meaning |
|---|---|---|---|
| `model` | string | `""` | The Anthropic model's name, passed to the Claude Code CLI's `--model`: letters, digits, `.` and `-` only, starting with a letter or digit, at most 64 characters (so no `[1m]` suffix). Empty is the reviewer's default, `claude-sonnet-5-5`. The job's log names the model asked. |
| `own-hosts` | string | `""` | The project's own host names, separated by spaces, for example `example.org www.example.org`. The scan of the golden files left out of a review allows each exactly. At most 16 names; no wildcard, scheme, port or path. A value that is no host name fails the run. |
| `request-changes` | boolean | `false` | `true` posts a review with a blocking finding as `REQUEST_CHANGES`. `false` posts every review as `COMMENT`. |

### 2. The `ai-review` environment and its secrets

Create an environment named exactly `ai-review` in the project (Settings, Environments):

- **Deployment branches:** selected branches, `main` only. This is what keeps the secrets from any
  workflow run that is not `main`'s copy of the caller.
- **Environment secrets:**

| Secret | What it is |
|---|---|
| `AI_REVIEWER_APP_CLIENT_ID` | The reviewer GitHub App's client ID (`Iv23…`), not its numeric App ID. |
| `AI_REVIEWER_APP_PRIVATE_KEY` | A private key of that App (the whole `.pem` text). |
| `CLAUDE_CODE_OAUTH_TOKEN` | The maintainer's Claude subscription token, from `claude setup-token`. |

Set them in the environment only, not also as repository or organization secrets: the environment's
branch rule is what guards them.

The review never uses an Anthropic API key. The workflow passes none, and the reviewer refuses to run if
`ANTHROPIC_API_KEY` is in its step's environment, since Claude Code would then bill the API instead of the
subscription. A secret of that name elsewhere in the project does not reach the review.

The workflow reads no variable. To switch `request-changes` without a commit, set a repository variable
and pass `request-changes: ${{ vars.AI_REVIEW_REQUEST_CHANGES == 'true' }}`.

### 3. The reviewer GitHub App

A GitHub App of your own, installed on the project, with exactly these repository permissions:

- **Pull requests: Read and write** (to post its reviews and dismiss its own earlier change requests);
- **Contents: Read**.

The job mints a token for the project's repository alone, with those two permissions, and GitHub revokes
it when the job ends.

### 4. Files the project needs on `main`

The reviewer reads its instructions from the project's base branch and fails without any of them:

- `CLAUDE.md`
- `.claude/skills/review-change/SKILL.md`
- `.claude/skills/security-audit/SKILL.md`

### 5. Repository settings

- **A public project must allow `pull_request_target` for the caller.** GitHub blocks that event on
  public repositories by default. The run then ends as a startup failure with no job, and the error
  "GitHub restricts `pull_request_target` on public repositories by default". Create an Actions policy
  (Settings, Actions, Policies) that is active, targets `.github/workflows/ai-review.yml` only and allows
  the one event, or with the API:

  ```bash
  gh api -X POST repos/OWNER/PROJECT/actions/policies -H "X-GitHub-Api-Version: 2026-03-10" --input - <<'EOF'
  {
    "name": "AI review may run on pull_request_target",
    "enforcement": "active",
    "conditions": {"workflow_path": {"include": [".github/workflows/ai-review.yml"], "exclude": []}},
    "rules": [{"type": "restrict_action_events", "parameters": {"allowed_events": ["pull_request_target"]}}]
  }
  EOF
  ```

  With this policy alone a public project's review started (tried on 2026-12-07); the call into
  agent-ci needed no `workflow_call` in the list. Whether the default still blocks the event for the
  project's other workflows once this policy exists was not tried. Why the event is safe here:
  [projects never run agent-ci's code from their own branch](#projects-never-run-agent-cis-code-from-their-own-branch).
  Private repositories are not under the default
  ([GitHub's documentation](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target#default-policy-for-pull_request_target)).
- The workflow needs github.com. It finds its own commit through `job.workflow_repository` and
  `job.workflow_sha`, which GitHub Enterprise Server does not have; there the job's first step fails.
- agent-ci is public, so a public or private project can call it. A private project needs a GitHub plan
  that has environments (with their secrets and branch rule) for private repositories; public
  repositories have them on every plan.
- If the project restricts which actions and reusable workflows may run (Settings, Actions, General),
  allow `timothymamo/agent-ci` and the three actions the called job uses: `actions/checkout`,
  `actions/setup-go` and `actions/create-github-app-token`. (Not confirmed against a restricted project
  yet.)
- The check appears as **review / AI review**.

## How the secrets reach the job

A called workflow's job runs in the caller's repository. The `github` context, the environment and the
secrets are the project's; agent-ci holds no secret of any project.

- The called job names the environment (`environment: ai-review`). The caller's job cannot: GitHub does
  not allow `environment` on a job that calls a reusable workflow.
- The caller must still pass each secret by name, as in the workflow above. Passing by name works even
  though the secret exists only in the environment: because the called job names the environment, each
  name resolves to the environment's secret.
- A secret that the caller does not pass is an empty string in the called job, with no error from GitHub.
  The called workflow marks all three `required`, so leaving one out of `secrets:` fails the run. That
  check is only on the name: a secret that is passed but not set in the environment fails later, at the
  step that mints the App's token or at the reviewer's own check.
- The environment's deployment-branch rule is checked against the run's ref. Under `pull_request_target`
  that is `main`, so the job gets the secrets. A caller on `pull_request` runs on the pull request's
  merge ref: the called job is skipped before it asks for the environment.

This is GitHub's documented behaviour
([Reuse workflows](https://docs.github.com/en/actions/how-tos/reuse-automations/reuse-workflows)). A trial
project confirmed the main path on 2026-12-07: with the three secrets set in the environment only and
passed by name, the called job found its own commit, minted the App's token and posted a review. The
cases of a secret left out or not set were not tried.

## Projects never run agent-ci's code from their own branch

The reviewer holds a token that can post reviews and a subscription token, so a pull request must not be
able to change what runs with them. Three rules keep that true:

1. **The reviewer comes from agent-ci, at the pinned commit.** The called job checks out agent-ci at the
   commit of the workflow file the caller named (`job.workflow_sha`), builds `ci/aireview` from it, and
   reads the Claude Code pin and the install script from it. Nothing of the reviewer is read from the
   project. The build runs with `GOPROXY=off` and `GOTOOLCHAIN=local`: it downloads nothing.
2. **The project is checked out at its base branch only, as data.** The second checkout names no ref, so
   under `pull_request_target` it is `main`. From it the reviewer reads `CLAUDE.md`, the two skills
   and each skill's `PROJECT.md` when there is one, and nothing there is built or run. A pull request that edits them is reviewed by `main`'s versions.
3. **The pull request is never checked out.** It reaches the model as text, through the API. The model
   has no tools: it runs no command and reads no file.

So a project's pull request can change neither the reviewer, nor the CLI it runs, nor its instructions.
What can change them is a merge to the project's `main` (the caller and the instructions) or a new
agent-ci commit that the project's maintainer chose to pin.

## The Claude Code pin

`.github/claude-code.yaml` pins the Claude Code CLI the review installs: an exact version of the
`linux-x64` platform package and the npm `sha512` integrity of its tarball.
`.github/scripts/install-claude-code.sh` downloads the tarball with `npm pack` (no install script runs),
compares it with the pinned integrity, and only then extracts the one binary.

Projects carry no pin. They get a new CLI when they move to a newer agent-ci commit.

The **Claude Code pin** workflow runs on every pull request here, so it can be a required check, and asks the
npm registry only when the pull request changes the pin or what reads it. It also checks on pushes to `main`
that touch those paths, and once a day. Renovate bumps the version but cannot bump the integrity; replace it
by hand in the same pull request:

```sh
npm view @anthropic-ai/claude-code-linux-x64@<version> dist.integrity
```

## Layout

| Path | What it is |
|---|---|
| `ci/aireview` | The reviewer: reads the pull request, asks the model, posts the review. |
| `ci/claudecodepin` | The pin check: compares the pin file with the npm registry. |
| `ci/internal/claudecode` | The reviewer's launcher: runs the CLI with a fixed, minimal environment and gates its tools. |
| `.github/workflows/ai-review.yml` | The reusable workflow projects call. |
| `.github/workflows/claude-code-pin.yml` | The pin check, for this repository only. |
| `.github/workflows/ci.yml` | This repository's own checks. |
| `tests/check-workflows.sh` | Text checks of the workflows' safeguards. |
| `CLAUDE.md` | The rules of an AI assistant's session in this repository. |

The programs import the Go standard library only (golangci-lint's `depguard` rule holds that); the tests
also use `go-cmp`.

## Develop

A change is a pull request into `main`, squash-merged by the maintainer. The ruleset on `main` requires the pull
request and no check, so nothing stops a merge with a failing check: merge only when every check is green. An AI
assistant working here reads [CLAUDE.md](CLAUDE.md) first.

### Checks

```sh
go vet ./...
go test -race ./...
tests/check-workflows.sh
```

The tests fake GitHub, the npm registry and the Claude Code CLI; none reaches the network. If your Go is older
than `go.mod`'s, `go` fetches that toolchain by itself: an assistant asks first. `GOPROXY=off` makes every
command fail instead of downloading, and passes once the toolchain and the modules are in the module cache.

CI runs six checks on a pull request, at the versions the workflows pin: the five jobs of
[ci.yml](.github/workflows/ci.yml), and [claude-code-pin.yml](.github/workflows/claude-code-pin.yml).

| Check | What it holds | Locally |
|---|---|---|
| Test | `go vet`, `go test -race` | The commands above |
| Build the reviewer offline | The reviewer builds as the reusable workflow builds it: no download, and the Go of `go.mod` | `GOFLAGS=-mod=readonly GOPROXY=off GOTOOLCHAIN=local go build -trimpath -o /dev/null ./ci/aireview` (needs exactly `go.mod`'s Go installed) |
| Lint | golangci-lint with [.golangci.yml](.golangci.yml): the programs import the standard library only, the tests also `go-cmp` | `golangci-lint run ./...` |
| Lint shell scripts and workflows | shellcheck, actionlint, `tests/check-workflows.sh` | `git ls-files -z -- '*.sh' \| xargs -0 shellcheck`, `actionlint -pyflakes= .github/workflows/*.yml`, `tests/check-workflows.sh` |
| govulncheck | No known vulnerability the programs reach, in a module or in the standard library of `go.mod`'s Go | `govulncheck ./...`, run with that Go |
| Claude Code pin | The pinned integrity is the npm registry's ([The Claude Code pin](#the-claude-code-pin)) | CI: it asks the npm registry |

A check you cannot run locally is CI's: say so in the pull request. The tools' versions are in `ci.yml`; a
local one of another version can disagree with CI, and CI decides.

### What a change must keep

- **A test first.** A change of behaviour comes with a test that fails without it.
- **The standard library only** in the two programs. A new dependency is a decision, not a convenience: every
  project's review would build it.
- **The pull request is data.** The reviewer's instructions (`CLAUDE.md`, the two skills and their `PROJECT.md`)
  come from the base branch's checkout; nothing of the pull request is checked out, built or run, and the model
  has no tools.
- **Values reach a script through `env:`**, never through an expression inside `run:`.
- **Fail closed.** A setting that cannot be read as what it must be stops the run; it is never taken for empty.
- **The safeguards `tests/check-workflows.sh` pins** (the trigger, the permissions, the environment, the
  checkouts, the offline build). A change that needs one of its lines changed changes the security model: stop
  and ask the maintainer before making it. If they decide for it, the pull request's body says so in its first
  sentence.

Where each is held: the workflows' text in `tests/check-workflows.sh`; the standard-library rule in
`.golangci.yml`; the CLI's tools, environment and permission mode in `ci/internal/claudecode`'s tests; the
settings failing closed in `ci/aireview/internal/review/settings_test.go`; what is posted and what is escaped in
`render_test.go`, `hardening_test.go` and `ci/aireview/main_test.go`.

**A new input** goes through these places, in one pull request. `own-hosts` is the example to follow
(`git log --grep own-hosts`):

1. The `workflow_call` input in [ai-review.yml](.github/workflows/ai-review.yml), and a line in the review
   step's `env:`, named `AI_REVIEW_<NAME>`. The step's comment counts the inputs: correct it.
2. `Settings` in `ci/aireview/internal/review/settings.go`: the constant for the variable's name, the field, the
   validation (a bad value is an error wrapping `ErrSettings`, never an empty value), and `String()`, which the
   job's log prints.
3. From `Settings` to where it is used: `ci/aireview/main.go` hands it to `review.Config` (`run.go`).
4. The tests, first: `settings_test.go` for the reading and the refusals, and the test file of the code that
   uses the value.
5. The Inputs table in ["The caller workflow"](#1-the-caller-workflow), and the caller example when a project
   would normally set it.
6. A release ([below](#releases)), with the example's tag moved to it.

The issue, PRD and ADR numbers in the code's comments are shift2eu's, where the code came from, and so is every
"CLAUDE.md rule N" a comment cites: it means shift2eu's `CLAUDE.md`, not this repository's. They are history: a
new comment needs none.

### Updates

Renovate ([renovate.json5](.github/renovate.json5)) opens pull requests at night, and one for a known
vulnerability at any time. It never merges.

| The pull request | Before merging |
|---|---|
| GitHub Actions, Go modules, a linter or another tool `ci.yml` pins | Every check green |
| Go toolchain (`go.mod`'s `go` line, the one place the Go version is named) | Every check green. Then make a release: every caller's review builds the reviewer with that Go |
| shellcheck | Its body says what to compare |
| Claude Code | Replace the integrity by hand in the same pull request ([The Claude Code pin](#the-claude-code-pin)), and check that the CLI still accepts every flag `ci/internal/claudecode/cli.go` passes (the pull request's body says how). Then make a release: callers get the new CLI only from a newer commit |

A fix on Renovate's branch is a commit added to that branch: Renovate leaves a branch alone once someone else
has committed to it.

**govulncheck fails on `main` and on every pull request** when the pinned Go has a standard-library vulnerability
the programs reach. It is no fault of the pull request it shows on. The fix is the Go toolchain update, in a pull
request of its own, merged first: Renovate's if it is open, otherwise the `go` line of `go.mod` changed by hand.
The other pull request is then brought up to date with `main`, which runs its checks again.

### Handing over a pull request

An assistant ends its work with the commands for the maintainer, the branch switch first, and says which checks
it ran and which it left to CI. `~/agent-ci` in the blocks below is the clone: where the maintainer keeps it in
another folder, the commands name that folder.

```sh
cd ~/agent-ci
git switch fix/what-it-fixes
git push -u origin fix/what-it-fixes
gh pr create --draft --base main --head fix/what-it-fixes \
  --title "fix(scope): what changed" \
  --body "What changed and why, in a few sentences."
gh pr checks --watch && gh pr ready && \
  gh pr merge --squash --delete-branch --subject "fix(scope): what changed"
git switch main && git pull --ff-only
git log --oneline -1
```

The `&&` chain stops before the merge when a check fails. Subjects are conventional commits:
`feat`, `fix`, `docs`, `ci`, `chore`, with the program or area as the scope.

For a commit added to a pull request that exists (Renovate's, say), with its number and branch:

```sh
cd ~/agent-ci
pr=12 branch=renovate/go-toolchain
git switch "$branch"
git push origin "$branch"
gh pr checks "$pr" --watch && gh pr merge "$pr" --squash --delete-branch
git switch main && git pull --ff-only
```

## Releases

Releases are tags, made by hand by the maintainer. A project pins the tag's commit SHA, with the tag in a
comment. There is no `v0`-style moving tag, and a tag is never moved or deleted: a caller's pin must keep meaning
the same commit.

**When.** After a merged change to anything a caller runs: `ci/aireview`, `ci/internal/claudecode`,
`.github/workflows/ai-review.yml`, `.github/claude-code.yaml`, `.github/scripts/install-claude-code.sh`, `go.mod`
or `go.sum`. A change to `ci.yml`, the tests, the documents or comments alone needs none.

**Which version.** The newest tag is `git tag --sort=-v:refname | head -1`. While the major version is 0: the
next minor number for a new input or a change in what the reviewer does, the next patch number for a fix or an
update. Only the newest tag gets security fixes ([SECURITY.md](SECURITY.md)).

**Before the tag.** The caller example in ["The caller workflow"](#1-the-caller-workflow) and the `git ls-remote`
line under it name the new tag: change them in the pull request that needs the release, or in a small one of
their own if that was merged without it. Both workflows are green on `main`.

```sh
cd ~/agent-ci
git switch main && git pull --ff-only
gh run list --branch main --limit 4                    # expect: CI and Claude Code pin, completed  success
tag=v0.3.0                                             # an example: the version this release gets
git tag -a "$tag" -m "agent-ci $tag: what changed, in one line"
git push origin "$tag"
gh release create "$tag" --verify-tag --title "$tag" --notes "What changed for a caller, in a sentence or two."
git rev-parse "$tag^{commit}"                          # the SHA callers pin
```

`gh release create` needs a login that may write releases here. `--verify-tag` makes it fail, instead of making a
tag of its own, when the tag was not pushed. Check that both exist afterwards: a tag without a release still
works for callers, but the Releases page is where a reader looks.

**After the tag.** Nothing changes for a caller until its pin moves: by its Renovate, which moves the SHA and the
tag together when its configuration says so, or by hand
(`git ls-remote https://github.com/timothymamo/agent-ci "refs/tags/$tag^{}"`). A template that renders callers
moves its own pin the same way.

## License

[Apache-2.0](LICENSE). To report a vulnerability, see [SECURITY.md](SECURITY.md).
