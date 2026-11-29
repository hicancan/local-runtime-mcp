# Security Policy

Local Runtime MCP runs with the permissions of its host account. A caller with full runtime access can start programs, access files and browser profiles, and operate the interactive Windows desktop. Limit caller policies to the operations they need.

## Supported versions

Security fixes are released on the latest version. Use the current [GitHub release](https://github.com/hicancan/local-runtime-mcp/releases/latest) when reporting or validating a vulnerability.

## Connection boundaries

Local and remote clients share one running host. Tunnel configuration grants the forwarding programs access to their providers. The caller's authenticated binding and policy determine its tool access.

| Connection | Boundary |
| --- | --- |
| Local stdio and owner HTTP | Local pipes or an authenticated listener restricted to loopback. |
| Public Streamable HTTP | Loopback origin with HTTP host and origin checks. Authenticated bindings use named Bearer tokens or OAuth. |
| Cloudflare Tunnel | `cloudflared` connects using its provider token and forwards to the public HTTP origin, where lrmcp authenticates the caller. |
| OpenAI Tunnel | The provider uses the configured Tunnel ID and API key. A fresh in-memory credential protects the separate private loopback hop. The entry point is bound to a configured caller. |
| Browser bridge | Authenticated loopback connection with extension instance and generation checks. The bridge relays the real sender origin for website SDK calls. |
| Scoped local app | An independent app token grants selected workflows on the owner loopback listener. |

Plain `lrmcp start` and auto-start through local stdio launch a local-only daemon. Remote access requires an explicit runtime permit and at least one enabled, unexpired caller and binding. Add or withdraw one transport's permit in Studio's **Connection Status**. The owner can also add permits with `lrmcp start --tunnel`. Cloudflare and OpenAI have separate permits and can run together. Transport permits end when the daemon stops, and changing a permit preserves the persistent caller policies and bindings.

Granting several bindings to one caller gives them the same tool policy. Workflow-only grants allow the selected names. Desktop control IDs, process session IDs, and browser handles coordinate work within the host account. Use distinct accounts or machines for separate trust boundaries.

## OAuth

Register the client's exact callback URI with `lrmcp setup oauth`. Restart a running daemon to load the registered credentials, then assign the registration to a caller in Studio. The runtime uses Authorization Code flow with S256 PKCE, owner consent, and refresh token rotation. Check the runtime hostname and registered client before providing the owner approval key on the consent page. Keep client secrets and the approval key in their respective clients and operator configuration.

Pending consent and authorization codes stay in memory. Valid OAuth token families persist as SHA-256 digests in `lrmcp-oauth-grants.json` and can survive a daemon restart. Disable the relevant binding to stop granting its access. Keep the configuration and backups private, and keep the output of setup commands off shared logs.

## Workflows and machine access

The website bridge checks the browser-reported origin against configured authorization. It accepts a workflow name and arguments. The runtime controls workflow targets and validates inputs and applicable page origins. A workflow script runs under its declared SDK scope. Review imported scripts before enabling them or granting callers access, especially when the workflow can read files, use desktop controls, or start programs.

Filesystem write and patch coordination applies to runtime operations. Invoked programs and external applications keep the authority of their own process and account. Browser profiles separate browser state and can still share online accounts. Desktop control coordinates exclusive input on the host's interactive desktop.

Protect the runtime configuration, extension setup files, local audit data, and Git credentials. Separate provider, caller, and browser bridge credentials. Shut down lrmcp when machine access is no longer needed. Use trusted package sources and verify the published SHA-256 values.

## Reporting a vulnerability

Report vulnerabilities privately using [GitHub private vulnerability reporting](https://github.com/hicancan/local-runtime-mcp/security/advisories/new). If that channel is unavailable, email [mail@hicancan.top](mailto:mail@hicancan.top).

Include the version, operating system, connection mode, reproduction steps, and impact. Redact credentials, control tokens, personal files, screenshots, and unrelated machine data. Keep undisclosed vulnerabilities out of public issues.

We aim to acknowledge a complete report within seven days and coordinate validation, remediation, release, and disclosure with the reporter.
