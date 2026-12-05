package jsrt

import "strings"

const helpIndex = `Local Runtime MCP (lrmcp) JS SDK — call help("<topic>") for details.
Topics: runtime, proc, fs, browser, tab, locator, desktop, img, files, workflows, utils

Quick reference:
- runtime: runtime.info() -> { version, host, os, arch, access: { read_only, browser_profiles } }
- proc:    proc.run(program, args?, opts?) | proc.run({ cmd, shell?, cwd?, env?, stdin?, timeout_seconds?, max_output_tokens?, yield_time_ms?, io_mode? }) | proc.continue(opts) | proc.kill(session_id)
- fs:      fs.list(path, opts?) | fs.stat(path, opts?) | fs.read(path, { start_line?, end_line?, line_count?, max_bytes?, with_sha256? }) | fs.write(path, content, opts?) | fs.patch(path, hunks, expected_sha256) | fs.search(path, query, opts?)
- browser: browser.status() | browser.profiles() | browser.use(profile) | browser.connect(browser_id?) | browser.tabs(profileOrOpts?) | browser.open(url, opts?) | browser.tab(id) | browser.cdp(method, params?, browser_id?) | browser.traceStart(opts?) | browser.traceStop(file_path?, browser_id?) | browser.cleanup()
- tab:     tab.goto(url) | reload() | back() | forward() | close() | markHandoff() | snapshot(opts?) | screenshot(opts?) | eval(jsOrFn, ...args) | cdp(method, params?) | getByRole/getByText/getByLabel/getByPlaceholder/locator | click/fill/press/scroll/handleDialog | network(filter?) | networkBody(req_id) | console(filter?) | emulate(opts) | css(selectorOrLoc) | heapSnapshot(file_path?) | logpoint(url, line, expr, col?) | screencastStart(opts?) | screencastStop()
- desktop: desktop.targets(opts?) | desktop.state(opts?) | desktop.wait(opts) | desktop.action(act) | desktop.control(kindOrOpts, opts?)
- img:     img.read(path, opts?) | emitImage(imgOrShotOrPath, label?)
- files:   inputFiles (array of host-transferred files staged locally) | inputFile (inputFiles[0] or null)
- workflows: workflows.list() | workflows.call(name, args?, browser_id?, tab_id?) | workflows.save(name, def, script, msg?) | workflows.setEnabled(name, on) | workflows.delete(name)
- utils:   print(...args) | write(...args) | console.log(...) | sleep(ms) | help(topic?)

Tips:
- Top-level let/const/var/function/async function persist across turns in this session.
- A bare final expression (e.g. await browser.status()) is auto-returned in cell.value.
- Parallelize independent calls with await Promise.allSettled([...]).`

var helpTopics = map[string]string{
	"runtime": `runtime SDK (synchronous):
- runtime.info() -> { version, host, os, arch, access: { read_only, browser_profiles } }
    version: this lrmcp's version; host: the machine's name; os/arch as Go reports them.
    access.browser_profiles: "all" for the owner; for a remote caller, the profiles this call may act in
    ("sandbox" plus each granted "<browser_id>/<dir>").`,
	"proc": `proc SDK (all methods return Promises):
- proc.run(program, args?, opts?)
    program: string (executable path or name, e.g. "git" or "D:\\Dev\\local-runtime-mcp\\lrmcp.exe")
    args?:   string[]
    opts?:   { cwd?, directory?, env?, environment?, stdin?, keep_stdin_open?, timeout_seconds?, max_output_bytes?, max_output_tokens?, yield_time_ms?, io_mode?: "pipe"|"pty", columns?, rows? }
- proc.run({ cmd, shell?, cwd?, env?, stdin?, keep_stdin_open?, timeout_seconds?, max_output_bytes?, max_output_tokens?, yield_time_ms?, io_mode?, columns?, rows? })
    cmd:     string (shell command line)
    shell?:  "pwsh" | "powershell" | "cmd" | "bash" | "sh" (default: pwsh on Windows, bash elsewhere)
  Returns: { session_id?, program, args, directory, exit_code, running, timed_out, duration_ms, stdout, stderr, stdout_truncated, stderr_truncated, output_cursor: { stdout, stderr } }
- proc.continue({ session_id, output_cursor?, stdin?, close_stdin?, terminate?, yield_time_ms?, columns?, rows? })
- proc.kill(session_id)

Example:
  const [v, t] = await Promise.all([proc.run("git", ["status", "-sb"]), proc.run({ cmd: "Get-Date" })]);`,

	"fs": `fs SDK (all methods return Promises; options use strict snake_case):
- fs.list(path, { max_depth?, include_hidden?, max_entries? }?)
  Returns: { entries: [{ path, type: "file"|"directory", size?, modified_at }], truncated, skipped }
- fs.stat(path, { with_sha256? }? | bool?)
  Returns: { path, type, size, modified_at, mime_type?, symlink_target?, sha256? }
- fs.read(path, { start_line?, end_line?, line_count?, max_bytes?, with_sha256?, encoding?: "utf8"|"bytes"|"base64" }?)
  Note: 1-based inclusive line numbers for text; encoding="bytes" returns Uint8Array in .bytes, "base64" returns .base64.
  Returns: { path, content, size, start_line, end_line, next_line?, truncated, sha256? } (or { path, bytes|base64, size, mime_type?, sha256? })
- fs.write(path, content | Uint8Array | ArrayBuffer | { base64 } | imageResult, { mode?: "create"|"replace"|"overwrite", expected_sha256?, create_parents? }?)
  Note: pass a tab.screenshot() / desktop.state() / img.read() result directly to save PNG/JPEG bytes zero-copy.
  Returns: { path, bytes, created, sha256 }
- fs.patch(path, hunks, expected_sha256)
    hunks: [{ before?, old, new, after? }]
  Returns: { path, bytes, hunks, sha256 }
- fs.search(path, query, { regex?, case_sensitive?, include_hidden?, max_results? }?)
  Returns: { matches: [{ path, line, column, text }], truncated, skipped }

Example:
  const cfg = await fs.read("D:\\Dev\\local-runtime-mcp\\config.example.yaml", { start_line: 1, end_line: 25 });`,

	"browser": `browser SDK (CDP; all methods except browser.tab return Promises):
Each of your profiles is reached through the lrmcp extension installed in it: no "Allow" prompt, background tabs, and
only that profile's tabs. While lrmcp works in a tab the browser shows "started debugging this browser"; it goes away
about 15s after the tab falls idle. The remote debugging port is used only for heap snapshots, browser-wide traces and
raw browser-root CDP (browser_id "edge"/"chrome"; the browser may ask you to Allow once per run), and for the sandbox.
- browser.status()
  Returns: { configured, connected, address, extension_connected, instances: [{ browser_id, label, browser, state, cdp_url, connected, extension_version, last_seen }] }
- browser.profiles()
  Returns: [{ id, browser_id, dir, name, connected, default, renders }] — every profile of every installed browser plus "sandbox".
  A profile ("edge/Default", "chrome/Profile 6") is an identity: its own cookies, logins and extensions.
  connected: its extension is connected now, so it can be used; otherwise open that profile with the extension enabled.
  renders: "when_visible" for your profiles (background or covered tabs draw no frames), "always" for the sandbox.
- browser.use(profile) -> Profile; later opens and profile-less calls in this session use it.
  profile accepts an id, a profile name or a profile directory; ambiguity is an error, never a guess.
- browser.connect(browser_id?)
  Connects one connection: a profile id (its extension), "sandbox", or a browser id ("edge", "chrome": its remote debugging port).
- browser.tabs(profile? | { profile?, include_workers? }?)
  profile: a profile (id, name or dir), a browser id for all its connected profiles, or omitted for every profile you can reach.
  Returns: TabHandle[] (each has .id, .target_id, .browser_id, .profile, .type, .title, .url, .active, .handed_off + tab methods)
- browser.open(url, { profile?, active?, control_id?, session_name?, group? }?)
  Opens in exactly one profile: opts.profile, else browser.use(), else config browser.default_profile, else the only connected profile.
  The tab opens in the background (no focus change) unless active: true.
  "sandbox" is an lrmcp-owned headless browser with its own empty profile: always renders (WebGL, animation, games), never your logins.
  Returns: TabHandle with .profile and .visible (false means the page draws no frames now; use "sandbox" to watch it render).
  Temporary tabs are reclaimed on session(done) unless tab.markHandoff() is called.
  Remote callers get only "sandbox" unless the owner grants a profile in Studio.
- browser.tab(tab_id) -> synchronous TabHandle wrapper for a known tab ID
- browser.cdp(method, params?, browser_id?) -> raw CDP without a tab. On a profile only Browser.getVersion and Target.*
  (getTargets, createTarget, closeTarget, activateTarget, attach/detach) exist; any other root method needs a browser id.
- browser.traceStart({ browser_id?, tab_id?, reload?, ignore_cache?, categories? }?) -> Tracing.start
  With tab_id in your profile: traces that tab through its extension. Browser-wide: pass browser_id ("edge") and no tab.
- browser.traceStop(file_path? | { file_path?, browser_id? }?, browser_id?) -> { file_path, bytes, duration_ms, event_count, long_task_count, max_task_ms, ttfb_ms, fcp_ms, lcp_ms, dcl_ms, load_ms, cls, data_loss_occurred, metrics_source, top_categories }
  Stops the running trace (browser_id picks one when several run).
- browser.cleanup() -> closes all non-handed-off tabs opened in this session`,

	"tab": `TabHandle methods (returned by browser.tabs() / browser.open() / browser.tab(id)):
Properties: id, target_id, browser_id, profile, visible (after open), type, title, url, active, handed_off
Navigation & lifecycle:
- tab.goto(url) | tab.reload() | tab.back() | tab.forward() | tab.close()
- tab.markHandoff() (sync; keeps tab open for the user after session(done))
Inspection & scripting:
- tab.snapshot({ diff?: true, max_elements?: 500, max_text?: 50000 }?) -> incremental AX tree + refs
- tab.screenshot({ full_page?, clip_x?, clip_y?, clip_width?, clip_height?, scale?, locator?, padding? }?) -> pass result to emitImage(shot, label) or fs.write(path, shot)
- tab.eval(scriptOrFn, ...args) -> evaluates JS string or (fn, ...args) in page context (args are serialized across the VM boundary, e.g. tab.eval((id) => fetch('/api/' + id), id))
- tab.cdp(method, params?) -> raw page-target CDP command
Locators (sync handle -> async actions with auto-wait):
- tab.locator(css | { role?, name?, exact?, text?, label?, placeholder?, css?, ref?, nth?, timeout_ms? })
- tab.getByRole(role, name? | { name?, exact?, nth?, timeout_ms? }?)
- tab.getByText(text, { exact?, nth?, timeout_ms? }?)
- tab.getByLabel(label, { exact?, nth?, timeout_ms? }?)
- tab.getByPlaceholder(placeholder, { exact?, nth?, timeout_ms? }?)
Direct actions:
- tab.click(ref | actionOpts) | tab.fill(ref, text) | tab.press(key, ref?) | tab.scroll(dx, dy) | tab.handleDialog(accept?, prompt_text?) | tab.action(actionOpts)
DevTools:
- tab.network({ resource_types?, url_contains?, include_preserved?, failed_only?, limit? }?)
- tab.networkBody(request_id) -> { request_id, body, base64_encoded? }
- tab.console({ levels?, limit? }?)
- tab.emulate({ width?, height?, device_scale_factor?, mobile?, touch?, landscape?, clear_viewport?, cpu_throttling_rate?, network_preset?, color_scheme?, reduced_motion?, forced_colors?, user_agent?, geolocation?, extra_headers? })
- tab.css(cssSelector | locatorObj) -> { selector, inline, matched, computed }
- tab.heapSnapshot(file_path?) (owner only: uses the browser's remote debugging port) | tab.logpoint(url, line1Based, expr, col0Based?) | tab.screencastStart({ max_width?, max_height?, quality? }?) | tab.screencastStop()`,

	"locator": `LocatorHandle methods (returned by tab.locator / getByRole / getByText / getByLabel / getByPlaceholder):
- loc.click() | loc.doubleClick() | loc.hover()
- loc.fill(text) | loc.type(text) | loc.press(key) | loc.select(option) | loc.check(checked?)
- loc.uploadFiles(pathsArray)
- loc.waitFor({ timeout_ms? }?)
- loc.screenshot({ scale?, padding? }?) -> pass result to emitImage(shot) or fs.write(path, shot)
- loc.nth(index) -> returns narrowed LocatorHandle`,

	"desktop": `desktop SDK (native Windows Rust WGC + UI Automation):
- desktop.targets({ pid?, title?, process? }?) -> { displays, windows: [{ target_id, pid, process, title, bounds, state, active }] }
- desktop.state({ control_id?, target_id?, display_id?, region?, image?, cursor?, elements?: "all"|"interactive"|"none", name?, role?, automation_id?, max_elements?, offset?, max_width?, max_height? }?) -> pass to emitImage()
- desktop.wait({ target_id, name?, automation_id?, role?, until?: "present"|"absent", timeout_ms?, image? })
- desktop.action({ kind, control_id?, target_id?, state_id?, ref_id?, x?, y?, to_x?, to_y?, duration_ms?, button?, text?, key?, scroll_x?, scroll_y?, bounds?, show? })
  Semantic kinds (no control_id): invoke, toggle, select, expand, collapse, set_value, scroll_into_view, scroll_by, place
  Physical kinds (require control_id + state_id): click, double_click, move, drag, type_text, press_key, scroll (activate needs control_id + target_id)
- desktop.control("status" | "acquire" | "release", { control_id?, label? }?)`,

	"img": `img & emitImage:
- img.read(path, { max_bytes?, max_pixels?, crop_x?, crop_y?, crop_width?, crop_height?, max_width?, max_height? }?)
- emitImage(imgOrShotOrPath, label?) -> attaches native MCP ImageContent (returns { emitted: bool, ... })`,

	"files": `Inbound files (chat host -> local machine via run.files / _meta["openai/fileParams"]):
- Pass user-uploaded or generated attachments in the optional run(files: [...]) parameter.
- lrmcp automatically downloads and stages them locally before executing your JS cell.
- Inside JS, read globals:
  - inputFiles: Array<{ file_id, name, path, mime_type, size, sha256 }> (always an array; [] if none)
  - inputFile:  inputFiles[0] || null
- Example:
  await proc.run("pwsh", ["-NoProfile", "-Command", "Copy-Item -LiteralPath '" + inputFile.path + "' -Destination 'D:\\Downloads\\saved.png'"]);
  const im = await img.read(inputFile.path); emitImage(im, "echo");`,

	"workflows": `workflows SDK (saved reusable run workflows with automatic Git history):
- workflows.list() -> Promise<WorkflowDefinition[]>
- workflows.call(name, args?, browser_id?, tab_id?) -> Promise<any> (browser_id & tab_id required for tab-scoped workflows)
- workflows.save(name, definition, script, commit_message?) -> Promise<{ name, scopes, disabled, definition_path, script_path }> (validates, hot-reloads, auto-commits to workflows Git repo; blocked in read-only mode)
- workflows.setEnabled(name, enabled) -> Promise<{ name, disabled }>
- workflows.delete(name) -> Promise<{ deleted, name }>`,

	"utils": `Built-in helpers & Web globals:
- print(...args) / console.log(...args) -> appends line to cell.output
- write(...args) -> appends raw text without trailing newline
- sleep(ms) -> Promise<true> (capped at 300000ms)
- setTimeout(fn, ms, ...args) / clearTimeout(id)
- URL / URLSearchParams / atob(b64) / btoa(str)
- Intl.DateTimeFormat & Date.prototype.toLocale{,Date,Time}String (embedded IANA tzdata; valid timeZone honored, invalid timeZone throws RangeError)
- help(topic?) -> returns SDK documentation string`,
}

func lookupHelp(topic string) string {
	t := strings.ToLower(strings.TrimSpace(topic))
	if t == "" {
		return helpIndex
	}
	if doc, ok := helpTopics[t]; ok {
		return doc
	}
	// Map sub-topics like "fs.read", "proc.run", "browser.open", "tab.snapshot"
	if dot := strings.IndexByte(t, '.'); dot > 0 {
		prefix := t[:dot]
		if doc, ok := helpTopics[prefix]; ok {
			return doc
		}
	}
	if t == "emitimage" || t == "image" {
		return helpTopics["img"]
	}
	if t == "inputfile" || t == "inputfiles" || t == "inbound" || t == "upload" {
		return helpTopics["files"]
	}
	if t == "print" || t == "sleep" || t == "write" || t == "console" || t == "help" {
		return helpTopics["utils"]
	}
	return "Unknown help topic " + topic + ".\n\n" + helpIndex
}
