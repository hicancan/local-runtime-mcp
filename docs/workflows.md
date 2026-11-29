# Workflow Library

`workflows.directory` in `local-runtime-mcp.yaml` points to your workflow library. The adjacent `workflows/` directory is the default. Use a standalone Git repository for private cloud sync, or import reusable workflows from a separate repository.

## Unified Format

Every workflow is stored as a pair of same-named files under `<workflows.directory>/<namespace>/<action>.json` and `<workflows.directory>/<namespace>/<action>.js`:

- **`<action>.json`**: Declares `title`, `description`, least-privilege `scopes`, optional `origins`/`programs`, `inputSchema`, `outputSchema`, `annotations`, and optional `"disabled": true`.
- **`<action>.js`**: Exports an `async function (input, ctx)` executed inside an ephemeral `jsrt` VM with **only** the declared SDK namespaces injected:
  - `tab` — bound `TabHandle` (`ctx.tab` / `tab`) on a matching `origins` tab (mutually exclusive with `browser`)
  - `browser` — multi-tab CDP orchestration (`browser.open`, `tab.emulate`, `tab.screenshot`, etc.; optional `origins` allowlist)
  - `fs.read` / `fs.write` — atomic text & binary filesystem operations
  - `proc` — OS process execution (local-only; optional `programs` allowlist)
  - `desktop` — Windows WGC + UIA control (local-only)
  - `img` — local image inspection & `emitImage`
  - `workflows` — read-only composition via `workflows.list()` / `workflows.call()`

## Versioning, Git Import & Cloud Sync

- **Per-workflow Git history**: `lrmcp` automatically maintains one Git repository at `workflows.directory`. Every save, enable/disable toggle, deletion, or rollback produces an atomic commit (`workflow(<name>): ...`), and Studio (`/ui` → **工作流 / Workflows**) slices `git log -- <ns>/<action>.json <ns>/<action>.js` to provide per-workflow history, colored diffs, external-edit detection, and 1-click rollback.
- **Import from Git**. In Studio → **Workflows** → **Import Git**, enter a repository URL and optionally a ref or workflow names. Import validates the complete selected set, skips identical workflows and leaves the local library intact on a conflicting name.
- **Personal Cloud Sync**. Bind a private remote under **Workflows → Cloud Sync**. Git uses the current account's credential helper or SSH setup. A pull checks the fetched workflows before moving the local branch and requires a fast-forward. Commit or reconcile local changes before applying conflicting remote changes.
