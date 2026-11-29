# Connections and OAuth

**English** · [简体中文](connections.zh-CN.md)

Local and remote MCP clients reach the same running lrmcp host. MCP provides `run`, `wait`, and `session`, plus saved workflow tools subject to the caller's policy. The host shares its browser instances, process sessions, and desktop coordination. Studio and `lrmcp audit` show local activity.

## Start the host and manage tunnels

```powershell
./lrmcp.exe start
./lrmcp.exe ui
./lrmcp.exe tunnel status
```

`lrmcp start` starts the daemon for local use. In a local MCP client's settings, use `lrmcp serve --transport stdio --agent workstation` as the launch command. An automatically started daemon also runs local-only.

Configure providers in `local-runtime-mcp.yaml`. In Studio's **External Access** page, add or enable a caller binding for the desired transport. In **Connection Status**, allow or close that transport for the current daemon. Closing it leaves the underlying caller and binding settings intact. Cloudflare and OpenAI can run concurrently. For command-line startup or to add permits to a running daemon, use `start --tunnel`.

```powershell
# Permit Cloudflare only
./lrmcp.exe start --tunnel cloudflare

# Permit two routes for this daemon
./lrmcp.exe start --tunnel cloudflare --tunnel openai
```

The flag accepts `cloudflare`, `openai`, or `http` and is repeatable. An explicit request adds those permits to the running process without restarting it. A route opens once it is permitted and needed by an enabled, unexpired caller and binding. Disabling the last binding or letting it expire closes the route. Local clients stay attached as transports change.

**Connection Status** shows provider prerequisites, permits, binding demand, and runtime state. Use it to close an individual route while the daemon stays up. Cloudflare forwards to its loopback HTTP origin, normally `127.0.0.1:9316`. OpenAI uses a separate private loopback endpoint. `lrmcp stop` shuts down the daemon and clears all permits. To restore Cloudflare at Windows logon, use only `start --tunnel cloudflare` in the scheduled task.

Upgrading a configuration from before the explicit caller catalog imports the old credentials and policies as inactive bindings. Enable the intended connections in **External Access**. An existing explicit catalog retains its configured binding states.

## Credentials and caller policy

| Credential | Role |
| --- | --- |
| Cloudflare Tunnel Token | Allows the local `cloudflared` companion to connect the managed tunnel. |
| OpenAI Tunnel ID and API key | Allow the local forwarding client to connect the configured OpenAI tunnel. |
| Named Bearer token | Identifies a specific caller binding to the public HTTP origin. |
| OAuth client ID and secret | Authenticate the registered MCP client during token exchange. |
| OAuth owner approval key | Confirms the operator's consent on lrmcp's authorization page. |
| OAuth access and refresh tokens | Carry or renew an authorized client's access. |
| Local client or browser bridge token | Authenticates the corresponding local app or installed extension. |

Several callers can use the same Cloudflare tunnel with distinct credentials. A caller can have several bindings that share one tool policy. Assign the native OpenAI entry point to the caller it represents. Audit display labels identify sessions for inspection.

## Register an OAuth MCP client

1. Route the entire Cloudflare hostname to the configured HTTP origin. MCP and OAuth discovery, consent, and token routes use the same hostname. Set `http.public_host` and `cloudflare.tunnel_token` in the runtime configuration.
2. Enter `https://mcp.example.com/mcp` as the client's MCP URL and obtain its OAuth callback URI.
3. Register the exact URI locally. Repeat `--redirect-uri` to permit additional callbacks for the same registered client.

   ```powershell
   ./lrmcp.exe setup oauth --client-name workstation --redirect-uri "https://<client-host>/<oauth-callback>"
   ```

4. Restart an already running daemon to load the OAuth registration. In **External Access**, assign the registration to a caller and enable its binding. Allow Cloudflare in **Connection Status** or with `lrmcp start --tunnel cloudflare`. Enter the generated client ID and secret in the client. On lrmcp's consent page, check the hostname and client identity and provide the owner approval key.
5. Verify the connection with a tool allowed by the caller policy.

Clients can also use a named binding alongside OAuth on the same gateway. Issue a token live in Studio, or create one with `lrmcp setup remote-token --id worker-ro --read-only`. A new CLI-created binding starts disabled. Restart an already running daemon to load it, then enable it in **External Access**. Send `Authorization: Bearer <token>` from the client and keep issuance output private.

## Authorization lifecycle

OAuth uses Authorization Code with S256 PKCE, exact callback matching, owner consent, and rotating refresh tokens. Pending consent and authorization codes stay in memory. Active grants are saved as SHA-256 token digests in `lrmcp-oauth-grants.json`. A grant can survive a restart and expires after 30 days without a refresh. Client credentials and the owner approval key remain in the adjacent configuration.

The caller's policy determines the allowed operations. Workflow-only policies allow the selected workflows. An empty list permits none. Disabling one binding preserves other bindings on the same route. Disabling a caller stops its bindings and preserves their individual settings.

For cross-client acceptance, use the [concurrency exercise](concurrency-acceptance.zh-CN.md). Use distinct hosts and routes when connecting independent machines. Process and browser handles belong to the host that issued them.
