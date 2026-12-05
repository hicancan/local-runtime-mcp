<div align="center">

# Local Runtime MCP (`lrmcp`)

**One single-binary daemon for local & cloud MCP clients — stateful concurrent JS orchestration, reusable Git-versioned workflows, unified external access control, native Chrome DevTools (CDP + `Tracing.start`), and Windows UI Automation through 3 orthogonal primitives.**

[![Release](https://img.shields.io/github/v/release/hicancan/local-runtime-mcp?style=flat-square)](https://github.com/hicancan/local-runtime-mcp/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/hicancan/local-runtime-mcp/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/hicancan/local-runtime-mcp/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-AGPL--3.0--only-blue?style=flat-square)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Rust](https://img.shields.io/badge/Rust-Windows%20UIA-DEA584?style=flat-square&logo=rust&logoColor=black)](native/computer-windows)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux-555?style=flat-square)](#installation)

**English** · [简体中文](README.zh-CN.md)

[Why `lrmcp`](#why-lrmcp) · [Architecture](#architecture) · [3 Primitives](#the-3-orthogonal-primitives) · [Quick Start](#quick-start) · [Remote Tunnels](#remote-tunnels--oauth) · [Workflows & Access](#workflows--external-access) · [Activity Studio](#activity-studio--audit) · [Security](#security-privacy-and-license)

</div>

---

## Why `lrmcp`

Most MCP setups scatter 30+ flat single-step tools across separate per-IDE Node/Python subprocesses: every click, file read, and network check costs an LLM round-trip, dumps megabytes of raw DOM into context, and re-prompts your browser for remote debugging every time a client restarts.

`lrmcp` runs in one portable Go binary with an embedded Windows UIA worker, a SQLite audit store, and a local Studio. It exposes three built-in MCP primitives and any workflows explicitly available to the caller.

| Capability | Traditional Flat MCP / `chrome-devtools-mcp` | `lrmcp` (v19) |
| --- | --- | --- |
| **Tool surface** | 25–40 flat tools; large schemas & serial round-trips | **3 orthogonal primitives** (`run`, `wait`, `session`) + Git-versioned reusable `workflows/` |
| **Concurrency & state** | 1 step per turn; intermediate data bloats LLM context | **Persistent per-session JS VM** (`Promise.allSettled`, AST top-level persistence, REPL auto-return) — filter in memory, return only answers |
| **Browser & DevTools** | Per-client `npx`/Node subprocess; re-prompts on reconnect | **The extension is each profile's CDP endpoint**: consented once at install, never an "Allow" prompt, background tabs, only that profile's tabs, shared by every local & cloud client. Full DevTools + per-tab `Tracing` + Web Performance API + zoom-aware element capture + **-77.8% AX incremental diff**; the remote debugging port only for heap snapshots, browser-wide traces and the headless sandbox |
| **Companion extension** | Heavy debugger scheduler | One extension per profile: CDP endpoint, Web Bridge, current-site access, native `tabGroups` |
| **OS + Desktop + Cloud** | Browser-only, local stdio only | Native `proc` (pipe/PTY), SHA-256 atomic text & binary `fs`, `img`, Rust Windows WGC + UIA `desktop`, plus **OpenAI and Cloudflare tunnels** with independent start and stop controls and caller bindings |
| **Governance & task bus** | No cross-client audit; polling loops; orphan tabs | Embedded **SQLite WAL + FTS5 audit & cross-agent task channel** (`session` delegation + zero-poll `wait`), local `/ui` Activity Studio, `session(done)` auto-closes temp tabs, **zero external telemetry** |

---

## Architecture

One detached user-session daemon owns the OS runtime (`127.0.0.1:9317`), the loopback extension bridge (`127.0.0.1:9315`, where the extension in every profile connects and serves that profile over CDP), remote debugging ports for what only a browser root can do, and remote transports. The Cloudflare HTTP origin defaults to `127.0.0.1:9316`. Closing an IDE leaves the daemon and browser sessions running.

```mermaid
flowchart TB
    subgraph Callers["1. Clients and connections"]
        Local["Local Clients<br/>IDE / CLI / WSL<br/>stateless stdio proxy → :9317"]
        Cloud["Remote callers<br/>OpenAI Tunnel or Cloudflare via :9316<br/>Authenticated caller bindings"]
        Scoped["Scoped local clients and owner<br/>App tokens · Local /ui"]
    end

    subgraph Runtime["2. Single Detached Daemon (lrmcp)  ⇄  Slim Extension"]
        direction LR
        subgraph Daemon["lrmcp Go Single Binary (User-Session Resident)"]
            MCP["3 Built-in Primitives<br/>run · wait · session<br/>+ Authorized workflow tools"]
            VM["Stateful Concurrent JS VM (Goja AST)<br/>Cross-turn variables · Promise.allSettled<br/>Strict snake_case · help() · Web globals"]
            CDP["Native Browser-Root CDP Engine<br/>Single shared WS · Zero-race open<br/>AX Diff · Network · CSS · Tracing.start"]
            GOV["Governance & Audit<br/>SQLite WAL + FTS5 · /ui Studio<br/>Auto tab cleanup · Read-only grants"]
            MCP --> VM
            VM --> CDP
            VM -. local audit .-> GOV
        end
        Ext["Browser Extension (one per profile)<br/>CDP endpoint · Web Bridge (:9315) · Site Access · Tab Groups"]
        Daemon <-->|":9315 loopback WS+HTTP"| Ext
    end

    subgraph World["3. Symmetric Capability Worlds (Explore → Compile → Reuse)"]
        OS["OS & Desktop<br/>proc · fs · desktop (Rust UIA) · img"]
        Browser["Chromium Profiles<br/>CDP through each profile's extension"]
    end

    Local --> MCP
    Cloud --> MCP
    Scoped --> MCP
    VM -->|"Native Go + Rust UIA"| OS
    CDP ==>|"CDP over the extension (no prompt)"| Browser
    Browser -. "Web Bridge (page → local / cross-site)" .-> Ext
```

---

## The 3 Orthogonal Primitives

| Primitive | Purpose |
| --- | --- |
| **`run(title, code, done_title?, yield_ms?, max_output_bytes?)`** | Execute async JavaScript in this session's persistent VM with full concurrent access to `proc`, `fs` (text + binary), `browser`, `desktop`, `img`, `workflows` (`list`/`call`/`save`/`setEnabled`/`delete`), `emitImage`, `print`, `sleep`, `help()`, and Web globals (`URL`, `URLSearchParams`, `atob`, `btoa`, `setTimeout`, embedded-`tzdata` `Intl.DateTimeFormat` & `Date.toLocale*String`). Top-level `let`/`const`/`var`/`function`/`class` persist across turns; bare final expressions auto-return in `cell.value`. |
| **`wait(cell_id \| session_id / agent_id / assignee / parent_id, ...)`** | Collect incremental output/images or cancel a running `cell_id`, **or** block with zero polling on cross-agent audit sessions until `until` (`waiting`/`done`/`error`) or `on_error_increase` triggers. |
| **`session(action='start'\|'update'\|'done'\|'get'\|'list', ...)`** | Optional for single-shot read-only queries (call `run` directly). For multi-step or cross-agent workflows, opens/tracks named threads (`cwd`, `parent_id`, `assignee`, `prompt`, `artifacts`), delivers receipts across local and cloud clients, shows clickable local folders in Studio, and automatically reclaims temporary browser tabs on `done` (unless marked via `tab.markHandoff()`). |

### One Turn, Multi-Domain Concurrency

```js
// Executed inside a single `run` call — zero extra LLM round-trips:
const [tab, cfg, ver] = await Promise.all([
  browser.open("https://example.com", { active: false }),
  fs.read("D:\\Dev\\local-runtime-mcp\\config.example.yaml", { start_line: 1, end_line: 25 }),
  proc.run("lrmcp", ["version"]),
]);

const [snap, css, reqs] = await Promise.all([
  tab.snapshot({ diff: true }),                                  // incremental AX diff
  tab.css("a"),                                                  // auto DOM init + computed & matched rules
  tab.network({ resource_types: ["document", "fetch", "xhr"] }), // main Document captured from byte 0
]);

// Bare final expression auto-returns directly in cell.value:
({
  title: tab.title,
  version: ver.stdout.trim(),
  configLines: cfg.end_line,
  docStatus: reqs[0]?.status,
  linkColor: css.computed.color,
  axLines: snap.text.split("\n").length,
})
```

<details>
<summary><strong>Full Built-in JS SDK Reference (also available live inside <code>run</code> via <code>help(topic?)</code>)</strong></summary>

All SDK options use strict `snake_case` with `DisallowUnknownFields` — mismatches fail fast with the exact signature and are recorded in `sub_ops` and `sub_op_errors`.

- **`proc`** — Native OS processes & PTYs (bypassing shell escaping when passing `(program, args)`):
  - `proc.run(program, args?, { cwd?, env?, stdin?, keep_stdin_open?, timeout_seconds?, max_output_bytes?, max_output_tokens?, yield_time_ms?, io_mode?: "pipe"|"pty", columns?, rows? })`
  - `proc.run({ cmd, shell?: "pwsh"|"cmd"|"bash"|"sh", cwd?, env?, ... })`
  - `proc.continue({ session_id, output_cursor?, stdin?, close_stdin?, terminate?, yield_time_ms? })` · `proc.kill(session_id)`
- **`fs`** — Path-locked atomic text & binary filesystem with optimistic SHA-256 concurrency control:
  - `fs.list(path, { max_depth?, include_hidden?, max_entries? }?)`
  - `fs.stat(path, { with_sha256? }?)`
  - `fs.read(path, { encoding?: "utf8"|"bytes"|"base64", start_line?, end_line?, line_count?, max_bytes?, with_sha256? }?)` (1-based inclusive)
  - `fs.write(path, contentOrBytesOrShot, { mode?: "create"|"replace"|"overwrite", expected_sha256?, create_parents? }?)` (accepts `string`, `Uint8Array`, `ArrayBuffer`, `{ base64 }`, or `tab.screenshot()` result directly)
  - `fs.patch(path, [{ before?, old, new, after? }], expected_sha256)`
  - `fs.search(path, query, { regex?, case_sensitive?, include_hidden?, max_results? }?)`
- **`browser` & `TabHandle`** — CDP through the lrmcp extension in each profile (`chrome.debugger`):
  - `browser.status()` · `browser.profiles()` · `browser.use(profile)` · `browser.connect(browser_id?)` · `browser.tabs(profile? | { profile?, include_workers? }?)`
  - A **profile** (`edge/Default`, `chrome/Profile 6`) is an identity, and its extension is its connection: a profile is usable exactly when its extension is connected, and lists only its own tabs. Which profile an extension is gets proven, not guessed: lrmcp hands it a nonce, the extension writes it to its own storage, and the one profile directory whose storage log holds it is the profile.
  - `browser.open(url, { profile?, active?, session_name? }?)` opens in exactly one profile: the option, else `browser.use`, else `browser.default_profile` in config, else the only connected profile. Several and no default is an error listing them, never a guess. Tabs open in the background unless `active: true`. Returns a tab with `.profile` and `.visible`.
  - While lrmcp works in a tab the browser shows "started debugging this browser"; idle tabs are detached after 15s (keeping what they captured), so the bar goes away by itself.
  - `profile: "sandbox"` is an lrmcp-owned headless browser with its own empty profile: pages always render (WebGL, animation, games), and it never sees your logins. Remote callers get only the sandbox until you grant a profile in Studio.
  - The remote debugging port (`DevToolsActivePort`, browser ids `edge`/`chrome`) is used only for what `chrome.debugger` cannot do: `tab.heapSnapshot()`, browser-wide traces and raw browser-root CDP. That may ask you to Allow once per browser run.
  - `browser.tab(id)` · `browser.cdp(method, params?, browser_id?)` · `browser.cleanup()`
  - `browser.traceStart({ browser_id?, tab_id?, reload?, ignore_cache?, categories? }?)` · `browser.traceStop(file_path?, browser_id?)` (a tab in your profile is traced through its extension; without a tab, pass a browser id for a browser-wide trace over the port. Streams the lossless raw trace via `IO.read` + reads exact kernel Web Performance API metrics: `ttfb_ms`, `fcp_ms`, `lcp_ms`, `dcl_ms`, `load_ms`, `cls`)
  - `tab.goto(url)` · `reload()` · `back()` · `forward()` · `close()` · `markHandoff()`
  - `tab.snapshot({ diff?: true, max_elements?, max_text? }?)` · `tab.screenshot({ full_page?, locator?, padding?, scale?, clip_x?, clip_y?, clip_width?, clip_height? }?)` · `tab.eval(jsOrFn, ...args)` · `tab.cdp(method, params?)`
  - Semantic locators with auto-wait: `tab.getByRole(role, nameOrOpts?)` · `getByText` · `getByLabel` · `getByPlaceholder` · `locator(css)` → `.click()` / `.doubleClick()` / `.hover()` / `.fill(t)` / `.type(t)` / `.press(k)` / `.select(o)` / `.check(b)` / `.uploadFiles(paths)` / `.screenshot({ padding?, scale? }?)` / `.waitFor({ timeout_ms? })` / `.nth(i)`
  - DevTools: `tab.network({ resource_types?, url_contains?, include_preserved?, failed_only?, limit? }?)` · `tab.networkBody(request_id)` · `tab.console({ levels?, limit? }?)` · `tab.emulate({ width?, height?, mobile?, cpu_throttling_rate?, network_preset?, color_scheme?, reduced_motion?, forced_colors?, user_agent?, geolocation?, extra_headers? })` · `tab.css(selectorOrLoc)` · `tab.heapSnapshot(file_path?)` · `tab.logpoint(url, line, expr, col?)` · `tab.screencastStart(opts?)` · `tab.screencastStop()`
- **`desktop`** — Embedded Rust Windows Graphics Capture (even for covered windows) + UI Automation (zero focus stealing for observation/semantic actions; physical input borrows a revocable token with a clickable bottom-of-screen Stop pill):
  - `desktop.targets({ pid?, title?, process? }?)` · `desktop.state(opts?)` · `desktop.wait(opts)` · `desktop.action(act)` · `desktop.control("status"|"acquire"|"release", opts?)`
- **`img` & `emitImage`** — `img.read(path, { max_bytes?, max_pixels?, crop_x?, crop_y?, crop_width?, crop_height?, max_width?, max_height? }?)` · `emitImage(imgOrShotOrPath, label?)` returns native MCP `ImageContent`.
- **`runtime` & Web Globals** — `runtime.info()` (version, host, OS, and this call's reach: read-only or not, which browser profiles) · `print(...)` · `sleep(ms)` · `setTimeout` / `clearTimeout` · `URL` / `URLSearchParams` · `atob` / `btoa` · `Intl.DateTimeFormat` / `Date.toLocale*String` (embedded IANA `tzdata`) · `help(topic?)`.

</details>

---

## Quick Start

### 1. Install & Initialize

Download the release archive from [Releases](https://github.com/hicancan/local-runtime-mcp/releases/latest) (or [build from source](#build-and-test)) into its own portable folder:

```powershell
# 1. Initialize local plane (127.0.0.1:9317) so all clients share one detached daemon
./lrmcp.exe setup local

# 2. Write the browser extension (127.0.0.1:9315): each profile's CDP endpoint, Web Bridge, L panel & Tab Groups
./lrmcp.exe setup browser
```

### 2. Load the Extension in Each Profile You Want lrmcp to Use

- In that profile, open `edge://extensions` / `chrome://extensions`, turn on Developer mode, and **Load unpacked** the `browser-extension` directory. Its `"debugger"` permission is your one-time consent: from then on the profile is reachable with no prompt.
- Later upgrades need nothing: `lrmcp setup browser` rewrites the files, and an outdated extension reloads itself into them.
- Optional: turn on **Remote debugging** at `edge://inspect` / `chrome://inspect/#remote-debugging` only if you want heap snapshots, browser-wide traces or raw browser-root CDP; those ask you to Allow once per browser run.

### 3. Connect Any Local MCP Client

```json
{
  "mcpServers": {
    "lrmcp": {
      "command": "D:\\Dev\\local-runtime-mcp\\lrmcp.exe",
      "args": ["serve", "--transport", "stdio", "--agent", "my-client"]
    }
  }
}
```

The first `stdio` client automatically spawns a local-only daemon if needed and attaches as a thin proxy.

---

## Remote Tunnels & OAuth

Plain `lrmcp start` launches a local-only daemon. Configure the providers in `local-runtime-mcp.yaml`, then start or stop each tunnel in **Studio → Connection Status**. Cloudflare and OpenAI can run together. In **External Access**, enable a caller and its binding to authorize that caller to use the corresponding tunnel. A tunnel can run with zero callers.

```powershell
./lrmcp.exe start --tunnel cloudflare
./lrmcp.exe ui
./lrmcp.exe tunnel status
```

`--tunnel` accepts `cloudflare`, `openai`, or `http` and can be repeated. On an already running daemon, `start --tunnel` starts the requested tunnels without restarting it. `lrmcp stop` stops the daemon and its tunnels. A Windows logon task for Cloudflare should use only `start --tunnel cloudflare`.

<details>
<summary><strong>OAuth, Named Remote Tokens & Configuration Reference</strong></summary>

Copy `config.example.yaml` to `local-runtime-mcp.yaml` beside `lrmcp` (precedence: **CLI flags > `LOCAL_RUNTIME_MCP_*` env > YAML > defaults**):

```powershell
# Register an OAuth client (e.g. Gemini / ChatGPT connector) with exact redirect URI
./lrmcp.exe setup oauth --client-name gemini --redirect-uri "https://<callback-host>/<path>"
./lrmcp.exe setup oauth --client-name gemini --show

# Register a scoped local native app token
./lrmcp.exe setup client --id my-app
```

`setup oauth` registers credentials on disk. If the daemon is already running, restart it to load the registration. Then bind that registration or the OpenAI ingress to a caller in **Studio → External Access**. For a headless HTTP client, issue a Bearer token in the same view and save the one-time value in your secret store.

| Environment Variable | YAML Field |
| --- | --- |
| `LOCAL_RUNTIME_MCP_LOCAL_LISTEN` / `_LOCAL_TOKEN` | `local.listen` / `local.token` |
| `LOCAL_RUNTIME_MCP_BROWSER_LISTEN` / `_BROWSER_TOKEN` | `browser.listen` / `browser.token` |
| `LOCAL_RUNTIME_MCP_OPENAI_TUNNEL_ID` / `_API_KEY` | `openai.tunnel_id` / `openai.api_key` |
| `LOCAL_RUNTIME_MCP_HTTP_LISTEN` / `_PUBLIC_HOST` / `_AUTH` / `_BEARER_TOKEN` | `http.*` |
| `LOCAL_RUNTIME_MCP_OAUTH_OWNER_TOKEN` | `http.oauth.owner_token` |
| `LOCAL_RUNTIME_MCP_CLOUDFLARE_TUNNEL_TOKEN` / `_CLOUDFLARED` | `cloudflare.tunnel_token` / `cloudflare.binary` |
| `LOCAL_RUNTIME_MCP_CLIENT_TOKEN_<ID>` | `grants.clients` |

See [docs/connections.md](docs/connections.md) for step-by-step OpenAI, Cloudflare, and OAuth walkthroughs.

</details>

---

## Workflows & External Access

- **Workflows**. Save a reusable script through `workflows.save` or Studio. Each workflow is a `<namespace>/<action>.{json,js}` pair with declared runtime scopes. Studio offers enablement, source paths, per-workflow Git history, diffs and rollback. Point `workflows.directory` at a standalone Git repository. Import all or selected workflows from another repository, and bind a private remote to sync your own library. Identical imports are skipped and content conflicts leave the local library intact.
- **Connection Status**. Inspect browser connections and tunnel status. Start or stop each tunnel independently.
- **External Access**. Manage policies for authenticated remote callers, scoped local apps and websites. Each remote connection has its own enablement and expiry. **Selected Workflows** grants exactly the selected list, including an empty list. **Disable All Callers** stops access while retaining provider configuration and individual connection settings.

---

## Activity Studio & Audit

Every call is recorded into an embedded pure-Go **SQLite WAL + FTS5** database (`lrmcp-audit.db`) with dual-state `title` → `done_title` summaries, per-operation `sub_ops` timings/errors, cross-agent task routing (`parent_id`/`assignee`/`prompt`/`artifacts`), and automatic 15-minute idle session decay.

```powershell
# Open local-only Activity Studio (http://127.0.0.1:9317/ui/)
./lrmcp.exe ui

# Three-layer CLI drill-down & zero-poll cross-agent wait
./lrmcp.exe audit list --limit 10
./lrmcp.exe audit events --session <ID> --compact
./lrmcp.exe audit show <EVENT_ID>
./lrmcp.exe audit search "example.com" --compact
./lrmcp.exe audit wait --session <ID> --until waiting,done,error
./lrmcp.exe audit tail
```

---

## Installation & Build

| Platform | Process, Filesystem, Image | Browser CDP + DevTools | Desktop UIA |
| --- | --- | --- | --- |
| **Windows amd64** | Full | Chromium 125+ through the extension (`DevToolsActivePort` optional) | Embedded Rust WGC + UIA |
| **Linux amd64 / arm64** | Full | Chromium 125+ through the extension (`DevToolsActivePort` optional) | Reports platform unavailability |

<details>
<summary><strong>Build & Test From Source (Go 1.27 · Node.js 24 · Rust 1.96)</strong></summary>

```powershell
# 1. Build & test slim browser extension (also syncs internal/version/version.go)
Push-Location browser-extension
npm ci && npm run build && npm test
Pop-Location

# 2. (Windows, optional if native worker unchanged) Build embedded Rust UIA worker
./scripts/build-native.ps1

# 3. Test & build single portable binary
go test -count=1 ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o lrmcp.exe ./cmd/lrmcp
```

</details>

---

## Security, Privacy, and License

- Authenticated clients operate under the OS account running `lrmcp`; `127.0.0.1:9317` (local plane) and `127.0.0.1:9315` (extension bridge) strictly reject non-loopback hosts, foreign origins, and proxy headers.
- Remote calls obey the authenticated caller's policy under `grants.remote`, including SDK-enforced read-only mode. New remote Bearer tokens and persisted OAuth access grants are stored as SHA-256 digests.
- **Zero telemetry or phone-home** — everything stays on your machine unless you explicitly plug in a tunnel.
- See [SECURITY.md](SECURITY.md), [PRIVACY.md](PRIVACY.md), and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
- Licensed under [GNU AGPL v3.0 only](LICENSE).
