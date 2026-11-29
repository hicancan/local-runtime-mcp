# Privacy

Effective date: November 29, 2026

Local Runtime MCP is self-hosted software. The operator's runtime handles tool inputs and returns results through the connection chosen by the caller. The project operates no runtime hosting, analytics, telemetry collection, or storage service that receives tool data.

## Tool data

| Domain | Data processed and returned when requested |
| --- | --- |
| Process | Program paths, arguments, directories, environment overrides, session IDs, stdin, bounded stdout and stderr, and exit status. |
| Filesystem | Paths, directory entries, file content and metadata, hashes, search results, and requested mutations. |
| Image | Local image data, optional transformations, and native image blocks. |
| Computer | Window titles and identities, screen pixels, UI Automation elements, task labels, input, and control state. |
| Browser | Profile instance IDs and labels, tab titles and URLs, page observations, script results, screenshots, and requested actions. |

Invoked programs and browser pages follow their own settings and privacy policies. Browser profiles can access the same remote account even when stored separately.

## Connections

Local stdio uses local pipes. A remote tool request and its response travel through the authenticated entry point used by the caller, including the selected OpenAI or Cloudflare infrastructure where applicable. External MCP clients and tunnel providers may process request content or connection metadata according to their policies.

With OAuth enabled, the client exchanges its registration identity, callback URI, authorization parameters, code, and tokens with the runtime. The operator provides an approval key on the runtime's consent page. The configured HTTPS transport carries that traffic.

The optional top-level browser SDK bridge relays explicit workflow requests and results. The installed extension supplies the origin of the actual sender to the runtime. The runtime checks the website grant before executing a workflow. An authorized workflow can inspect the relevant page within its configured scope.

The workflow library is local. An operator-requested Git import contacts the chosen source repository, and configured cloud sync transfers repository contents and history to or from the selected remote under that provider's policy.

## Local storage and retention

| Location | State |
| --- | --- |
| Adjacent `local-runtime-mcp.yaml` | Persistent tunnel configuration, caller policies and bindings, local credentials, registered OAuth client credentials and callback URIs. |
| `lrmcp-oauth-grants.json` | Digests and expiry metadata for valid OAuth grants. Pending consent and OAuth authorization codes remain in memory. |
| Unpacked extension and browser profile storage | Loopback bridge settings, the configured credential, and the stable extension instance identity. |
| Process and desktop memory | Active calls, bounded output, control state, tab handles and coordination state, cleared during normal shutdown. |
| `lrmcp-audit.db` and `lrmcp-blobs/` | Local task and tool activity, including bounded arguments, results, and preview images. The audit store prunes old events and supports deletion through Studio and the audit CLI. Credential-shaped fields are masked. Arbitrary output can contain private content. |
| `lrmcp-inbound` | Locally staged files explicitly transferred through MCP. Retention is bounded. |
| Workflow directory | Definitions, scripts, and their local Git history. |
| Temporary helper directories | Extracted native desktop worker and temporary Cloudflare token file. Normal shutdown removes temporary helpers. |
| Machine files and browser data | Requested file changes, downloaded content, browser history, and program artifacts persist according to their own application and settings. |

The operator chooses which callers and providers connect, which account runs the host, and which browser profiles load the extension. Protect the portable directory and its contents when moving it between machines. Provider logs, MCP conversation history, terminals, and other applications have independent retention. Forced termination can leave temporary files behind.

## Questions and updates

Privacy-relevant changes are recorded here and in the public Git history. Send questions to [mail@hicancan.top](mailto:mail@hicancan.top). See [SECURITY.md](SECURITY.md) for vulnerability reporting.
