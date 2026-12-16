# Pull Request

<!-- Expectations for PRs:
https://safetyculture.atlassian.net/wiki/spaces/ENG/pages/2881716914/RFC66+Pull+Request+Code+Review+Standards
Repo review rules: REVIEW.md -->

## Summary

<!-- Short summary of what the PR does and a link to the Jira issue. -->

## Problem description

<!-- Description of the problem being solved. -->

## Pros/cons of approach implemented

## Shortcomings / trade-offs

## Testing

<!-- Commands run and results, or steps to test manually.
Include integration/UI evidence where relevant. See REVIEW.md for the lint and test
commands of each workspace (cli/, ui/). -->

## Checklist

<!-- Does it make sense for this PR to be of this size? If the PR is large,
consider breaking it down into smaller incremental PRs. To check the box,
put an `x` in the box -->

- [ ] Is this PR a reasonable size?

<!-- If this PR is part of a broader set of changes, please provide a
deployment sequence that includes all relevant PRs, so that changes can be
reverted in the right order if a rollback were required (e.g. as part of an
incident mitigation). To check the box, put an `x` in the box -->

- [ ] List deployment sequence with all relevant PRs.
  - ...

<!-- Does this PR cause breaking changes (for example exported column or table changes)?
If so, it is your responsibility to check that other repositories and downstream consumers are
not affected. If they are, you must plan a deployment sequence (see above) to ensure any impact
is addressed. Once you have done this, put an `x` in the box -->

- [ ] For breaking changes: I have confirmed that other repos and consumers are not affected,
  or I have planned a deployment sequence to address any impact.
- [ ] I have completed an AI self-review against `REVIEW.md` (local CodeRabbit/Claude review or
  `@coderabbitai review` on the draft).
- [ ] All CodeRabbit comments are addressed or explicitly rebutted, and review threads are
  resolved.
- [ ] If this PR touches a High-Risk Path in `REVIEW.md`, I have said so in the description so an
  SME reviews it.
- [ ] The build and required checks pass before marking ready for review.

<!-- Everyone merges their own PRs. Respond to reviewer feedback before merging.
Try to avoid taking feedback personally. -->

---

**Code Review Guidelines** for Reviewers

- Try to review in a timely manner. Opinions/nitpicks should not be blockers. Pair on a call
  for non-trivial feedback.
- Overall design and approach should follow established patterns. Don't try to make the PR perfect.
- Try to identify edge cases, race conditions, over-engineering, lack of test coverage and complexity.
- If you don't feel qualified to review the code, pass it on to someone who is.
