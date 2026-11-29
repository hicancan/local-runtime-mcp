# 连接与 OAuth

[English](connections.md) · **简体中文**

本机 MCP 客户端和远端连接接入同一个 lrmcp 守护进程。MCP 提供 `run`、`wait`、`session`，以及调用方策略允许的已保存工作流。接入同一主机的客户端共享进程会话、浏览器实例和桌面协调。Studio 和 `lrmcp audit` 可查阅本机活动记录。

## 启动运行时与管理隧道

```powershell
./lrmcp.exe start
./lrmcp.exe ui
./lrmcp.exe tunnel status
```

`lrmcp start` 默认启动仅本机可用的守护进程。在本机 MCP 客户端的设置中，将 `lrmcp serve --transport stdio --agent workstation` 配为启动命令。客户端自动拉起的守护进程也只提供本机服务。

在 `local-runtime-mcp.yaml` 中配置服务商，到 Studio 的「外部接入」添加或启用对应绑定，再到「连接状态」允许或关闭本次运行的通道。关闭通道时会保留调用方和绑定设置。Cloudflare 和 OpenAI 可以同时运行。也可以用下列命令在启动时授予许可，或向已运行的守护进程追加许可。

```powershell
# 只允许 Cloudflare
./lrmcp.exe start --tunnel cloudflare

# 为当前守护进程同时许可两条通道
./lrmcp.exe start --tunnel cloudflare --tunnel openai
```

`--tunnel` 可选 `cloudflare`、`openai` 或 `http`，可重复传入。命令会给正在运行的守护进程追加许可，无需重启。一条通道既有许可，又有启用且未过期的调用方和接入绑定时才会启动。最后一条有效绑定停用或过期后关闭该通道，本机客户端继续运行。

「连接状态」显示服务商配置要求、本次运行的通道许可、接入需求和实际状态。要单独关闭某条通道，可在此操作，守护进程继续运行。Cloudflare 转发到本机回环源站，默认是 `127.0.0.1:9316`。OpenAI 使用独立的私有回环端点。`lrmcp stop` 会停止守护进程并清除全部进程许可。Windows 登录计划任务只需配置 `start --tunnel cloudflare` 即可恢复 Cloudflare。

升级尚未使用调用方清单的旧配置时，原有凭据和权限会转换成停用的绑定。在「外部接入」启用需要的连接。已有调用方清单的配置会保留各条绑定的启停状态。

## 凭据与调用方策略

| 凭据 | 用途 |
| --- | --- |
| Cloudflare Tunnel Token | 供本机 `cloudflared` 连接托管隧道。 |
| OpenAI Tunnel ID 与 API Key | 供本机转发程序连接对应的 OpenAI 隧道。 |
| 命名 Bearer 令牌 | 公网 HTTP 网关用来识别特定调用方的接入绑定。 |
| OAuth Client ID 与 Secret | 换取令牌时认证已注册的 MCP 客户端。 |
| OAuth 所有者批准密钥 | 操作人在 lrmcp 授权页确认同意。 |
| OAuth Access Token 与 Refresh Token | 携带现有授权或续期。 |
| 本机应用及浏览器桥令牌 | 供对应的本机应用或扩展认证。 |

多个调用方可以用各自凭据通过同一条 Cloudflare 隧道。同一个调用方也可以有多条接入绑定，共用工具权限。将 OpenAI 原生隧道入口分配给它代表的调用方。会话显示名用于查看审计活动。

## 注册 OAuth MCP 客户端

1. 将 Cloudflare 公网主机名的全部路径转发到对应的 HTTP 回环源站，供 MCP、OAuth 发现、授权及令牌端点共用。在运行时配置中填写 `http.public_host` 和 `cloudflare.tunnel_token`。
2. 在客户端填写 MCP 地址 `https://mcp.example.com/mcp` 并取得 OAuth 回调 URI。
3. 在本机注册准确的回调地址。可以多次传入 `--redirect-uri`，为同一个注册身份放行多个回调地址。

   ```powershell
   ./lrmcp.exe setup oauth --client-name workstation --redirect-uri "https://<client-host>/<oauth-callback>"
   ```

4. 守护进程已经运行时，重启以加载注册信息。到「外部接入」将注册项分配给调用方并启用绑定，到「连接状态」允许 Cloudflare，也可执行 `lrmcp start --tunnel cloudflare`。将生成的 Client ID 与 Secret 填入客户端，在 lrmcp 的同意页核对主机名与客户端身份，输入所有者批准密钥。
5. 用该调用方权限允许的一个工具验证连接。

命名令牌可接入与 OAuth 相同的 HTTP 网关。在 Studio 可以在线签发，也可以执行 `lrmcp setup remote-token --id worker-ro --read-only`。命令行新建的绑定默认停用。在已有守护进程运行的情况下，重启加载后到「外部接入」启用。客户端通过 `Authorization: Bearer <token>` 发送，签发输出留在本机保管。

## 授权生效与到期

OAuth 使用授权码流程、S256 PKCE、精确回调匹配、所有者确认和刷新令牌轮换。待处理同意流程与授权码保留在内存中。有效授权以令牌的 SHA-256 摘要保存在 `lrmcp-oauth-grants.json` 中，可跨重启使用，连续 30 天未刷新后过期。已注册的客户端凭据和所有者批准密钥保留在本机配置中。

调用方策略决定可以使用的操作。「仅指定工作流」按选定名单放行，空名单代表零工作流权限。停用一条接入会保留同一通道上的其他绑定。停用调用方会阻止其全部接入，各条接入设置继续保留。

多客户端可按[并发验收](concurrency-acceptance.zh-CN.md)检查同机共享。多台机器分别使用独立的主机实例和路由，进程与浏览器标识归签发它们的主机所有。
