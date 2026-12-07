# Security policy

agent-ci's reviewer runs in other repositories with a token that can post reviews there and with the
maintainer's Claude subscription token, so a flaw in it matters beyond this repository. This page says
which versions get security fixes and how to report a vulnerability privately.

## Supported versions

Only the **latest release** (the newest tag) gets security fixes. A fix ships as a new tag; older tags
are not patched. Projects pin a tag's commit SHA and move to the fix by moving that SHA.

## Reporting a vulnerability

Report it privately through GitHub's private vulnerability reporting: open the repository's **Security**
tab and choose **Report a vulnerability**
([direct link](https://github.com/timothymamo/agent-ci/security/advisories/new)). Please do not open a
public issue, pull request or discussion for it.

If that page is not available, open an issue that asks for a private contact and says nothing about the
problem itself.

Include what you can: the affected tag or commit, the steps or input that show the problem, and the
impact you see. Never include a real token or key; an invented one is enough.

Reports of particular interest:

- a way for a pull request to change the reviewer, the Claude Code CLI or the instructions it is reviewed
  with (see [Projects never run agent-ci's code from their own
  branch](README.md#projects-never-run-agent-cis-code-from-their-own-branch));
- a way for text in a pull request or in the model's answer to become a workflow command, or to reach a
  credential;
- a way to make the reviewer approve a pull request, or post as anything but a `COMMENT` or a
  `REQUEST_CHANGES` review;
- a way for a pull request from a fork to start a review.

A model that follows an instruction inside a pull request and reports wrong findings is a known limit of
any AI review, not a vulnerability by itself: the review is advice, and the maintainer merges.

## What happens next

agent-ci is maintained by one person, so this is a best-effort commitment, not a guarantee:

- an acknowledgement of your report within 7 days;
- a first assessment (whether it is a vulnerability, and how severe) within 30 days;
- updates in the private advisory as the fix progresses, and credit in the published advisory if you
  want it.
