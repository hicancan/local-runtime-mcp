# 双会话并发验收

在两条独立的 MCP 会话中检查同一个 lrmcp 守护进程。两个会话可走同一条隧道，也可分别走 OpenAI Tunnel 和 Cloudflare。两方均使用有权运行以下操作的调用方接入。在例行验收中只操作新建的测试标签和测试进程。

## 准备

- Windows 主机需要 `pwsh`。让运行时和浏览器扩展保持连接，关闭扩展 Worker 的调试窗口。
- 在两条 MCP 会话分别用 `session(action="start")` 建立测试任务，分别命名为「并发 A」「并发 B」。后续 `run` 调用使用各自的 `session_id`。
- 两方同时开始。会话 A 选择按 `browser_id` 排序后第一项，B 选择第二项。在线和扩展版本可用性由 `await browser.status()` 确认。只有一个在线实例时，B 跳过跨浏览器路由验收。

## 两方执行同一组步骤

1. 用 `run` 启动自己的测试进程。会话 B 将代码中的 `marker` 改成 `"B"`。保留进程 ID、输出游标和第一条输出，后续在任务的持久 JS 会话中复用这些变量。

   ```js
   const marker = "A";
   const command = "1..120 | ForEach-Object { Write-Output ('" + marker + " tick={0} time={1}' -f $_,[DateTimeOffset]::UtcNow.ToString('o')); Start-Sleep -Seconds 1 }";
   let processResult = await proc.run("pwsh", ["-NoProfile", "-Command", command], {
     io_mode: "pipe", timeout_seconds: 240, yield_time_ms: 1000,
   });
   const processID = processResult.session_id;
   let combined = processResult.stdout;
   print(processResult);
   ```

2. 先在至少 90 秒内交替查询自己的进程和 `browser.status()`。每次保留选定浏览器的 `connected`、`extension_version`、`last_seen`。在空闲观察窗口内只查询连接状态。
3. 用以下代码继续收集进程输出。每次成功后推进游标。读取失败时可沿用最后成功的游标，结果不明的首次启动应先核对进程状态。

   ```js
   processResult = await proc.continue({
     session_id: processID, output_cursor: processResult.output_cursor, yield_time_ms: 10000,
   });
   combined += processResult.stdout;
   print(processResult);
   ```

4. 空闲窗口结束后可测试路由。用 `browser.open("https://example.com/", { browser_id: 选定ID, active: false })` 新开测试页面，执行 `tab.snapshot({ max_elements: 20, max_text: 1000 })`，验证页面内容和 `tab.browser_id`，随后用 `tab.close()` 关闭自己的测试标签。
5. 两方可另测桌面控制。通过 `desktop.control("acquire", { label: "并发 A" })` 或对应的 B 标签申请控制权，不发出桌面输入。一方持有期间，另一方验证申请返回占用状态，并用 `desktop.control("status")` 查看占用标签。成功取得控制权的一方以 `desktop.control("release", { control_id })` 释放自己获得的令牌。
6. 进程结束后验证 `combined` 中 tick 1–120 完整、标签一致，记录首末 UTC 时间、`duration_ms`、`exit_code`。如需中止，仅对自己创建的进程使用 `proc.kill(processID)`。完成后调用 `session(action="done", session_id=自己的任务ID)`。

## 合并判定

| 项目 | 所需证据 |
| --- | --- |
| 空闲连接 | 空闲观察期间选定浏览器保持在线，扩展连接的 `last_seen` 多次推进。 |
| 进程并发 | A、B 的 tick 时间重叠，输出各自完整、有序。 |
| 浏览器路由 | A、B 的测试页面分别属于预先选定的两个 `browser_id`，都能返回预期页面内容。 |
| 桌面互斥 | 一方持有时，另一方申请得到占用状态，且标签指向同一次测试的另一方。 |

报告里区分通过、失败和未覆盖，保留异常原文及时间。桌面控制令牌、配置凭据和页面隐私数据留在本机。
