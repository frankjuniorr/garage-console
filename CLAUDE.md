# CLAUDE.md

Guidance for Claude Code in this repository.

Garage Console: web + terminal interfaces for a Garage (S3) cluster. `api/` and `cli/` are Go modules
(`go.work`), `web/` is React + TypeScript (Vite). The Helm chart lives in the `homelab` repository
(`k8s/garage-console`), not here; this repository only publishes images and bumps the tag there.

## Rules

- The repository is public: no real addresses or secrets. Local values are marked `secrets-ok`.
- Both interfaces talk only to the API (`/api/v1`). A new feature lands in the API, then in web and TUI.
- UI text is Portuguese; code and comments are English.
- The web design is the source of truth for layout and colors (`web/src/styles.css`, TUI `theme.go`).
- Anything that comes from a bucket (names, contents) is untrusted: the TUI passes it through `clean()`
  before drawing, and downloads never take the directory from the object key.
- The console's own access key (`GC_KEY_NAME`) is never listed, granted by hand or revoked through the API.

## Commands

`just local` (test in a browser before any release), `just test`, `just lint`, `just release X.Y.Z`.
