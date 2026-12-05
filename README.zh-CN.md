<div align="center">

# Local Runtime MCP (`lrmcp`)

**一枚单文件常驻守护进程，通过 3 个正交原语（`run` · `wait` · `session`）、自带每工作流独立 Git 历史的 `workflows/` 工作流库与统一外部授权面，掌控你的本机进程、原子文本/二进制文件、原生根级 Chrome DevTools（CDP + `Tracing.start`）与 Windows 桌面。**

[![Release](https://img.shields.io/github/v/release/hicancan/local-runtime-mcp?style=flat-square)](https://github.com/hicancan/local-runtime-mcp/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/hicancan/local-runtime-mcp/ci.yml?branch=main&style=flat-square&label=CI)](https://github.com/hicancan/local-runtime-mcp/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-AGPL--3.0--only-blue?style=flat-square)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Rust](https://img.shields.io/badge/Rust-Windows%20UIA-DEA584?style=flat-square&logo=rust&logoColor=black)](native/computer-windows)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux-555?style=flat-square)](#安装与构建)

[English](README.md) · **简体中文**

[为什么选 `lrmcp`](#为什么选-lrmcp) · [大一统架构](#大一统架构) · [3 个正交原语](#3-个正交原语) · [快速上手](#快速上手) · [远程隧道与 OAuth](#远程隧道与-oauth) · [工作流与外部接入](#工作流与外部接入) · [活动台与审计](#活动台与审计) · [安全与许可](#安全隐私与许可)

</div>

---

## 为什么选 `lrmcp`

传统 MCP 方案把几十个扁平单步工具塞进各自独立的 Node/Python 子进程：每读一个文件、点一次按钮、查一条网络请求都要往返大模型一轮，把几十 KB 原始 DOM 和 JSON 倒进上下文；每换一个 IDE 或重启会话，Edge/Chrome 还得反复弹一次远程调试授权框。

`lrmcp` 用一个 Go 守护进程托管 Windows UIA、SQLite 审计库和本机活动台。MCP 接口由三个内置原语和调用方获准使用的工作流组成。

| 维度 | 传统扁平 MCP / `chrome-devtools-mcp` | `lrmcp`（v19） |
| --- | --- | --- |
| **工具门面** | 25–40 个零散工具，Schema 臃肿、单步串行往返 | **3 个正交原语**（`run`、`wait`、`session`）+ 自带独立 Git 历史的可复用 `workflows/` 工作流 |
| **并发与状态** | 每步来回刷大模型，中间数据撑爆上下文 | **按会话常驻的并发 JS 引擎**（`Promise.allSettled`、AST 跨轮持久化、裸表达式回显）——内存内过滤，只吐精炼结果 |
| **浏览器与 DevTools** | 每端独立 `npx`/Node 进程，换端反复弹窗 | **扩展就是每个浏览器身份的 CDP 端点**：安装时同意一次，此后永不弹“允许”，后台开页不抢焦点，只够得着本身份的标签，全端共享。完整 DevTools + 单标签 `Tracing` + 内核 Performance API + 缩放感知元素截图 + **AX 增量 Diff（体积 -77.8%）**；远程调试端口只用于堆快照、整浏览器追踪和无头沙盒 |
| **配套浏览器扩展** | 沉重的 `debugger` 调度器 | 每个身份一个扩展：CDP 端点、Web Bridge、当前网站接入、原生 `tabGroups` |
| **跨域协同与云端** | 仅限本地浏览器，各工具割裂 | 原生 `proc`（pipe/PTY）、SHA-256 原子文本与二进制 `fs`、`img`、Rust Windows WGC/UIA 桌面控制，以及可独立启停并配置调用方的 **OpenAI 和 Cloudflare 隧道** |
| **治理与任务总线** | 无跨端任务审计、轮询脚本泛滥、常留僵尸页 | 嵌入式 **SQLite WAL + FTS5 审计与跨端任务信道**（`session` 委派回执 + 零轮询 `wait`）、本机 `/ui` 活动台、`session(done)` 自动回收临时页、**零外部遥测** |

---

## 大一统架构

全机共用一个用户会话守护进程，托管本机接口（`127.0.0.1:9317`）、扩展回环桥（`127.0.0.1:9315`，每个浏览器身份里的扩展连到这里，把本身份以 CDP 提供出来）、只在浏览器根级才能做的事所用的远程调试端口，以及远程通道。Cloudflare 的回环源站默认是 `127.0.0.1:9316`。关闭 IDE 后，守护进程和浏览器会话继续运行。

```mermaid
flowchart TB
    subgraph Callers["① 调用方与接入"]
        Local["本地客户端<br/>IDE / CLI / WSL<br/>无状态 stdio 薄代理 → :9317"]
        Cloud["云端调用方<br/>OpenAI Tunnel 或经 :9316 的 Cloudflare<br/>按凭据识别接入绑定"]
        Scoped["本机应用与管理端<br/>应用令牌 · 本机 /ui"]
    end

    subgraph Runtime["② 本机唯一常驻核心（lrmcp 单二进制） ⇄ 零 debugger 轻扩展"]
        direction LR
        subgraph Daemon["lrmcp Go 单二进制守护进程（用户会话常驻）"]
            MCP["3 个内置原语<br/>run · wait · session<br/>+ 已授权的工作流"]
            VM["有状态并发 JS 编排引擎（Goja AST）<br/>跨轮变量/类常驻 · Promise.allSettled<br/>严格 snake_case · help() · Web 全局对象"]
            CDP["原生 Go 浏览器根级 CDP 引擎<br/>全端共享单 WS · 零竞态开页<br/>AX Diff · Network · CSS · Tracing.start"]
            GOV["主权治理与审计<br/>SQLite WAL + FTS5 · /ui 活动台<br/>临时页自动回收 · SDK 级只读沙箱"]
            MCP --> VM
            VM --> CDP
            VM -. 审计流 .-> GOV
        end
        Ext["浏览器扩展（每个身份一个）<br/>CDP 端点 · Web Bridge (:9315) · 当前网站接入 · 标签组"]
        Daemon <-->|":9315 本机回环 WS+HTTP"| Ext
    end

    subgraph World["③ 对称的能力世界（通用探索 → 编译沉淀 → 全端复用）"]
        OS["本机操作系统<br/>proc · fs · desktop (Rust UIA) · img"]
        Browser["Chromium 浏览器身份<br/>经各自扩展的 CDP"]
    end

    Local --> MCP
    Cloud --> MCP
    Scoped --> MCP
    VM -->|"原生 Go + 内嵌 Rust UIA"| OS
    CDP ==>|"经扩展的 CDP（不弹窗）"| Browser
    Browser -. "Web Bridge（网页调本机 / 跨站互调）" .-> Ext
```

---

## 3 个正交原语

| 原语 | 职责 |
| --- | --- |
| **`run(title, code, done_title?, yield_ms?, max_output_bytes?)`** | 在当前会话的持久 JS 虚拟机里并发调度 `proc`、`fs`（文本 + 二进制）、`browser`、`desktop`、`img`、`workflows`（`list`/`call`/`save`/`setEnabled`/`delete`）、`emitImage`、`print`、`sleep`、`help()` 以及标准 Web 全局对象（`URL`、`URLSearchParams`、`atob`、`btoa`、`setTimeout`、内嵌 IANA `tzdata` 的 `Intl.DateTimeFormat` 与 `Date.toLocale*String`）。顶层 `let`/`const`/`var`/`function`/`class` 跨轮保留；末尾裸表达式自动回显在 `cell.value`。 |
| **`wait(cell_id \| session_id / agent_id / assignee / parent_id, ...)`** | 续接耗时较长的执行单元 `cell_id`、收集增量输出与图片或一键终止；**或**零轮询阻塞等待跨端审计会话命中 `until`（`waiting`/`done`/`error`）及错误增量事件。 |
| **`session(action='start'\|'update'\|'done'\|'get'\|'list', ...)`** | 单次只读查询可直接调用 `run` 免开闭会话；多步或跨端协作任务用 `start` 建立或委派命名任务线（`cwd`、`parent_id`、`assignee`、`prompt`、`artifacts`），在 Studio 顶部一键打开关联本地目录，`done` 时回传产物摘要并自动关闭未移交用户的临时标签页。 |

### 一轮调用，多域真并发示例

```js
// 在一次 `run` 内并发完成网页开页、本地配置按行读取、命令执行与全套只读检查：
const [tab, cfg, ver] = await Promise.all([
  browser.open("https://example.com", { active: false }),
  fs.read("D:\\Dev\\local-runtime-mcp\\config.example.yaml", { start_line: 1, end_line: 25 }),
  proc.run("lrmcp", ["version"]),
]);

const [snap, css, reqs] = await Promise.all([
  tab.snapshot({ diff: true }),                                  // 增量 AX Diff
  tab.css("a"),                                                  // 自动初始化 DOM + 计算/命中样式
  tab.network({ resource_types: ["document", "fetch", "xhr"] }), // 从第 0 字节捕获主文档
]);

// 末尾裸表达式自动回显到 cell.value，无需手写 print/return：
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
<summary><strong>内置 JS SDK 完整速查（在 <code>run</code> 内随时执行 <code>help(topic?)</code> 同样可得）</strong></summary>

所有 SDK 选项严格使用 `snake_case` 并开启 `DisallowUnknownFields`：传错参数立即附带正确签名报错，且无论是否被 `Promise.allSettled` 捕获，都会完整记入 `sub_ops` 与 `sub_op_errors`。

- **`proc`** — 原生进程与交互式 PTY（直接传 `(program, args)` 免去壳层转义）：
  - `proc.run(program, args?, { cwd?, env?, stdin?, keep_stdin_open?, timeout_seconds?, max_output_bytes?, max_output_tokens?, yield_time_ms?, io_mode?: "pipe"|"pty", columns?, rows? })`
  - `proc.run({ cmd, shell?: "pwsh"|"cmd"|"bash"|"sh", cwd?, env?, ... })`
  - `proc.continue({ session_id, output_cursor?, stdin?, close_stdin?, terminate?, yield_time_ms? })` · `proc.kill(session_id)`
- **`fs`** — 路径锁 + SHA-256 乐观锁原子文本与二进制文件系统：
  - `fs.list(path, { max_depth?, include_hidden?, max_entries? }?)`
  - `fs.stat(path, { with_sha256? }?)`
  - `fs.read(path, { encoding?: "utf8"|"bytes"|"base64", start_line?, end_line?, line_count?, max_bytes?, with_sha256? }?)`（1-based 闭区间）
  - `fs.write(path, contentOrBytesOrShot, { mode?: "create"|"replace"|"overwrite", expected_sha256?, create_parents? }?)`（直接接收 `string`、`Uint8Array`、`ArrayBuffer`、`{ base64 }` 或 `tab.screenshot()` 返回值）
  - `fs.patch(path, [{ before?, old, new, after? }], expected_sha256)`
  - `fs.search(path, query, { regex?, case_sensitive?, include_hidden?, max_results? }?)`
- **`browser` 与 `TabHandle`** — 经每个浏览器身份里的 lrmcp 扩展（`chrome.debugger`）走 CDP：
  - `browser.status()` · `browser.profiles()` · `browser.use(profile)` · `browser.connect(browser_id?)` · `browser.tabs(profile? | { profile?, include_workers? }?)`
  - **浏览器身份**（`edge/Default`、`chrome/Profile 6`）就是一份独立的登录与资料，它的扩展就是它的连接：扩展连上了，这个身份才可用，列出来的也只有它自己的标签。扩展是哪个身份靠证据而不是猜：lrmcp 给它一个随机串，扩展写进自己的存储，哪个身份目录的存储日志里出现这个串，它就是哪个身份。
  - `browser.open(url, { profile?, active?, session_name? }?)` 在唯一确定的身份里开页：先看参数，再看 `browser.use`，再看配置里的 `browser.default_profile`，只有一个已连上的身份时就用它；有多个又没设默认会直接报错并列出可选项，绝不猜。除非 `active: true`，新页都在后台打开、不抢焦点。返回的标签带 `.profile` 和 `.visible`。
  - lrmcp 在某个标签里干活时，浏览器会显示“已开始调试此浏览器”；标签空闲 15 秒就自动断开（已采集的网络、控制台记录保留），提示条随之自己消失。
  - `profile: "sandbox"` 是 lrmcp 自管的无头浏览器，资料目录独立且是空的：页面始终出帧（WebGL、动画、游戏都能试玩），也碰不到你的任何登录。远程调用方默认只有沙盒，要操作你已登录的身份得在 Studio 里单独授权。
  - 远程调试端口（`DevToolsActivePort`，浏览器 id 为 `edge`/`chrome`）只用于 `chrome.debugger` 做不到的事：`tab.heapSnapshot()`、整浏览器追踪和浏览器根级原始 CDP，这些每次浏览器运行可能要你点一次允许。
  - `browser.tab(id)` · `browser.cdp(method, params?, browser_id?)` · `browser.cleanup()`
  - `browser.traceStart({ browser_id?, tab_id?, reload?, ignore_cache?, categories? }?)` · `browser.traceStop(file_path?, browser_id?)`（给了你身份里的标签就经扩展追踪这个标签；不给标签则传浏览器 id，经端口做整浏览器追踪。`IO.read` 无损落盘原始轨迹 + 直接读取浏览器内核 Web Performance API：`ttfb_ms`、`fcp_ms`、`lcp_ms`、`dcl_ms`、`load_ms`、`cls`）
  - `tab.goto(url)` · `reload()` · `back()` · `forward()` · `close()` · `markHandoff()`
  - `tab.snapshot({ diff?: true, max_elements?, max_text? }?)` · `tab.screenshot({ full_page?, locator?, padding?, scale?, clip_x?, clip_y?, clip_width?, clip_height? }?)` · `tab.eval(jsOrFn, ...args)` · `tab.cdp(method, params?)`
  - 带自动等待的语义定位器：`tab.getByRole(role, nameOrOpts?)` · `getByText` · `getByLabel` · `getByPlaceholder` · `locator(css)` → `.click()` / `.doubleClick()` / `.hover()` / `.fill(t)` / `.type(t)` / `.press(k)` / `.select(o)` / `.check(b)` / `.uploadFiles(paths)` / `.screenshot({ padding?, scale? }?)` / `.waitFor({ timeout_ms? })` / `.nth(i)`
  - 全套 DevTools：`tab.network({ resource_types?, url_contains?, include_preserved?, failed_only?, limit? }?)` · `tab.networkBody(request_id)` · `tab.console({ levels?, limit? }?)` · `tab.emulate({ width?, height?, mobile?, cpu_throttling_rate?, network_preset?, color_scheme?, reduced_motion?, forced_colors?, user_agent?, geolocation?, extra_headers? })` · `tab.css(selectorOrLoc)` · `tab.heapSnapshot(file_path?)` · `tab.logpoint(url, line, expr, col?)` · `tab.screencastStart(opts?)` · `tab.screencastStop()`
- **`desktop`** — 内嵌 Rust Windows Graphics Capture（窗口被遮挡也能清晰抓帧）+ UI Automation（观察和语义控件操作绝不抢焦点；仅物理键鼠需借用独占令牌，屏幕底部带可随时点停的提示条）：
  - `desktop.targets({ pid?, title?, process? }?)` · `desktop.state(opts?)` · `desktop.wait(opts)` · `desktop.action(act)` · `desktop.control("status"|"acquire"|"release", opts?)`
- **`img` 与 `emitImage`** — `img.read(path, { max_bytes?, max_pixels?, crop_x?, crop_y?, crop_width?, crop_height?, max_width?, max_height? }?)` · `emitImage(imgOrShotOrPath, label?)` 直接回传原生 MCP 多模态图片。
- **`runtime` 与标准全局对象** — `runtime.info()`（版本、主机名、系统，以及本次调用的权限：是否只读、能用哪些浏览器身份） · `print(...)` · `sleep(ms)` · `setTimeout` / `clearTimeout` · `URL` / `URLSearchParams` · `atob` / `btoa` · `Intl.DateTimeFormat` / `Date.toLocale*String`（内嵌 IANA `tzdata`） · `help(topic?)`。

</details>

---

## 快速上手

### 1. 下载与初始化

从 [Releases](https://github.com/hicancan/local-runtime-mcp/releases/latest) 下载对应平台压缩包（或[从源码构建](#安装与构建)），解压到独立便携目录：

```powershell
# 1. 初始化本机面（127.0.0.1:9317），让所有客户端共享同一常驻守护进程
./lrmcp.exe setup local

# 2. 写出浏览器扩展（127.0.0.1:9315）：每个身份的 CDP 端点、Web Bridge、L 面板与标签分组
./lrmcp.exe setup browser
```

### 2. 在每个要交给 lrmcp 的浏览器身份里加载扩展

- 在这个身份里打开 `edge://extensions` / `chrome://extensions`，开启开发者模式，**加载解压缩的扩展**，选 `browser-extension` 目录。扩展申请的 `"debugger"` 权限就是你的一次性同意，此后这个身份随时可用、不再弹窗。
- 以后升级什么都不用做：`lrmcp setup browser` 会改写文件，旧版扩展发现版本不符会自己重新加载。
- 可选：只有需要堆快照、整浏览器追踪或浏览器根级原始 CDP 时，才去 `edge://inspect` / `chrome://inspect/#remote-debugging` 打开 **远程调试**；这些操作每次浏览器运行要点一次允许。

### 3. 接入任意本地 MCP 客户端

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

首个接入的 `stdio` 客户端会在需要时自动拉起仅本机可用的守护进程，自身作为代理接入。

---

## 远程隧道与 OAuth

`lrmcp start` 默认只启动本机服务。在 `local-runtime-mcp.yaml` 中配置服务商后，可在 Studio 的「连接状态」中分别启停 Cloudflare 和 OpenAI，也可以同时运行两条隧道。在「外部接入」中启用调用方及其绑定，调用方即可通过对应隧道访问。隧道可以在没有调用方时运行。

```powershell
./lrmcp.exe start --tunnel cloudflare
./lrmcp.exe ui
./lrmcp.exe tunnel status
```

`--tunnel` 可选 `cloudflare`、`openai` 或 `http`，可重复传入。守护进程已经运行时，`start --tunnel` 会直接启动指定的隧道。`lrmcp stop` 会停止守护进程及其隧道。Windows 登录时通过计划任务启动 Cloudflare，只需传入 `start --tunnel cloudflare`。

<details>
<summary><strong>OAuth、命名远端令牌与环境变量配置</strong></summary>

复制 `config.example.yaml` 为同目录 `local-runtime-mcp.yaml`（优先级：**命令行参数 > `LOCAL_RUNTIME_MCP_*` 环境变量 > YAML > 默认值**）：

```powershell
# 注册 OAuth 客户端（如 Gemini / ChatGPT 连接器）并绑定精确回调地址
./lrmcp.exe setup oauth --client-name gemini --redirect-uri "https://<callback-host>/<path>"
./lrmcp.exe setup oauth --client-name gemini --show

# 注册本机受控应用令牌
./lrmcp.exe setup client --id my-app
```

`setup oauth` 将注册凭据写入配置。守护进程已经运行时，重启以加载注册信息，再到 **Studio → 外部接入** 将 OAuth 注册项或 OpenAI 入口绑定到调用方。无交互的 HTTP 客户端可在同一页面签发 Bearer 令牌，将一次性显示的值保存到密钥源。

| 环境变量 | 对应 YAML 字段 |
| --- | --- |
| `LOCAL_RUNTIME_MCP_LOCAL_LISTEN` / `_LOCAL_TOKEN` | `local.listen` / `local.token` |
| `LOCAL_RUNTIME_MCP_BROWSER_LISTEN` / `_BROWSER_TOKEN` | `browser.listen` / `browser.token` |
| `LOCAL_RUNTIME_MCP_OPENAI_TUNNEL_ID` / `_API_KEY` | `openai.tunnel_id` / `openai.api_key` |
| `LOCAL_RUNTIME_MCP_HTTP_LISTEN` / `_PUBLIC_HOST` / `_AUTH` / `_BEARER_TOKEN` | `http.*` |
| `LOCAL_RUNTIME_MCP_OAUTH_OWNER_TOKEN` | `http.oauth.owner_token` |
| `LOCAL_RUNTIME_MCP_CLOUDFLARE_TUNNEL_TOKEN` / `_CLOUDFLARED` | `cloudflare.tunnel_token` / `cloudflare.binary` |
| `LOCAL_RUNTIME_MCP_CLIENT_TOKEN_<ID>` | `grants.clients` |

完整接入步骤见 [docs/connections.md](docs/connections.md)。

</details>

---

## 工作流与外部接入

- **工作流**。通过 `workflows.save` 或 Studio 保存脚本，每条工作流由一对 `<命名空间>/<名称>.{json,js}` 文件组成，并声明可用范围。Studio 支持启停、打开目录、查看每条工作流的 Git 历史、差异与回滚。`workflows.directory` 指向独立 Git 仓库，可从其他仓库按名称导入，也可绑定私有远端同步自己的工作流库。相同内容会跳过，同名冲突保留本机文件。
- **连接状态**。查看浏览器连接和隧道状态，分别启停各条隧道。
- **外部接入**。管理远端调用方、本机应用和网站的权限。远端调用方的每条接入均可独立启用或设定有效期。「仅指定工作流」按已勾选的名单生效，空名单代表零工作流权限。「停用全部调用方」会断开访问，保留服务商配置和各条接入的设置。

---

## 活动台与审计

每一次调用都按任务线沉淀进纯 Go 嵌入式 **SQLite WAL + FTS5** 审计库（`lrmcp-audit.db`），支持 `title` → `done_title` 双态摘要翻转、细粒度 `sub_ops` 耗时与错参追踪、跨端任务路由（`parent_id`/`assignee`/`prompt`/`artifacts`），以及空置 15 分钟自动衰减为 `idle`。

```powershell
# 打开仅本机可访问的活动台（http://127.0.0.1:9317/ui/）
./lrmcp.exe ui

# CLI 三层钻取与零轮询跨端等待
./lrmcp.exe audit list --limit 10
./lrmcp.exe audit events --session <ID> --compact
./lrmcp.exe audit show <EVENT_ID>
./lrmcp.exe audit search "example.com" --compact
./lrmcp.exe audit wait --session <ID> --until waiting,done,error
./lrmcp.exe audit tail
```

---

## 安装与构建

| 平台 | 进程、文件、图片 | 浏览器原生 CDP + DevTools | 桌面 UIA 控制 |
| --- | --- | --- | --- |
| **Windows amd64** | 完整支持 | Chromium 125+，经扩展（`DevToolsActivePort` 可选） | 内嵌 Rust WGC + UIA |
| **Linux amd64 / arm64** | 完整支持 | Chromium 125+，经扩展（`DevToolsActivePort` 可选） | 明确返回平台不可用 |

<details>
<summary><strong>从源码构建与测试（Go 1.27 · Node.js 24 · Rust 1.96）</strong></summary>

```powershell
# 1. 构建并测试瘦身浏览器扩展（同步更新 internal/version/version.go）
Push-Location browser-extension
npm ci && npm run build && npm test
Pop-Location

# 2. （Windows，仅在修改 Rust 桌面引擎时需要）构建内嵌工作器
./scripts/build-native.ps1

# 3. 运行全量测试并编译单文件二进制
go test -count=1 ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o lrmcp.exe ./cmd/lrmcp
```

</details>

---

## 安全、隐私与许可

- 通过认证的客户端以运行 `lrmcp` 的系统账户权限执行；本机面（`127.0.0.1:9317`）与扩展桥（`127.0.0.1:9315`）严格拒绝非回环主机、跨源请求与代理头。
- 远端请求遵守 `grants.remote` 下经认证的调用方权限，含 SDK 级只读限制。新签发的远端 Bearer 令牌和持久化的 OAuth 授权以 SHA-256 摘要保存。
- **零遥测、零静默上报**——除你主动插上的隧道之外，一切数据留在本地。
- 详见 [SECURITY.md](SECURITY.md)、[PRIVACY.md](PRIVACY.md) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- 遵循 [GNU AGPL v3.0 only](LICENSE) 开源许可。
