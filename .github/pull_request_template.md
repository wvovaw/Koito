## Description
<!-- Provide a brief summary of the changes and the motivation behind them. -->

## Related Issue(s)
<!-- Link to the issue this PR addresses (e.g., Fixes #123) -->

## Type of Change

- [ ] Bug fix (non-breaking change which fixes an issue)
- [ ] New feature (non-breaking change which adds functionality)
- [ ] Breaking change (fix or feature that would cause existing functionality to not work as expected)
- [ ] Documentation update

## How Has This Been Tested?
<!-- Please describe the tests that you ran to verify your changes. -->
- [ ] Unit Tests
- [ ] Manual Testing (please describe steps)

## Quality Gates
<!-- Run `make check` locally: it is read-only and mirrors the CI jobs below. -->
- [ ] CI `Go` job is green (API drift, build, vet, golangci-lint, formatting, tests)
- [ ] CI `Web` job is green (API drift, typecheck, oxlint, oxfmt, tests with coverage thresholds, build)
- [ ] If `api/openapi.yaml` changed: ran `make api.gen.go api.gen.ts`, committed generated files, and `make api.check` is green
- [ ] Any new lint warning is fixed instead of silenced

## Checklist

- [ ] I have performed a self-review of my own code
- [ ] I have made corresponding changes to the documentation
- [ ] I have ensured my changes generate no new warnings

## AI/LLM Usage
<!-- If no AI/LLMs were used, you may skip this portion of the template -->
- [ ] I disclose that XX% of the code in this PR is written by an LLM. (please estimate)
- [ ] I fully understand all changes made by LLM-generated code.
- [ ] I have not and will not use an LLM to write any part of this PR description or PR comments.

## Screenshots (if applicable)
<!-- Attach real before/after images that render in the PR using native GitHub attachments: `gh pr edit <number> --attach ./before.png --attach ./after.png` (also available for `gh pr create` and `gh pr comment`). Reference the file in the body (for example `![alt](./before.png)`); gh rewrites it to the uploaded asset URL. Do not reference local paths like /tmp/... or files only on your machine, do not link to raw.githubusercontent.com, and do not create a separate branch just for screenshots/assets. -->
- [ ] For UI changes: before/after screenshots are attached and visible in the PR (not local paths)
