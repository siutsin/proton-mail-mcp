# AGENTS instructions

## Scope

- This repository holds one project: an MCP server for Proton Mail through Proton Bridge.
- Do not revert unrelated local changes.
- Update `README.md` when behaviour changes.

## Commits

- Follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) for every commit and PR title, for example `ci: add test workflow`. The `conventional-pr-title` check fails a PR title that does not.
- Add a scope only where it helps, because the whole repository is one project.
- Do not add an agent as co-author.

## Commands

- Install the tools: `mise install`
- Validate: `make test`

Run `make test` after changes. If local tooling needs a path override, state that in the final response.

## Quality

- Prefer our own code or the standard library to a new dependency.
- Any lint ignore or suppression must include an inline explanation for why it is necessary.

## Privacy

- Never put personal details, real mail content or secrets in files, commits, PRs or logs. Use reserved names such as `example.com` or `.test` in tests.
