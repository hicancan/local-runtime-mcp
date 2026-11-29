# Connections and OAuth

**English** · [简体中文](connections.zh-CN.md)

Local and remote MCP clients reach the same running lrmcp host. MCP provides `run`, `wait`, and `session`, plus saved workflow tools subject to the caller's policy. The host shares its browser instances, process sessions, and desktop coordination. Studio and `lrmcp audit` show local activity.

## Start the host and manage tunnels

```powershell
./lrmcp.exe start
./lrmcp.exe tunnel up cloudflare
./lrmcp.exe tunnel up openai --ttl 2h
./lrmcp.exe tunnel status
./lrmcp.exe tunnel down openai
```

In a local MCP client's settings, use `lrmcp serve --transport stdio --agent workstation` as the launch command.

Tunnels can start or stop while local clients stay attached. Cloudflare forwards to the public-facing loopback HTTP origin, normally `127.0.0.1:9316`. OpenAI uses a separate private loopback endpoint. Use `lrmcp stop` to shut down the host and its tunnels together.

Configure providers in `local-runtime-mcp.yaml`. Studio's tunnel settings show their runtime state and lease. The external access page manages callers and their bindings. Closing a tunnel preserves caller policies and credential state. Opening it restores connectivity for bindings that remain authorized.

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

4. Enter the generated client ID and secret in the client. Check its caller policy and binding in Studio. On lrmcp's consent page, check the hostname and client identity and provide the owner approval key.
5. Verify the connection with a tool allowed by the caller policy.

Clients can also use a named binding alongside OAuth on the same gateway. Issue a token with `lrmcp setup remote-token --id worker-ro --read-only` and send it as `Authorization: Bearer <token>` from the client. Keep issuance output private. Provider credentials remain on the machine that runs the tunnel.

## Authorization lifecycle

OAuth uses Authorization Code with S256 PKCE, exact callback matching, owner consent, and rotating refresh tokens. Pending consent and authorization codes stay in memory. Active grants are saved as SHA-256 token digests in `lrmcp-oauth-grants.json`. A grant can survive a restart and expires after 30 days without a refresh. Client credentials and the owner approval key remain in the adjacent configuration.

The caller's policy determines the allowed operations. Workflow-only policies allow the selected workflows. An empty list permits none. Bindings can be disabled independently of their transports.

For cross-client acceptance, use the [concurrency exercise](concurrency-acceptance.zh-CN.md). Use distinct hosts and routes when connecting independent machines. Process and browser handles belong to the host that issued them.
