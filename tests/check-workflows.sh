#!/usr/bin/env bash
# Text checks of the workflows that no linter makes: every action is pinned by a commit SHA with its
# version in a comment, and ai-review.yml keeps the safeguards a project relies on. It prints one line
# per failure and exits 1 on any, 0 otherwise. bash 3.2 and Linux portable.
set -u

cd "$(dirname "$0")/.." || exit 1

failed=0
fail() {
	echo "FAIL: $*"
	failed=1
}

workflows=.github/workflows
review="${workflows}/ai-review.yml"
pin="${workflows}/claude-code-pin.yml"

for file in "${workflows}"/*.yml; do
	# Every uses: names a 40-digit commit SHA followed by "# v<version>".
	bad="$(grep -nE '^[[:space:]]*(-[[:space:]]+)?uses:' "${file}" |
		grep -vE 'uses:[[:space:]]+[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}[[:space:]]+#[[:space:]]+v[0-9]+(\.[0-9]+)*$' || true)"
	if [ -n "${bad}" ]; then
		fail "${file}: an action is not pinned by a commit SHA with a version comment: ${bad}"
	fi

	# No job runs with the token's default permissions.
	if ! grep -qE '^permissions: \{\}$' "${file}"; then
		fail "${file}: no top-level 'permissions: {}'"
	fi

	# No API key: Claude Code would bill the API instead of the subscription.
	if grep -qE '^[^#]*ANTHROPIC_API_KEY' "${file}"; then
		fail "${file}: sets or reads ANTHROPIC_API_KEY"
	fi
done

# ai-review.yml is called, never triggered directly.
if ! grep -qE '^  workflow_call:$' "${review}"; then
	fail "${review}: not on: workflow_call"
fi
if grep -qE '^  (pull_request|pull_request_target|push|schedule|workflow_dispatch|issue_comment):' "${review}"; then
	fail "${review}: has a trigger besides workflow_call"
fi

# The job's guards: the event, drafts, forks, the base branch, the environment, one review at a time.
for want in \
	"github.event_name == 'pull_request_target'" \
	'!github.event.pull_request.draft' \
	'github.event.pull_request.head.repo.full_name == github.repository' \
	'github.event.pull_request.base.ref == github.event.repository.default_branch' \
	'    environment: ai-review' \
	'      cancel-in-progress: true' \
	'      contents: read' \
	'      pull-requests: read'; do
	if ! grep -qF -- "${want}" "${review}"; then
		fail "${review}: does not hold \"${want}\""
	fi
done

# GITHUB_TOKEN never writes.
if [ "$(grep -cE '^[^#]*:[[:space:]]+write[[:space:]]*$' "${review}")" != 1 ] ||
	! grep -qE '^          permission-pull-requests: write$' "${review}"; then
	fail "${review}: the App token's pull-requests permission is not the one write permission"
fi

# Two checkouts: agent-ci at the called commit, and the project with no ref and no repository.
# The step before them fails when the called repository or commit is empty, so the first checkout never
# falls back to the project. It is the job's first step.
if [ "$(grep -cE '^[^#]*uses:[[:space:]]+actions/checkout@' "${review}")" != 2 ]; then
	fail "${review}: does not hold exactly two checkouts"
fi
if [ "$(grep -cE '^[^#]*(ref|repository):' "${review}")" != 2 ]; then
	fail "${review}: a checkout names a ref or a repository besides agent-ci's"
fi
# shellcheck disable=SC2016 # the workflow's own expressions, as text
for want in \
	'          repository: ${{ job.workflow_repository }}' \
	'          ref: ${{ job.workflow_sha }}' \
	'          CALLED_REPOSITORY: ${{ job.workflow_repository }}' \
	'          CALLED_SHA: ${{ job.workflow_sha }}' \
	'          if ! [[ "${CALLED_REPOSITORY}" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] ||' \
	'            ! [[ "${CALLED_SHA}" =~ ^[0-9a-f]{40}$ ]]; then' \
	'          path: agent-ci' \
	'          path: project'; do
	if ! grep -qF -- "${want}" "${review}"; then
		fail "${review}: does not hold \"${want}\""
	fi
done
first_step="$(grep -nE '^      - ' "${review}" | head -n 1)"
case "${first_step}" in
*'- name: Check which agent-ci commit was called') ;;
*) fail "${review}: the first step does not check which agent-ci commit was called" ;;
esac
if [ "$(grep -cE '^          persist-credentials: false$' "${review}")" != 2 ]; then
	fail "${review}: a checkout leaves its credential in .git/config"
fi

# The reviewer, the pin and the install script come from agent-ci's checkout; the review runs in the
# project's.
for want in \
	'        working-directory: agent-ci' \
	'          pin=agent-ci/.github/claude-code.yaml' \
	'        run: agent-ci/.github/scripts/install-claude-code.sh ' \
	'        working-directory: project' \
	'          go-version-file: agent-ci/go.mod' \
	'          cache: false' \
	'          GOPROXY: "off"' \
	'          GOTOOLCHAIN: local'; do
	if ! grep -qF -- "${want}" "${review}"; then
		fail "${review}: does not hold \"${want}\""
	fi
done

# No expression inside a run: script: values reach a script through env: only. A run: script is the
# text of a "run: |" block, or the rest of a one-line run:, whether run: is a step's first key ("- run:")
# or a later one. A block's lines are indented deeper than its key.
spliced="$(awk '
	/^[[:space:]]*(-[[:space:]]+)?run:[[:space:]]*[|>]/ { match($0, /^[[:space:]]*(-[[:space:]]+)?/); indent = RLENGTH; inrun = 1; next }
	/^[[:space:]]*(-[[:space:]]+)?run:/ { if (index($0, "${{")) print FILENAME ":" FNR ": " $0; next }
	inrun {
		match($0, /^[[:space:]]*/)
		if ($0 !~ /^[[:space:]]*$/ && RLENGTH <= indent) { inrun = 0 }
		else if (index($0, "${{")) print FILENAME ":" FNR ": " $0
	}
' "${workflows}"/*.yml)"
if [ -n "${spliced}" ]; then
	fail "an expression is spliced into a run: script: ${spliced}"
fi

# The pin check runs the pull request's own code, so it holds no secret and no environment.
if grep -qE '^[^#]*(secrets\.|environment:|pull_request_target)' "${pin}"; then
	fail "${pin}: reads a secret, names an environment or runs on pull_request_target"
fi
for want in '  pull_request:' '  schedule:' '  workflow_dispatch:'; do
	if ! grep -qF -- "${want}" "${pin}"; then
		fail "${pin}: does not hold \"${want}\""
	fi
done

if [ "${failed}" -ne 0 ]; then
	exit 1
fi
echo "ok: the workflows hold their safeguards"
