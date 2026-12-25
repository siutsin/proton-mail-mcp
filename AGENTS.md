# AGENTS instructions

## Scope

- This repository holds one project: an MCP server for Proton Mail through Proton Bridge, plus the Bridge container image in `bridge/`.
- Do not revert unrelated local changes.
- Update `README.md` when behaviour changes.

## Layout

- `cmd/proton-mail-mcp` only starts the server: environment, wiring and listening. Put mail parsing without I/O in `internal/message`, and tools, HTTP, IMAP and SMTP in `internal/mcp`.
- Add a package under `internal/` only at a clear boundary with few exported names. Do not add a `pkg/` folder.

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

## Release

Only release with explicit approval. Push a new signed `vX.Y.Z` tag on a commit from the default branch. Follow the [release instructions](README.md#release) and verify the signed build with `gh attestation verify oci://ghcr.io/siutsin/proton-mail-mcp:X.Y.Z --repo siutsin/proton-mail-mcp`.
