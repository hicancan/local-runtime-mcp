(() => {
  const I18N = {
    zh: {
      navWorkflows: '工作流',
      navAccess: '外部接入',
      navConnections: '连接状态',
      agentsHeading: 'Agents',
      searchPlaceholder: '搜索命令、网页、脚本或 Agent…',
      refresh: '刷新',
      exportJSONL: '导出 JSONL',
      kickSession: '断开会话',
      renameSession: '重命名',
      deleteSession: '删除会话',
      cleanFinished: '清理已完成',
      stopDesktop: '紧急收回键鼠',
      emptyTimelineTitle: '暂无活动记录',
      emptyTimelineSub: '该 Agent 执行 run / session 后，步骤会在这里实时出现。',
      emptySearchTitle: '没有匹配记录',
      emptySearchSub: '换一个关键词试试（支持中英文全文检索）。',
      ranOps: (n) => `运行了 ${n} 项操作`,
      argsLabel: '参数 (已脱敏)',
      resultLabel: '结果',
      errorLabel: '错误',
      readOnly: '只读',
      mutating: '可写',
      searchTitle: (q) => `全文检索：“${q}”`,
      justNow: '刚刚',
      showMore: (n) => `展开其余 ${n} 个会话`,
      showLess: '收起',
      untitledTask: (id) => `会话 ${id}`,
      deleteAgentTitle: '删除此 Agent 全部记录',
      deleteSessionTitle: '删除此会话记录',
      deleteAgentConfirm: (id, n) => `确认永久删除「${id}」下的全部 ${n} 个会话及记录？`,
      deleteSessionConfirm: (title) => `确认永久删除会话「${title}」及其全部记录？`,
      cleanFinishedConfirm: (id) => `确认清理「${id}」下所有已结束/空闲的会话？`,
      kickConfirm: '确认断开该会话并标记为已关闭？',
      renamePrompt: '输入新的会话名称：',
      toastDeleted: (s, e) => `已清理 ${s} 个会话 · ${e} 条记录`,
      toastDesktopStopped: '已紧急收回键鼠控制权',
      toastKicked: '会话已断开',
      toastSaved: '已保存并热生效',
      toastOpened: '已打开本地位置',
      toastCopied: '路径已复制',
      openDir: '打开目录',
      revealFile: '定位文件',
      openScript: '打开脚本',
      openDef: '打开配置',
      copyPath: '复制路径',
      // Workflows
      newWorkflow: '+ 新建工作流',
      importGit: '从 Git 导入',
      cloudSync: '云同步',
      wfEmptyTitle: '尚未沉淀工作流',
      wfEmptySub: '在 run 中使用 workflows.save(...)、点击右上角「从 Git 导入」拉取仓库，或直接新建可复用工作流。',
      importTitle: '从外部 Git 仓库导入工作流',
      importHint: '从仓库根目录或 workflows/ 导入。导入结果提交到本地工作流库。同名内容冲突时保留本地文件。',
      importUrlPlaceholder: 'Git 仓库地址，如 https://github.com/user/local-runtime-workflows.git',
      importRefPlaceholder: '分支或标签（可选，默认主分支）',
      importNamesPlaceholder: '工作流名称，逗号分隔（留空导入全部）',
      importNow: '立即导入',
      importing: '导入中…',
      toastImported: (n, skipped) => `已导入 ${n} 个工作流${skipped ? `，${skipped} 个内容相同` : ''}`,
      syncTitle: '个人工作流仓库云同步',
      syncHint: '可将本机 workflows 目录绑定到你的私有 Git 仓库（如 local-runtime-workflows），在多台设备间拉取与推送。',
      syncUrlPlaceholder: '远端仓库地址，如 https://github.com/hicancan/local-runtime-workflows.git',
      syncBind: '绑定远端',
      syncPull: '拉取 Pull',
      syncPush: '推送 Push',
      syncWorking: '同步中…',
      toastSynced: '远端同步已完成',
      tabCode: '代码与定义',
      tabGit: 'Git 历史',
      wfScriptLabel: '脚本实现 (.js)',
      wfDefLabel: '元信息与权限声明 (.json)',
      commitMsgPlaceholder: '可选：填写本次提交说明（留空自动生成）',
      saveAndCommit: '保存并提交',
      deleteWorkflow: '删除工作流',
      deleteWorkflowConfirm: (name) => `确认删除工作流「${name}」？（删除记录会保存在 Git 历史中）`,
      wfDirtyBanner: '检测到本地文件有未提交的外部修改',
      commitSnapshot: '提交快照',
      rollbackBtn: '回滚到此版本',
      rollbackConfirm: (name, hash) => `确认将「${name}」回滚到提交 ${hash}？`,
      noCommits: '暂无 Git 提交记录',
      activeCallers: (n) => `${n} 个调用方已启用`,
      accessEmpty: '还没有外部调用方。',
      disconnectAll: '停用全部调用方',
      disconnectAllConfirm: '停用所有外部调用方并保留各自的授权配置？',
      addSitePlaceholder: '输入域名，如 studev.cn 或 hicancan.top',
      addSiteBtn: '添加网站',
      addCaller: '添加调用方',
      callerID: '调用方 ID',
      callerLabel: '显示名称',
      bindingsTitle: '接入方式',
      addBinding: '添加接入',
      moveBinding: '转移接入',
      revokeBinding: '撤销接入',
      revokeBindingConfirm: (name) => `撤销「${name}」的接入？`,
      bindingKind: '认证方式',
      bindingName: '接入名称（可选）',
      oauthClientID: '已注册的 OAuth 客户端 ID',
      bearer: '独立令牌',
      oauth: 'OAuth',
      openaiBinding: 'OpenAI 入口',
      channel: '接入通道',
      targetPage: '目标页面完整网址',
      save: '保存',
      cancel: '取消',
      copyToken: '复制令牌',
      tokenCopied: '令牌已复制',
      tokenIssued: '接入令牌已签发',
      tokenHint: '令牌仅在此处显示一次，请直接保存到你的密钥源。',
      tunnelHeading: '远端通道',
      tunnelUnconfigured: '待配置',
      cloudflareConfig: '公网域名与 Cloudflare 建链令牌由本机配置提供。',
      openaiConfig: 'Tunnel ID 与 OpenAI 建链 API Key 由本机配置提供。',
      httpConfig: '远程 HTTP 监听地址由本机配置提供。',
      tunnelConfigKey: '配置项',
      tunActive: '运行中',
      tunStarting: '启动中',
      tunStopping: '关闭中',
      tunStopped: '已停止',
      tunError: '故障',
      activeBindingCount: (n) => `${n} 条有效接入`,
      startTunnel: (name) => `启动 ${name}`,
      tunnelStartRequested: '已请求启动通道',
      tunnelStopRequested: '已请求停止通道',
      accessActive: '已启用',
      accessStopped: '已停用',
      accessExpired: '已过期',
      removeEntryConfirm: (name) => `确认移除外部授权「${name}」？`,
      modeWorkflows: '仅指定工作流',
      modeReadOnly: '只读运行',
      modeFull: '完整运行',
      ttlForever: '永久',
      ttl30m: '30 分钟',
      ttl2h: '2 小时',
      ttl24h: '24 小时',
      ttlRemain: (m) => `剩余 ${m}m`,
      noWorkflowsPicked: '尚未授权任何工作流',
      browserProfiles: '浏览器身份',
      browserProfilesHint: '只有无头沙盒；勾选后才能操作你已登录的浏览器身份',
      browsersTitle: '已发现浏览器实例',
      connectBtn: '连接',
      connected: '已连接',
    },
    en: {
      navWorkflows: 'Workflows',
      navAccess: 'External Access',
      navConnections: 'Connection Status',
      agentsHeading: 'Agents',
      searchPlaceholder: 'Search tools, pages, scripts, agents…',
      refresh: 'Refresh',
      exportJSONL: 'Export JSONL',
      kickSession: 'Kick',
      renameSession: 'Rename',
      deleteSession: 'Delete',
      cleanFinished: 'Clean Finished',
      stopDesktop: 'Stop Desktop',
      emptyTimelineTitle: 'No activity yet',
      emptyTimelineSub: 'Operations from this agent appear here in real time.',
      emptySearchTitle: 'No matching events',
      emptySearchSub: 'Try another keyword (FTS5 full-text search).',
      ranOps: (n) => `Ran ${n} ${n === 1 ? 'operation' : 'operations'}`,
      argsLabel: 'Arguments (Redacted)',
      resultLabel: 'Result',
      errorLabel: 'Error',
      readOnly: 'Read-only',
      mutating: 'Writable',
      searchTitle: (q) => `Search: "${q}"`,
      justNow: 'now',
      showMore: (n) => `Show ${n} more`,
      showLess: 'Collapse',
      untitledTask: (id) => `Session ${id}`,
      deleteAgentTitle: 'Delete all records for this agent',
      deleteSessionTitle: 'Delete this session',
      deleteAgentConfirm: (id, n) => `Permanently delete all ${n} sessions and logs for "${id}"?`,
      deleteSessionConfirm: (title) => `Permanently delete session "${title}" and its logs?`,
      cleanFinishedConfirm: (id) => `Remove all finished/idle sessions for "${id}"?`,
      kickConfirm: 'Disconnect this session and mark it closed?',
      renamePrompt: 'Enter a new session title:',
      toastDeleted: (s, e) => `Cleaned ${s} sessions · ${e} events`,
      toastDesktopStopped: 'Desktop physical control revoked',
      toastKicked: 'Session closed',
      toastSaved: 'Saved & reloaded',
      toastOpened: 'Opened local path',
      toastCopied: 'Path copied',
      openDir: 'Open Folder',
      revealFile: 'Reveal File',
      openScript: 'Open Script',
      openDef: 'Open JSON',
      copyPath: 'Copy Path',
      newWorkflow: '+ New Workflow',
      importGit: 'Import Git',
      cloudSync: 'Cloud Sync',
      wfEmptyTitle: 'No saved workflows yet',
      wfEmptySub: 'Save workflows via workflows.save(...), click "Import Git" to pull a workflow repo, or create one directly.',
      importTitle: 'Import Workflows from Git Repository',
      importHint: 'Import from the repository root or workflows/. Imports are committed locally, and conflicts preserve your local files.',
      importUrlPlaceholder: 'Git repo URL, e.g. https://github.com/user/local-runtime-workflows.git',
      importRefPlaceholder: 'Branch or tag (optional)',
      importNamesPlaceholder: 'Workflow names, comma-separated (optional)',
      importNow: 'Import Now',
      importing: 'Importing…',
      toastImported: (n, skipped) => `Imported ${n} workflow(s)${skipped ? `, ${skipped} already identical` : ''}`,
      syncTitle: 'Personal Workflow Repo Cloud Sync',
      syncHint: 'Bind your local workflows directory to a private Git repository (e.g. local-runtime-workflows) to push and pull across devices.',
      syncUrlPlaceholder: 'Remote URL, e.g. https://github.com/hicancan/local-runtime-workflows.git',
      syncBind: 'Bind Remote',
      syncPull: 'Pull',
      syncPush: 'Push',
      syncWorking: 'Syncing…',
      toastSynced: 'Remote sync completed',
      tabCode: 'Code & Definition',
      tabGit: 'Git History',
      wfScriptLabel: 'Script (.js)',
      wfDefLabel: 'Definition & Scopes (.json)',
      commitMsgPlaceholder: 'Optional commit message (auto-generated if blank)',
      saveAndCommit: 'Save & Commit',
      deleteWorkflow: 'Delete Workflow',
      deleteWorkflowConfirm: (name) => `Delete workflow "${name}"? (Its deletion is recorded in Git history.)`,
      wfDirtyBanner: 'Uncommitted external local edits detected',
      commitSnapshot: 'Commit Snapshot',
      rollbackBtn: 'Restore This Version',
      rollbackConfirm: (name, hash) => `Restore "${name}" to commit ${hash}?`,
      noCommits: 'No Git commits yet',
      activeCallers: (n) => `${n} enabled ${n === 1 ? 'caller' : 'callers'}`,
      accessEmpty: 'No external callers yet.',
      disconnectAll: 'Disable All Callers',
      disconnectAllConfirm: 'Disable all external callers and keep their access policies?',
      addSitePlaceholder: 'Domain, e.g. studev.cn or hicancan.top',
      addSiteBtn: 'Add Website',
      addCaller: 'Add Caller',
      callerID: 'Caller ID',
      callerLabel: 'Display Name',
      bindingsTitle: 'Connections',
      addBinding: 'Add Connection',
      moveBinding: 'Move Connection',
      revokeBinding: 'Revoke Connection',
      revokeBindingConfirm: (name) => `Revoke the connection for “${name}”?`,
      bindingKind: 'Authentication',
      bindingName: 'Connection name (optional)',
      oauthClientID: 'Registered OAuth client ID',
      bearer: 'Bearer Token',
      oauth: 'OAuth',
      openaiBinding: 'OpenAI Ingress',
      channel: 'Channel',
      targetPage: 'Exact Target Page URL',
      save: 'Save',
      cancel: 'Cancel',
      copyToken: 'Copy Token',
      tokenCopied: 'Token copied',
      tokenIssued: 'Connection Token Issued',
      tokenHint: 'This token is displayed once. Save it directly to your secret store.',
      tunnelHeading: 'Remote Channels',
      tunnelUnconfigured: 'Setup Required',
      cloudflareConfig: 'The public hostname and Cloudflare tunnel token are set in local configuration.',
      openaiConfig: 'The tunnel ID and OpenAI connection key are set in local configuration.',
      httpConfig: 'The remote HTTP listener address is set in local configuration.',
      tunnelConfigKey: 'Config Keys',
      tunActive: 'Running',
      tunStarting: 'Starting',
      tunStopping: 'Stopping',
      tunStopped: 'Stopped',
      tunError: 'Error',
      activeBindingCount: (n) => `${n} active ${n === 1 ? 'connection' : 'connections'}`,
      startTunnel: (name) => `Start ${name}`,
      tunnelStartRequested: 'Tunnel start requested',
      tunnelStopRequested: 'Tunnel stop requested',
      accessActive: 'Enabled',
      accessStopped: 'Disabled',
      accessExpired: 'Expired',
      removeEntryConfirm: (name) => `Remove external access "${name}"?`,
      modeWorkflows: 'Selected Workflows',
      modeReadOnly: 'Read-Only',
      modeFull: 'Full Runtime',
      ttlForever: 'Forever',
      ttl30m: '30 min',
      ttl2h: '2 hours',
      ttl24h: '24 hours',
      ttlRemain: (m) => `${m}m left`,
      noWorkflowsPicked: 'No workflows authorized',
      browserProfiles: 'Browser profiles',
      browserProfilesHint: 'Headless sandbox only; check a profile to let this caller act as you there',
      browsersTitle: 'Discovered Browser Instances',
      connectBtn: 'Connect',
      connected: 'Connected',
    },
  };

  let lang = localStorage.getItem('lrmcp_ui_lang') || (navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en');
  let theme = localStorage.getItem('lrmcp_ui_theme') || (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');

  const state = {
    view: '', // 'agent' | 'session' | 'workflows' | 'access' | 'connections' | 'search'
    agentId: null,
    sessionId: null,
    sessionWires: new Set(),
    searchQuery: '',
    status: null,
    sessions: [],
    events: [],
    workflows: [],
    selectedWorkflow: null,
    workflowDetail: null,
    workflowTab: 'code', // 'code' | 'git'
    creatingWorkflow: false,
    wfPanel: '', // '' | 'import' | 'sync'
    wfRemote: null,
    wfBusy: false,
    wfImport: { url: '', ref: '', names: '' },
    wfRemoteDraft: null,
    selectedCommit: null,
    selectedDiff: '',
    access: null,
    accessBusy: false,
    accessRevision: 0,
    openRows: new Set(),
    expandedGroups: new Set(),
    collapsedAgents: new Set(JSON.parse(localStorage.getItem('lrmcp_ui_collapsed_agents') || '[]')),
    expandedAgentLists: new Set(),
  };

  const $ = (id) => document.getElementById(id);
  const t = (k, ...args) => {
    const val = (I18N[lang] || I18N.en)[k];
    return typeof val === 'function' ? val(...args) : (val || k);
  };

  function applyThemeAndLang() {
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
    $('langBtn').textContent = lang === 'zh' ? 'EN' : '中文';
    $('searchInput').placeholder = t('searchPlaceholder');
    for (const node of document.querySelectorAll('[data-i18n]')) {
      node.textContent = t(node.dataset.i18n);
    }
  }

  function showToast(msg) {
    const elNode = $('toast');
    elNode.textContent = msg;
    elNode.classList.remove('hidden');
    clearTimeout(showToast._t);
    showToast._t = setTimeout(() => elNode.classList.add('hidden'), 2600);
  }

  async function apiGet(path) {
    const res = await fetch(path, { credentials: 'same-origin' });
    if (res.status === 401) { location.reload(); throw new Error('unauthorized'); }
    if (!res.ok) throw new Error(await res.text());
    return res.json();
  }

  async function apiPost(path, body) {
    const res = await fetch(path, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', 'X-LRMCP-UI': '1' },
      body: JSON.stringify(body || {}),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data?.error?.message || `HTTP ${res.status}`);
    return data;
  }

  function el(tag, attrs = {}, ...children) {
    const node = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === 'class') node.className = v;
      else if (k === 'value') node.value = v ?? '';
      else if (k === 'checked') node.checked = Boolean(v);
      else if (k === 'disabled') node.disabled = Boolean(v);
      else if (k.startsWith('on') && typeof v === 'function') node.addEventListener(k.slice(2).toLowerCase(), v);
      else if (v !== null && v !== undefined && v !== false) node.setAttribute(k, v === true ? '' : String(v));
    }
    for (const c of children) {
      if (c === null || c === undefined || c === false) continue;
      node.append(typeof c === 'string' ? document.createTextNode(c) : c);
    }
    return node;
  }

  function makeSwitch(checked, onChange, disabled = false, label = '') {
    const input = el('input', { type: 'checkbox', checked, disabled, 'aria-label': label || undefined });
    input.addEventListener('click', (e) => e.stopPropagation());
    input.addEventListener('change', (e) => { e.stopPropagation(); onChange(input.checked); });
    return el('label', { class: 'switch', onClick: (e) => e.stopPropagation() }, input, el('span', { class: 'switch-track' }));
  }

  function relTime(ms) {
    if (!ms) return '';
    const diff = Math.max(0, Math.floor((Date.now() - ms) / 1000));
    if (diff < 20) return t('justNow');
    if (diff < 60) return `${diff}s`;
    if (diff < 3600) return `${Math.floor(diff / 60)}m`;
    if (diff < 86400) return `${Math.floor(diff / 3600)}h`;
    return `${Math.floor(diff / 86400)}d`;
  }

  function formatClock(ms) {
    if (!ms) return '';
    return new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false });
  }

  function formatDateTime(sec) {
    if (!sec) return '';
    const d = new Date(sec * 1000);
    return d.toLocaleString([], { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false });
  }

  function formatDur(ms) {
    if (!ms || ms <= 0) return '';
    if (ms < 1000) return `${ms}ms`;
    return `${(ms / 1000).toFixed(1)}s`;
  }

  function prettyJSON(raw) {
    if (!raw || raw === '{}' || raw === 'null') return '';
    try { return JSON.stringify(JSON.parse(raw), null, 2); } catch { return raw; }
  }

  function wireCategory(wire) {
    if (Object.hasOwn(CHANNEL_NAMES, wire)) return 'remote';
    if (wire === 'local' || wire === 'local-client') return 'local';
    return wire;
  }

  function connectionBadge(wire) {
    return el('span', { class: `pill ${wireCategory(wire) === 'remote' ? 'cloud' : ''}` }, channelName(wire));
  }

  function sessionDisplayTitle(s) {
    if (s.title) return s.title;
    const raw = s.id || '';
    const colon = raw.indexOf(':');
    const tail = colon >= 0 ? raw.slice(colon + 1) : raw;
    if (tail && tail !== s.agent_id) return tail;
    return t('untitledTask', tail || s.agent_id || raw);
  }

  function extractSessionArtifacts(s) {
    const out = [];
    if (!s?.result_json) return out;
    try {
      const parsed = JSON.parse(s.result_json);
      if (Array.isArray(parsed?.artifacts)) {
        for (const a of parsed.artifacts) {
          if (typeof a === 'string' && a.trim()) out.push(a.trim());
        }
      }
    } catch { /* ignore */ }
    return out;
  }

  function saveCollapsedAgents() {
    try { localStorage.setItem('lrmcp_ui_collapsed_agents', JSON.stringify([...state.collapsedAgents])); } catch { /* ignore */ }
  }

  function realAgentFolders() {
    const folderMap = new Map();
    for (const s of state.sessions) {
      if (s.wire === 'system' || s.agent_id === 'lrmcp-daemon') continue;
      const key = s.agent_id || s.wire || 'unknown';
      let folder = folderMap.get(key);
      if (!folder) {
        folder = { key, agentId: key, latest: 0, sessions: [] };
        folderMap.set(key, folder);
      }
      folder.sessions.push(s);
      folder.latest = Math.max(folder.latest, s.last_seen_at || 0);
    }
    const folders = [...folderMap.values()];
    folders.sort((a, b) => b.latest - a.latest);
    return folders;
  }

  function renderSidebar() {
    for (const btn of document.querySelectorAll('.nav-item')) {
      btn.classList.toggle('active', state.view === btn.dataset.view);
    }
    const enabledWf = state.workflows.filter((w) => !w.definition?.disabled).length;
    $('workflowsBadge').textContent = String(enabledWf);
    const activeExt = state.access?.active_external ?? state.status?.access?.active_external ?? 0;
    $('accessBadge').textContent = String(activeExt);
    $('accessBadge').className = `badge ${activeExt > 0 ? 'warn' : 'muted'}`;

    const folders = realAgentFolders();
    const host = $('sessionGroups');
    host.replaceChildren();

    for (const f of folders) {
      f.sessions.sort((a, b) => (b.last_seen_at || 0) - (a.last_seen_at || 0));
      const isCollapsed = state.collapsedAgents.has(f.key);
      const isExpandedList = state.expandedAgentLists.has(f.key);
      const limit = isExpandedList ? f.sessions.length : 5;
      const visible = f.sessions.slice(0, limit);
      const isAgentSelected = state.view === 'agent' && state.agentId === f.agentId;

      const childrenWrap = el('div', { class: 'agent-children' });
      for (const s of visible) {
        const dotCls = s.status === 'working' ? 'working' : (s.status === 'error' ? 'error' : (s.status === 'active' || s.status === 'waiting' || s.status === 'queued' ? 'active' : ''));
        const isActive = state.view === 'session' && state.sessionId === s.id;
        const titleTxt = sessionDisplayTitle(s);
        const subParts = [`${s.tool_count || 0} ops`];
        if (s.cwd) subParts.push('📁');
        if (s.error_count > 0) subParts.push(`${s.error_count} err`);
        const sessionBtn = el('button', {
          type: 'button',
          class: `session-item${isActive ? ' active' : ''}`,
          onClick: () => selectSession(s.id),
        },
          el('span', { class: `s-dot ${dotCls}` }),
          el('div', { class: 's-body' },
            el('div', { class: 's-top' },
              el('span', { class: 's-title', title: titleTxt }, titleTxt),
              el('span', { class: 's-time' }, relTime(s.last_seen_at)),
            ),
            el('div', { class: 's-sub' },
              el('span', {}, subParts.join(' · ')),
              s.assignee ? el('span', { style: 'color:var(--accent)' }, `→ ${s.assignee}`) : null,
            ),
          ),
        );
        const delBtn = el('button', {
          type: 'button',
          class: 'row-del-btn',
          title: t('deleteSessionTitle'),
          onClick: (e) => {
            e.stopPropagation();
            if (!confirm(t('deleteSessionConfirm', titleTxt))) return;
            void deleteAudit({ session_ids: [s.id] });
          },
        }, '×');
        childrenWrap.append(el('div', { class: `session-row${isActive ? ' active' : ''}` }, sessionBtn, delBtn));
      }

      if (f.sessions.length > 5) {
        childrenWrap.append(el('button', {
          type: 'button',
          class: 'more-btn',
          onClick: () => {
            if (isExpandedList) state.expandedAgentLists.delete(f.key);
            else state.expandedAgentLists.add(f.key);
            renderSidebar();
          },
        }, isExpandedList ? t('showLess') : t('showMore', f.sessions.length - 5)));
      }

      const chevBtn = el('button', {
        type: 'button',
        class: 'icon-btn',
        style: 'border:none;background:transparent;width:20px;padding:0;height:24px',
        onClick: (e) => {
          e.stopPropagation();
          if (state.collapsedAgents.has(f.key)) state.collapsedAgents.delete(f.key);
          else state.collapsedAgents.add(f.key);
          saveCollapsedAgents();
          renderSidebar();
        },
      }, el('span', { class: 'agent-chev' }, '▾'));

      const categories = [...new Set(f.sessions.map(s => wireCategory(s.wire)).filter(Boolean))].sort();
      const category = categories.length > 1 ? 'mixed' : categories[0];
      const headerNode = el('div', { class: `agent-header-row${isAgentSelected ? ' active' : ''}` },
        chevBtn,
        el('button', {
          type: 'button',
          class: 'agent-header',
          style: 'padding-left:2px',
          onClick: () => selectAgent(f.agentId),
        },
          el('span', { class: 'agent-name', title: f.agentId }, f.agentId),
          category ? el('span', { class: category === 'remote' ? 'agent-wire cloud' : 'agent-wire', title: categories.join(' · ') }, category) : null,
          el('span', { class: 'agent-count' }, String(f.sessions.length)),
        ),
        el('button', {
          type: 'button',
          class: 'row-del-btn',
          title: t('deleteAgentTitle'),
          onClick: (e) => {
            e.stopPropagation();
            if (!confirm(t('deleteAgentConfirm', f.agentId, f.sessions.length))) return;
            void deleteAudit({ agent_ids: [f.agentId] });
          },
        }, '×'),
      );
      host.append(el('div', { class: `agent-folder${isCollapsed ? ' collapsed' : ''}` }, headerNode, childrenWrap));
    }

    if (state.status) {
      $('versionLabel').textContent = `v${state.status.version}`;
      const stats = state.status.audit_stats;
      const kb = stats?.db_bytes ? `${Math.max(1, Math.round(stats.db_bytes / 1024))} KB` : 'WAL';
      $('dbStatsLabel').textContent = `${stats?.sessions ?? 0}s · ${kb}`;
    }
  }

  function renderSovereignBar() {
    const st = state.status;
    if (!st) return;
    const pills = $('wireControls');
    pills.replaceChildren();
    for (const w of visibleTunnels()) {
      const cls = w.state === 'active' ? 'wire-btn on' : (w.state === 'error' ? 'wire-btn err' : 'wire-btn');
      pills.append(el('button', {
        type: 'button',
        class: cls,
        title: tunnelState(w),
        onClick: () => void selectAccessView('connections'),
      }, el('span', { class: 'dot-sm' }), channelName(w.name)));
    }
    const browsers = (st.browser?.instances || []).filter((b) => b.connected).length;
    $('browserPill').textContent = `Browser: ${browsers}`;
    $('stdioPill').textContent = `Local: ${st.attached_stdio ?? 0}`;
    const owned = st.desktop_control?.status === 'owned';
    $('stopDesktopBtn').classList.toggle('hidden', !owned);
  }

  function renderTopbar() {
    const meta = $('viewMeta');
    meta.replaceChildren();
    const actions = $('topbarActions');
    actions.replaceChildren();
    const addRefresh = () => actions.append(el('button', { type: 'button', class: 'btn', onClick: () => refreshAll() }, t('refresh')));

    if (state.view === 'workflows') {
      $('viewTitle').textContent = t('navWorkflows');
      meta.append(el('span', { class: 'pill' }, `${state.workflows.length}`));
      actions.append(el('button', {
        type: 'button',
        class: `btn${state.wfPanel === 'import' ? ' primary' : ''}`,
        onClick: () => { state.wfPanel = state.wfPanel === 'import' ? '' : 'import'; renderContent(); },
      }, t('importGit')));
      actions.append(el('button', {
        type: 'button',
        class: `btn${state.wfPanel === 'sync' ? ' primary' : ''}`,
        onClick: () => void toggleWorkflowSyncPanel(),
      }, t('cloudSync')));
      actions.append(el('button', { type: 'button', class: 'btn primary', onClick: () => startNewWorkflow() }, t('newWorkflow')));
      addRefresh();
    } else if (state.view === 'access') {
      $('viewTitle').textContent = t('navAccess');
      const n = state.access?.active_external ?? 0;
      meta.append(el('span', { class: `pill ${n > 0 ? 'ok' : ''}` }, t('activeCallers', n)));
      addRefresh();
    } else if (state.view === 'connections') {
      $('viewTitle').textContent = t('navConnections');
      addRefresh();
    } else if (state.view === 'search') {
      $('viewTitle').textContent = t('searchTitle', state.searchQuery);
      addRefresh();
    } else if (state.view === 'agent') {
      $('viewTitle').textContent = state.agentId || 'Agent';
      const sessions = state.sessions.filter((s) => s.agent_id === state.agentId);
      meta.append(el('span', { class: 'pill' }, `${sessions.length} sessions`));
      actions.append(el('button', {
        type: 'button',
        class: 'btn',
        onClick: () => cleanAgentFinished(state.agentId),
      }, t('cleanFinished')));
      addRefresh();
    } else if (state.view === 'session') {
      const s = state.sessions.find((x) => x.id === state.sessionId);
      const titleEl = $('viewTitle');
      if (s) {
        titleEl.replaceChildren(
          el('span', { class: 'crumb-agent', style: 'cursor:pointer', onClick: () => selectAgent(s.agent_id) }, s.agent_id || s.wire),
          el('span', { class: 'crumb-sep' }, '/'),
          document.createTextNode(sessionDisplayTitle(s)),
        );
        const wires = state.sessionWires.size ? [...state.sessionWires].sort() : [s.wire];
        meta.append(...wires.filter(Boolean).map(connectionBadge));
        if (s.assignee) meta.append(el('span', { class: 'pill cloud' }, `→ ${s.assignee}`));
        if (s.status) meta.append(el('span', { class: `pill ${s.status === 'error' ? 'err' : (s.status === 'working' ? 'ok' : '')}` }, s.status));
        actions.append(el('button', { type: 'button', class: 'btn', onClick: () => renameSession(s) }, t('renameSession')));
        actions.append(el('a', { class: 'btn', href: `/ui/api/export?session_id=${encodeURIComponent(s.id)}`, download: '' }, t('exportJSONL')));
        if (s.status !== 'closed' && s.status !== 'done') {
          actions.append(el('button', { type: 'button', class: 'btn danger-ghost', onClick: () => kickSession(s.id) }, t('kickSession')));
        }
        actions.append(el('button', {
          type: 'button',
          class: 'btn danger-ghost',
          onClick: () => {
            if (!confirm(t('deleteSessionConfirm', sessionDisplayTitle(s)))) return;
            void deleteAudit({ session_ids: [s.id] });
          },
        }, t('deleteSession')));
      } else {
        titleEl.textContent = state.sessionId || '';
      }
      addRefresh();
    }
  }

  function buildBlocks(events) {
    const blocks = [];
    let currentTools = null;
    const flush = () => { if (currentTools) { blocks.push(currentTools); currentTools = null; } };
    for (const ev of events) {
      if (ev.kind === 'note' || ev.kind === 'system') {
        flush();
        blocks.push({ type: ev.kind, event: ev });
      } else {
        if (!currentTools || (state.view !== 'session' && currentTools.sessionId !== ev.session_id)) {
          flush();
          currentTools = { type: 'tools', sessionId: ev.session_id, agentId: ev.agent_id, wire: ev.wire, events: [] };
        }
        currentTools.events.push(ev);
      }
    }
    flush();
    return blocks;
  }

  function renderToolRow(ev) {
    const isOpen = state.openRows.has(ev.id);
    const isErr = ev.status === 'error';
    const isRun = ev.status === 'running';
    const icon = el('span', { class: `t-icon ${isRun ? 'run' : (isErr ? 'err' : 'ok')}` }, isRun ? '' : (isErr ? '✕' : '✓'));

    const row = el('div', { class: `tool-row${isOpen ? ' open' : ''}${isErr ? ' err' : ''}` },
      el('div', {
        class: 'tool-head',
        onClick: () => {
          if (state.openRows.has(ev.id)) state.openRows.delete(ev.id);
          else state.openRows.add(ev.id);
          renderContent();
        },
      },
        icon,
        el('span', { class: 't-summary' }, ev.summary || ev.tool_name),
        el('div', { class: 't-meta' },
          state.view === 'session' && state.sessionWires.size > 1 && ev.wire ? connectionBadge(ev.wire) : null,
          el('span', { class: 't-tool' }, ev.tool_name),
          ev.duration_ms ? el('span', {}, formatDur(ev.duration_ms)) : null,
          el('span', {}, formatClock(ev.created_at)),
        ),
      ),
    );

    if (isOpen || ev.image_blob) {
      const detail = el('div', { class: 'tool-detail' });
      if (ev.image_blob) {
        const imgUrl = `/ui/api/blobs/${ev.image_blob}`;
        detail.append(el('div', { class: 'thumb-wrap' },
          el('img', { class: 'thumb-img', src: imgUrl, alt: ev.tool_name, onClick: () => openLightbox(imgUrl) }),
        ));
      }
      if (isOpen) {
        try {
          const parsedRes = ev.result_json ? JSON.parse(ev.result_json) : null;
          const subOps = Array.isArray(parsedRes?.sub_ops) ? parsedRes.sub_ops : [];
          if (subOps.length > 0) {
            detail.append(el('div', { style: 'display:flex;flex-direction:column;gap:4px;margin-bottom:8px' },
              el('div', { class: 'kv-label' }, `Sub-operations (${subOps.length})`),
              ...subOps.map((op) => el('div', { style: 'display:flex;gap:8px;align-items:center;font-family:var(--mono);font-size:12px;opacity:.9' },
                el('span', { style: op.status === 'error' ? 'color:var(--err)' : 'color:var(--ok)' }, op.status === 'error' ? '✕' : '✓'),
                el('span', { style: 'font-weight:600' }, op.op),
                op.target ? el('span', { style: 'opacity:.75;overflow:hidden;text-overflow:ellipsis;white-space:nowrap' }, op.target) : null,
                op.duration_ms ? el('span', { style: 'margin-left:auto;opacity:.6' }, formatDur(op.duration_ms)) : null,
              )),
            ));
          }
        } catch { /* ignore */ }
        const argsStr = prettyJSON(ev.args_json);
        if (argsStr) detail.append(el('div', {}, el('div', { class: 'kv-label' }, t('argsLabel')), el('pre', { class: 'code-box' }, argsStr)));
        if (ev.error_text) detail.append(el('div', {}, el('div', { class: 'kv-label' }, t('errorLabel')), el('pre', { class: 'code-box err-box' }, ev.error_text)));
        const resStr = prettyJSON(ev.result_json);
        if (resStr) detail.append(el('div', {}, el('div', { class: 'kv-label' }, t('resultLabel')), el('pre', { class: 'code-box' }, resStr)));
      }
      row.append(detail);
    }
    return row;
  }

  function renderSessionPathBar(s) {
    if (!s) return null;
    const artifacts = extractSessionArtifacts(s);
    if (!s.cwd && artifacts.length === 0) return null;
    const chips = [];
    if (s.cwd) {
      chips.push(el('div', { class: 'path-chip' },
        el('span', {}, '📁'),
        el('span', { class: 'path-chip-text', title: s.cwd }, s.cwd),
        el('button', { type: 'button', class: 'path-chip-btn', onClick: () => openSessionPath(s.cwd, false) }, t('openDir')),
      ));
    }
    for (const art of artifacts) {
      const isURL = art.startsWith('http://') || art.startsWith('https://');
      if (isURL) {
        chips.push(el('a', { class: 'path-chip', href: art, target: '_blank', rel: 'noreferrer' }, el('span', {}, '🔗'), el('span', { class: 'path-chip-text' }, art)));
      } else {
        chips.push(el('div', { class: 'path-chip' },
          el('span', {}, '📄'),
          el('span', { class: 'path-chip-text', title: art }, art),
          el('button', { type: 'button', class: 'path-chip-btn', onClick: () => openSessionPath(art, true) }, t('revealFile')),
        ));
      }
    }
    return el('div', { class: 'path-bar' }, ...chips);
  }

  function renderTimeline(events, isSearch) {
    const col = el('div', { class: 'stream-col' });
    if (state.view === 'session') {
      const s = state.sessions.find((x) => x.id === state.sessionId);
      const pathBar = renderSessionPathBar(s);
      if (pathBar) col.append(pathBar);
      if (s?.prompt) {
        col.append(el('div', { class: 'card' },
          el('div', { class: 'kv-label' }, 'Task Prompt'),
          el('div', { class: 'note-text' }, s.prompt),
        ));
      }
    }
    if (!events.length) {
      col.append(el('div', { class: 'empty-state' },
        el('h2', {}, isSearch ? t('emptySearchTitle') : t('emptyTimelineTitle')),
        el('p', {}, isSearch ? t('emptySearchSub') : t('emptyTimelineSub')),
      ));
      return col;
    }

    const blocks = buildBlocks(events);
    const lastIdx = blocks.length - 1;
    blocks.forEach((blk, idx) => {
      if (blk.type === 'system') {
        const ev = blk.event;
        col.append(el('div', { class: 'sys-row' }, `${ev.summary} · ${formatClock(ev.created_at)}`));
        return;
      }
      if (blk.type === 'note') {
        const ev = blk.event;
        col.append(el('article', { class: 'note-block' },
          el('div', { class: 'note-head' },
            el('span', { class: 'note-agent' }, ev.agent_id),
            state.view === 'session' ? connectionBadge(ev.wire) : el('span', { class: 'pill' }, wireCategory(ev.wire)),
            el('span', {}, formatClock(ev.created_at)),
          ),
          el('div', { class: 'note-text' }, ev.summary),
        ));
        return;
      }

      const groupKey = `${blk.events[0].id}`;
      const hasLiveOrErrOrImg = blk.events.some((e) => e.status === 'running' || e.status === 'error' || e.image_blob);
      const defaultOpen = isSearch || idx === lastIdx || hasLiveOrErrOrImg || blk.events.length <= 2;
      const isExpanded = state.expandedGroups.has(groupKey) ? !defaultOpen : defaultOpen;
      const totalMS = blk.events.reduce((acc, e) => acc + (e.duration_ms || 0), 0);
      const errCnt = blk.events.filter((e) => e.status === 'error').length;

      const labelParts = [t('ranOps', blk.events.length)];
      if (isSearch) labelParts.push(`· ${blk.agentId} (${wireCategory(blk.wire)})`);
      if (totalMS > 0) labelParts.push(`· ${formatDur(totalMS)}`);
      if (errCnt > 0) labelParts.push(`· ${errCnt} err`);

      col.append(el('section', { class: `tool-group${isExpanded ? '' : ' collapsed'}` },
        el('button', {
          type: 'button',
          class: 'group-toggle',
          onClick: () => {
            if (state.expandedGroups.has(groupKey)) state.expandedGroups.delete(groupKey);
            else state.expandedGroups.add(groupKey);
            renderContent();
          },
        }, el('span', {}, labelParts.join(' ')), el('span', { class: 'chev' }, '▾')),
        el('div', { class: 'tool-rail' }, ...blk.events.map(renderToolRow)),
      ));
    });
    return col;
  }

  function renderDiffBox(diffText) {
    const box = el('div', { class: 'diff-box' });
    for (const line of String(diffText || '').split('\n')) {
      let cls = 'diff-line';
      if (line.startsWith('+++') || line.startsWith('---') || line.startsWith('diff ') || line.startsWith('index ')) cls += ' diff-meta';
      else if (line.startsWith('@@')) cls += ' diff-hunk';
      else if (line.startsWith('+')) cls += ' diff-add';
      else if (line.startsWith('-')) cls += ' diff-del';
      box.append(el('div', { class: cls }, line || ' '));
    }
    return box;
  }

  function renderWorkflowPanel() {
    if (state.wfPanel === 'import') {
      const draft = state.wfImport;
      const fields = ['url', 'ref', 'names'].map((name) => el('input', {
        class: 'input-sm',
        type: 'text',
        value: draft[name],
        placeholder: t({ url: 'importUrlPlaceholder', ref: 'importRefPlaceholder', names: 'importNamesPlaceholder' }[name]),
        'aria-label': t({ url: 'importUrlPlaceholder', ref: 'importRefPlaceholder', names: 'importNamesPlaceholder' }[name]),
        required: name === 'url',
        disabled: state.wfBusy,
        onInput: event => { draft[name] = event.target.value; },
      }));
      return el('div', { class: 'wf-drawer' },
        el('div', { class: 'card-head' },
          el('div', {},
            el('div', { class: 'card-title' }, t('importTitle')),
            el('p', { class: 'card-desc' }, t('importHint')),
          ),
          el('button', { type: 'button', class: 'icon-btn', onClick: () => { state.wfPanel = ''; renderContent(); } }, '✕'),
        ),
        el('form', { class: 'wf-drawer-row wf-import-form', onSubmit: event => {
          event.preventDefault();
          if (!draft.url.trim() || state.wfBusy) return;
          const selected = draft.names.split(/[,，]/).map(name => name.trim()).filter(Boolean);
          void importWorkflowsFromGit(draft.url.trim(), draft.ref.trim(), selected);
        } },
          ...fields,
          el('button', { type: 'submit', class: 'btn primary', disabled: state.wfBusy }, state.wfBusy ? t('importing') : t('importNow')),
        ),
      );
    }
    if (state.wfPanel === 'sync') {
      const rem = state.wfRemote || {};
      const urlInput = el('input', {
        class: 'input-sm', value: state.wfRemoteDraft ?? rem.remote_url ?? '',
        placeholder: t('syncUrlPlaceholder'), 'aria-label': t('syncUrlPlaceholder'),
        style: 'flex:1;min-width:280px', disabled: state.wfBusy,
        onInput: event => { state.wfRemoteDraft = event.target.value; },
      });
      return el('div', { class: 'wf-drawer' },
        el('div', { class: 'card-head' },
          el('div', {},
            el('div', { class: 'card-title', style: 'display:flex;align-items:center;gap:8px;flex-wrap:wrap' },
              t('syncTitle'),
              rem.branch ? el('span', { class: 'pill cloud', style: 'font-family:var(--mono)' }, rem.branch) : null,
              rem.dirty ? el('span', { class: 'pill err' }, 'dirty') : null,
            ),
            el('p', { class: 'card-desc' }, rem.repo_root ? `${t('syncHint')} (${rem.repo_root})` : t('syncHint')),
          ),
          el('button', { type: 'button', class: 'icon-btn', onClick: () => { state.wfPanel = ''; renderContent(); } }, '✕'),
        ),
        el('div', { class: 'wf-drawer-row' },
          urlInput,
          el('button', {
            type: 'button',
            class: 'btn',
            disabled: state.wfBusy,
            onClick: () => { if (urlInput.value.trim()) void syncWorkflowRemote('set_remote', urlInput.value.trim()); },
          }, t('syncBind')),
          el('button', {
            type: 'button',
            class: 'btn',
            disabled: state.wfBusy || !rem.remote_url,
            onClick: () => void syncWorkflowRemote('pull', ''),
          }, state.wfBusy ? t('syncWorking') : t('syncPull')),
          el('button', {
            type: 'button',
            class: 'btn primary',
            disabled: state.wfBusy || !rem.remote_url,
            onClick: () => void syncWorkflowRemote('push', ''),
          }, state.wfBusy ? t('syncWorking') : t('syncPush')),
        ),
        rem.output ? el('pre', { class: 'code-box', style: 'max-height:110px' }, rem.output) : null,
      );
    }
    return null;
  }

  function renderWorkflows() {
    const wrap = el('div', { class: 'wf-wrap' });
    const drawer = renderWorkflowPanel();
    if (drawer) wrap.append(drawer);

    if (!state.workflows.length && !state.creatingWorkflow) {
      wrap.append(el('div', { class: 'empty-state' },
        el('h2', {}, t('wfEmptyTitle')),
        el('p', {}, t('wfEmptySub')),
      ));
      return wrap;
    }

    const listCol = el('div', { class: 'wf-list' });
    const byNS = new Map();
    for (const w of state.workflows) {
      const name = w.definition?.name || '';
      const ns = name.includes('.') ? name.split('.')[0] : 'other';
      if (!byNS.has(ns)) byNS.set(ns, []);
      byNS.get(ns).push(w);
    }

    for (const [ns, items] of byNS.entries()) {
      const grp = el('div', {}, el('div', { class: 'wf-ns-title' }, ns));
      for (const w of items) {
        const d = w.definition || {};
        const active = !state.creatingWorkflow && state.selectedWorkflow === d.name;
        const enabled = !d.disabled;
        const itemNode = el('div', {
          class: `wf-item${active ? ' active' : ''}${enabled ? '' : ' disabled'}`,
          onClick: () => selectWorkflow(d.name),
        },
          el('div', { class: 'wf-item-main' },
            el('div', { class: 'wf-item-name' },
              w.dirty ? el('span', { class: 'dirty-dot', title: t('wfDirtyBanner') }) : null,
              el('span', {}, d.name),
            ),
            el('div', { class: 'wf-item-sub' },
              ...(d.scopes || []).map((sc) => el('span', { class: `pill ${sc === 'proc' || sc === 'desktop' || sc === 'fs.write' ? 'err' : 'cloud'}` }, sc)),
            ),
          ),
          makeSwitch(enabled, (on) => toggleWorkflow(d.name, on)),
        );
        grp.append(itemNode);
      }
      listCol.append(grp);
    }

    const detailCol = el('div', { class: 'wf-detail' });
    if (state.creatingWorkflow) {
      const nameInput = el('input', { class: 'input-sm', placeholder: 'namespace.action, e.g. demo.fetch', style: 'width:260px;font-family:var(--mono)' });
      const defArea = el('textarea', { class: 'code-editor sm', value: JSON.stringify({
        title: 'My Workflow',
        description: 'Reusable run workflow',
        scopes: ['browser'],
        inputSchema: { type: 'object', properties: {}, additionalProperties: false },
        outputSchema: { type: 'object', properties: { ok: { type: 'boolean' } }, required: ['ok'], additionalProperties: false },
        annotations: { readOnlyHint: true, destructiveHint: false, idempotentHint: true, openWorldHint: false },
      }, null, 2) });
      const scriptArea = el('textarea', { class: 'code-editor', value: 'async function (input) {\n  return { ok: true };\n}\n' });
      const msgInput = el('input', { class: 'input-sm', placeholder: t('commitMsgPlaceholder'), style: 'flex:1' });
      detailCol.append(
        el('div', { class: 'wf-head' },
          el('div', { class: 'wf-title-block' }, el('h2', {}, t('newWorkflow'))),
          el('div', { class: 'wf-actions' },
            el('button', { type: 'button', class: 'btn', onClick: () => { state.creatingWorkflow = false; renderContent(); } }, '✕'),
          ),
        ),
        el('div', { class: 'editor-grid' },
          el('div', {}, el('div', { class: 'kv-label' }, 'Workflow Name'), nameInput),
          el('div', {}, el('div', { class: 'kv-label' }, t('wfScriptLabel')), scriptArea),
          el('div', {}, el('div', { class: 'kv-label' }, t('wfDefLabel')), defArea),
          el('div', { style: 'display:flex;gap:8px;align-items:center' },
            msgInput,
            el('button', {
              type: 'button',
              class: 'btn primary',
              onClick: () => saveWorkflow(nameInput.value.trim(), defArea.value, scriptArea.value, msgInput.value.trim()),
            }, t('saveAndCommit')),
          ),
        ),
      );
    } else if (state.workflowDetail) {
      const det = state.workflowDetail;
      const d = det.definition || {};
      const enabled = !d.disabled;
      const hist = det.history || { commits: [] };
      const ro = Boolean(d.annotations?.readOnlyHint);

      detailCol.append(
        el('div', { class: 'wf-head' },
          el('div', { class: 'wf-title-block' },
            el('h2', {},
              d.title || d.name,
              el('span', { class: 'pill', style: 'font-family:var(--mono)' }, d.name),
              el('span', { class: `pill ${ro ? 'ok' : 'err'}` }, ro ? t('readOnly') : t('mutating')),
            ),
            el('p', {}, d.description || ''),
          ),
          el('div', { class: 'wf-actions' },
            makeSwitch(enabled, (on) => toggleWorkflow(d.name, on)),
            el('button', { type: 'button', class: 'btn', onClick: () => openWorkflowPath(d.name, 'script', false) }, t('openScript')),
            el('button', { type: 'button', class: 'btn', onClick: () => openWorkflowPath(d.name, 'script', true) }, t('openDir')),
            el('button', { type: 'button', class: 'btn', onClick: () => { navigator.clipboard?.writeText(det.script_path || ''); showToast(t('toastCopied')); } }, t('copyPath')),
            el('button', {
              type: 'button',
              class: 'btn danger-ghost',
              onClick: () => { if (confirm(t('deleteWorkflowConfirm', d.name))) void deleteWorkflow(d.name); },
            }, t('deleteWorkflow')),
          ),
        ),
        el('div', { class: 'path-bar' },
          el('div', { class: 'path-chip' },
            el('span', {}, '📄'),
            el('span', { class: 'path-chip-text', title: det.script_path }, det.script_path || ''),
            el('button', { type: 'button', class: 'path-chip-btn', onClick: () => openWorkflowPath(d.name, 'definition', false) }, t('openDef')),
          ),
          ...(d.scopes || []).map((sc) => el('span', { class: `pill ${sc === 'proc' || sc === 'desktop' || sc === 'fs.write' ? 'err' : 'cloud'}` }, sc)),
          ...(d.origins || []).map((o) => el('span', { class: 'pill', style: 'font-family:var(--mono)' }, o)),
          ...(d.programs || []).map((p) => el('span', { class: 'pill err', style: 'font-family:var(--mono)' }, p)),
        ),
        el('div', { class: 'wf-tabs' },
          el('button', { type: 'button', class: `wf-tab${state.workflowTab === 'code' ? ' active' : ''}`, onClick: () => { state.workflowTab = 'code'; renderContent(); } }, t('tabCode')),
          el('button', { type: 'button', class: `wf-tab${state.workflowTab === 'git' ? ' active' : ''}`, onClick: () => { state.workflowTab = 'git'; renderContent(); } },
            `${t('tabGit')} (${(hist.commits || []).length})`,
            hist.dirty ? el('span', { class: 'dirty-dot', style: 'display:inline-block;margin-left:6px' }) : null,
          ),
        ),
      );

      if (state.workflowTab === 'code') {
        const scriptArea = el('textarea', { class: 'code-editor', value: det.script || '' });
        const defArea = el('textarea', { class: 'code-editor sm', value: det.definition_json || '' });
        const msgInput = el('input', { class: 'input-sm', placeholder: t('commitMsgPlaceholder'), style: 'flex:1' });
        detailCol.append(el('div', { class: 'editor-grid' },
          el('div', {}, el('div', { class: 'kv-label' }, t('wfScriptLabel')), scriptArea),
          el('div', {}, el('div', { class: 'kv-label' }, t('wfDefLabel')), defArea),
          el('div', { style: 'display:flex;gap:8px;align-items:center' },
            msgInput,
            el('button', {
              type: 'button',
              class: 'btn primary',
              onClick: () => saveWorkflow(d.name, defArea.value, scriptArea.value, msgInput.value.trim()),
            }, t('saveAndCommit')),
          ),
        ));
      } else {
        if (hist.dirty) {
          detailCol.append(el('div', { class: 'git-banner' },
            el('div', { class: 'git-banner-head' },
              el('strong', { style: 'color:var(--warn)' }, t('wfDirtyBanner')),
              el('button', { type: 'button', class: 'btn primary', onClick: () => commitWorkflowDirty(d.name) }, t('commitSnapshot')),
            ),
            hist.working_diff ? renderDiffBox(hist.working_diff) : null,
          ));
        }
        const commits = hist.commits || [];
        if (!commits.length) {
          detailCol.append(el('div', { class: 'empty-state' }, el('p', {}, t('noCommits'))));
        } else {
          const cList = el('div', { class: 'git-commit-list' });
          for (const c of commits) {
            const isSel = state.selectedCommit === c.hash;
            cList.append(el('div', {
              class: `git-commit${isSel ? ' active' : ''}`,
              onClick: () => selectWorkflowCommit(d.name, c.hash),
            },
              el('div', { class: 'git-commit-top' },
                el('span', { class: 'git-hash' }, c.short_hash),
                el('span', { class: 'git-msg', title: c.message }, c.message),
                el('button', {
                  type: 'button',
                  class: 'btn',
                  style: 'height:24px;font-size:11px',
                  onClick: (e) => {
                    e.stopPropagation();
                    if (confirm(t('rollbackConfirm', d.name, c.short_hash))) void rollbackWorkflow(d.name, c.hash);
                  },
                }, t('rollbackBtn')),
              ),
              el('div', { class: 'git-meta' },
                el('span', {}, c.author),
                el('span', {}, formatDateTime(c.timestamp)),
              ),
            ));
          }
          detailCol.append(cList);
          if (state.selectedCommit && state.selectedDiff) {
            detailCol.append(renderDiffBox(state.selectedDiff));
          }
        }
      }
    }

    wrap.append(el('div', { class: 'wf-layout' }, listCol, detailCol));
    return wrap;
  }

  const CHANNEL_NAMES = { cloudflare: 'Cloudflare Tunnel', openai: 'OpenAI Tunnel', http: 'Remote HTTP' };
  const channelName = (channel) => Object.hasOwn(CHANNEL_NAMES, channel) ? CHANNEL_NAMES[channel] : channel;

  function visibleTunnels() {
    const tunnels = state.access?.tunnels || state.status?.tunnels || [];
    const hasCloudflare = tunnels.some(w => w.name === 'cloudflare' && w.configured);
    return tunnels.filter(w => w.name !== 'http' || (!hasCloudflare && w.configured));
  }

  function tunnelState(wire) {
    if (!wire.configured) return t('tunnelUnconfigured');
    if (!wire.enabled) return t(['active', 'starting', 'stopping'].includes(wire.state) ? 'tunStopping' : 'tunStopped');
    if (wire.state === 'error') return t('tunError');
    if (wire.state === 'active') return t('tunActive');
    return t(wire.state === 'stopping' ? 'tunStopping' : 'tunStarting');
  }

  function accessState(entry) {
    if (entry.state === 'expired') return t('accessExpired');
    return t(entry.enabled ? 'accessActive' : 'accessStopped');
  }

  function durationSelect(remaining, onChange, label = 'TTL') {
    const choices = [
      el('option', { value: '0' }, t('ttlForever')),
      el('option', { value: '1800' }, t('ttl30m')),
      el('option', { value: '7200' }, t('ttl2h')),
      el('option', { value: '86400' }, t('ttl24h')),
    ];
    if (remaining > 0) choices.unshift(el('option', { value: '', selected: true, disabled: true }, t('ttlRemain', Math.ceil(remaining / 60))));
    return el('select', {
      class: 'select-sm', 'aria-label': label,
      onChange: event => onChange(Number(event.target.value)),
    }, ...choices);
  }

  function renderBindings(entry) {
    const callers = (state.access?.entries || []).filter(e => e.kind === 'remote' && e.id !== entry.id);
    const tunnels = state.access?.tunnels || state.status?.tunnels || [];
    return el('div', { class: 'bindings' },
      el('div', { class: 'binding-heading' },
        el('strong', {}, t('bindingsTitle')),
        el('button', { type: 'button', class: 'btn ghost', onClick: () => addBindingDialog(entry) }, t('addBinding')),
      ),
      ...(entry.bindings || []).map(binding => {
        const title = binding.label || binding.id;
        const wire = tunnels.find(w => w.name === binding.channel);
        const auth = t({ bearer: 'bearer', oauth: 'oauth', openai: 'openaiBinding' }[binding.kind] || binding.kind);
        const update = values => void toggleAccess({ kind: 'binding', id: binding.id, ...values });
        return el('div', { class: 'binding-row' },
          el('div', { class: 'binding-meta' },
            el('strong', {}, title),
            el('span', {}, [channelName(binding.channel), auth, accessState(binding), wire && tunnelState(wire)].filter(Boolean).join(' · ')),
          ),
          el('div', { class: 'binding-actions' },
            entry.enabled && binding.enabled && wire?.configured && !wire.enabled ? el('button', {
              type: 'button', class: 'btn primary',
              onClick: () => void changeTunnel(wire.name, true),
            }, t('startTunnel', channelName(wire.name))) : null,
            makeSwitch(binding.enabled, enabled => update({
              enabled, ttl_seconds: enabled && binding.state === 'expired' ? 0 : undefined,
            }), false, title),
            durationSelect(binding.ttl_remaining_seconds, ttl => update({ ttl_seconds: ttl }), `${title} · TTL`),
            callers.length ? el('button', { type: 'button', class: 'btn ghost', onClick: () => moveBindingDialog(binding, callers) }, t('moveBinding')) : null,
            binding.removable ? el('button', {
              type: 'button', class: 'btn ghost danger',
              onClick: () => { if (confirm(t('revokeBindingConfirm', title))) void removeAccessEntry('binding', binding.id); },
            }, t('revokeBinding')) : null,
          ),
        );
      }),
    );
  }

  // A remote caller always has the headless sandbox; each owner profile it may act as is granted here.
  function renderProfilePicker(entry, availProfiles) {
    const granted = new Set(entry.browser_profiles || []);
    const ids = [...new Set([...availProfiles.map(p => p.id), ...granted])].sort();
    const names = new Map(availProfiles.map(p => [p.id, p.name]));
    const chips = ids.map((id) => {
      const on = granted.has(id);
      const name = names.get(id);
      return el('button', {
        type: 'button',
        class: `wf-chip${on ? ' checked' : ''}`,
        title: id,
        onClick: () => {
          const next = new Set(granted);
          if (on) next.delete(id); else next.add(id);
          void toggleAccess({ kind: entry.kind, id: entry.id, browser_profiles: [...next] });
        },
      }, (on ? '✓ ' : '') + (name && name !== id.split('/').pop() ? `${id} · ${name}` : id));
    });
    return el('div', { class: 'card-row', style: 'flex-direction:column;align-items:flex-start;gap:6px' },
      el('span', { style: 'font-size:12px;color:var(--ink-3)' }, t('browserProfiles')),
      el('div', { class: 'wf-chips' }, ...chips, granted.size ? null : el('span', { class: 'muted-text' }, t('browserProfilesHint'))),
    );
  }

  function renderAccessCard(entry, availWorkflows, availProfiles = []) {
    const isOn = Boolean(entry.enabled);
    const curMode = entry.mode || 'workflows';
    const checkedSet = new Set(entry.workflows || []);

    const ttlSel = durationSelect(entry.ttl_remaining_seconds, ttl =>
      void toggleAccess({ kind: entry.kind, id: entry.id, ttl_seconds: ttl }),
    );

    const modes = [
      { id: 'workflows', label: t('modeWorkflows') },
      { id: 'read_only', label: t('modeReadOnly') },
      { id: 'full', label: t('modeFull') },
    ];
    const modeSeg = entry.kind === 'client' ? null : el('div', { class: 'mode-seg' },
      ...modes.map((m) => el('button', {
        type: 'button',
        class: `mode-btn${curMode === m.id ? ' active' : ''}`,
        onClick: () => toggleAccess({ kind: entry.kind, id: entry.id, mode: m.id }),
      }, m.label)),
    );

    let flowPicker = null;
    if (curMode === 'workflows' || entry.kind === 'web') {
      const candidates = entry.kind === 'client'
        ? availWorkflows.filter(wf => wf.scopes?.includes('tab') && wf.annotations?.readOnlyHint && !wf.annotations?.destructiveHint)
        : availWorkflows.filter(wf => (curMode === 'workflows' || wf.scopes?.includes('tab'))
          && (curMode !== 'read_only' || (wf.annotations?.readOnlyHint && !wf.annotations?.destructiveHint)));
      const chips = candidates.map((wf) => {
        const isChecked = checkedSet.has(wf.name);
        return el('button', {
          type: 'button',
          class: `wf-chip${isChecked ? ' checked' : ''}`,
          title: wf.description || wf.name,
          onClick: () => {
            const next = new Set(checkedSet);
            if (isChecked) next.delete(wf.name); else next.add(wf.name);
            const payload = { kind: entry.kind, id: entry.id, set_workflows: true, workflows: [...next] };
            if ((entry.kind === 'client' || entry.kind === 'web' && wf.scopes?.includes('tab')) && !isChecked) {
              accessForm(wf.title || wf.name, [
                dialogField(t('targetPage'), dialogInput('target', { type: 'url', required: true, placeholder: wf.origins?.[0] || 'https://' })),
              ], data => changeAccess('set', { ...payload, targets: { [wf.name]: data.get('target').trim() } }, true));
            } else {
              void toggleAccess(payload);
            }
          },
        }, isChecked ? '✓ ' + wf.name : wf.name);
      });
      flowPicker = el('div', { class: 'wf-chips' },
        ...chips, checkedSet.size ? null : el('span', { class: 'muted-text' }, t('noWorkflowsPicked')),
      );
    }

    const titleRow = el('div', { class: 'card-tags' },
      el('span', { class: 'card-title' }, entry.label),
      entry.channel ? el('span', { class: 'pill' }, entry.channel) : null,
      entry.auth_label ? el('span', { class: 'pill' }, entry.auth_label) : null,
    );

    return el('div', { class: `access-card${isOn ? ' on' : ''}` },
      el('div', { class: 'card-head' },
        el('div', { style: 'min-width:0' },
          titleRow,
          entry.detail ? el('div', { style: 'font-family:var(--mono);font-size:11.5px;color:var(--ink-3);margin-top:3px' }, entry.detail) : null,
        ),
        el('div', { style: 'display:flex;align-items:center;gap:8px;flex-shrink:0' },
          el('span', { class: `pill ${isOn ? 'ok' : ''}` }, accessState(entry)),
          makeSwitch(isOn, (on) => toggleAccess({
            kind: entry.kind,
            id: entry.id,
            enabled: on,
            ttl_seconds: on && entry.state === 'expired' ? 0 : undefined,
          }), !entry.configured && !isOn, entry.label),
          entry.removable ? el('button', {
            type: 'button',
            class: 'icon-btn',
            'aria-label': t('removeEntryConfirm', entry.label),
            onClick: () => { if (confirm(t('removeEntryConfirm', entry.label))) void removeAccessEntry(entry.kind, entry.id); },
          }, '×') : null,
        ),
      ),
      entry.kind === 'remote' ? renderBindings(entry) : null,
      modeSeg,
      flowPicker,
      entry.kind === 'remote' ? renderProfilePicker(entry, availProfiles) : null,
      el('div', { class: 'card-row' },
        el('span', { style: 'font-size:12px;color:var(--ink-3)' }, 'TTL'),
        ttlSel,
      ),
    );
  }

  function renderAccess() {
    const col = el('div', { class: 'access-col' });
    const snap = state.access || state.status?.access || { entries: [], available_workflows: [], active_external: 0 };
    const entries = snap.entries || [];
    const avail = snap.available_workflows || [];
    const profiles = snap.available_profiles || [];
    const activeN = snap.active_external || 0;

    col.append(el('div', { class: 'access-toolbar' },
      el('button', { type: 'button', class: 'btn', onClick: addSiteDialog }, t('addSiteBtn')),
      el('button', { type: 'button', class: 'btn primary', onClick: addCallerDialog }, t('addCaller')),
      activeN > 0 ? el('button', {
        type: 'button',
        class: 'btn stop-btn',
        onClick: () => { if (confirm(t('disconnectAllConfirm'))) void disconnectAllExternal(); },
      }, t('disconnectAll')) : null,
    ));

    col.append(entries.length
      ? el('div', { class: 'access-grid' }, ...entries.map(e => renderAccessCard(e, avail, profiles)))
      : el('div', { class: 'card' }, el('p', { class: 'card-desc' }, t('accessEmpty'))));
    return col;
  }

  function renderTunnel(wire) {
    const running = wire.state === 'active';
    const label = channelName(wire.name);
    const keys = {
      cloudflare: 'http.public_host · cloudflare.tunnel_token',
      openai: 'openai.tunnel_id · openai.api_key',
      http: 'http.listen',
    }[wire.name];
    return el('div', { class: `access-card${running ? ' on' : ''}${wire.state === 'error' ? ' err' : ''}` },
      el('div', { class: 'card-head' },
        el('div', { class: 'card-title' }, label),
        el('div', { class: 'binding-actions' },
          el('span', { class: 'muted-text' }, t('activeBindingCount', wire.active_bindings || 0)),
          el('span', { class: `pill ${running ? 'ok' : ''}` }, tunnelState(wire)),
          makeSwitch(wire.enabled, enabled => void changeTunnel(wire.name, enabled), !wire.configured && !wire.enabled, label),
        ),
      ),
      wire.address ? el('code', {}, wire.address) : null,
      el('p', { class: 'card-desc' }, t(`${wire.name}Config`)),
      keys ? el('div', { class: 'binding-meta' }, el('span', {}, t('tunnelConfigKey')), el('code', {}, keys)) : null,
      wire.last_error ? el('div', { class: 'code-box err-box' }, wire.last_error) : null,
    );
  }

  function renderConnections() {
    const col = el('div', { class: 'access-col' },
      el('section', { class: 'access-section' },
        el('div', { class: 'access-section-title' }, t('tunnelHeading')),
        el('div', { class: 'access-grid' }, ...visibleTunnels().map(renderTunnel)),
      ),
    );
    const instances = state.status?.browser?.instances || [];
    if (instances.length) {
      col.append(el('section', { class: 'access-section' },
        el('div', { class: 'access-section-title' }, t('browsersTitle')),
        el('div', { class: 'card' },
          el('div', { class: 'table-wrap' },
            el('table', { class: 'mini' },
              el('thead', {}, el('tr', {}, el('th', {}, 'ID'), el('th', {}, 'Browser'), el('th', {}, 'State'), el('th', {}, ''))),
              el('tbody', {}, ...instances.map((b) => el('tr', {},
                el('td', { style: 'font-family:var(--mono)' }, b.browser_id),
                el('td', {}, b.label || b.browser || '—'),
                el('td', {}, el('span', { class: `pill ${b.connected ? 'ok' : (b.state === 'awaiting_approval' ? 'cloud' : '')}` }, b.state || (b.connected ? t('connected') : 'offline'))),
                el('td', { style: 'text-align:right' }, b.connected ? null : el('button', { type: 'button', class: 'btn', onClick: () => connectBrowser(b.browser_id) }, t('connectBtn'))),
              ))),
            ),
          ),
        ),
      ));
    }

    return col;
  }

  function renderContent() {
    renderTopbar();
    const area = $('contentArea');
    area.replaceChildren();
    if (state.view === 'workflows') area.append(renderWorkflows());
    else if (state.view === 'access') area.append(renderAccess());
    else if (state.view === 'connections') area.append(renderConnections());
    else area.append(renderTimeline(state.events, state.view === 'search'));
  }

  function openLightbox(src) {
    $('lightboxImg').src = src;
    $('lightbox').classList.remove('hidden');
  }

  // --- Navigation & Data Actions ---

  async function selectAgent(agentId) {
    state.view = 'agent';
    state.agentId = agentId;
    state.sessionId = null;
    state.searchQuery = '';
    $('searchInput').value = '';
    renderSidebar();
    const res = await apiGet(`/ui/api/events?agent_id=${encodeURIComponent(agentId)}&limit=250`);
    state.events = res.events || [];
    renderContent();
  }

  async function selectSession(sid) {
    state.view = 'session';
    state.sessionId = sid;
    state.sessionWires.clear();
    state.events = [];
    const s = state.sessions.find((x) => x.id === sid);
    if (s) state.agentId = s.agent_id;
    state.searchQuery = '';
    $('searchInput').value = '';
    renderSidebar();
    renderContent();
    await loadSessionEvents(sid);
    if (state.view === 'session' && state.sessionId === sid) renderContent();
  }

  async function loadSessionEvents(sid) {
    const res = await apiGet(`/ui/api/events?session_id=${encodeURIComponent(sid)}&limit=400`);
    if (state.view !== 'session' || state.sessionId !== sid) return;
    state.events = res.events || [];
    for (const wire of res.wires || []) state.sessionWires.add(wire);
  }

  async function selectWorkflowsView() {
    state.view = 'workflows';
    state.creatingWorkflow = false;
    renderSidebar();
    const res = await apiGet('/ui/api/workflows');
    state.workflows = res.workflows || [];
    if (!state.selectedWorkflow && state.workflows.length) {
      state.selectedWorkflow = state.workflows[0].definition?.name || null;
    }
    if (state.selectedWorkflow) {
      await loadWorkflowDetail(state.selectedWorkflow);
    } else {
      state.workflowDetail = null;
      renderContent();
    }
  }

  async function selectWorkflow(name) {
    state.creatingWorkflow = false;
    state.selectedWorkflow = name;
    state.selectedCommit = null;
    state.selectedDiff = '';
    await loadWorkflowDetail(name);
  }

  async function loadWorkflowDetail(name) {
    try {
      state.workflowDetail = await apiGet(`/ui/api/workflows/detail?name=${encodeURIComponent(name)}&limit=40`);
    } catch {
      state.workflowDetail = null;
    }
    renderSidebar();
    renderContent();
  }

  function startNewWorkflow() {
    state.creatingWorkflow = true;
    renderContent();
  }

  async function saveWorkflow(name, defJSON, script, message) {
    try {
      const res = await apiPost('/ui/api/workflows/save', { name, definition_json: defJSON, script, message });
      state.workflows = res.workflows || state.workflows;
      state.creatingWorkflow = false;
      state.selectedWorkflow = name;
      state.workflowDetail = res.detail || null;
      showToast(t('toastSaved'));
      renderSidebar();
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function toggleWorkflow(name, enabled) {
    try {
      const res = await apiPost('/ui/api/workflows/toggle', { name, enabled });
      state.workflows = res.workflows || state.workflows;
      if (state.selectedWorkflow === name && res.detail) state.workflowDetail = res.detail;
      showToast(t('toastSaved'));
      renderSidebar();
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function deleteWorkflow(name) {
    try {
      const res = await apiPost('/ui/api/workflows/delete', { name });
      state.workflows = res.workflows || [];
      state.selectedWorkflow = state.workflows[0]?.definition?.name || null;
      state.workflowDetail = null;
      if (state.selectedWorkflow) await loadWorkflowDetail(state.selectedWorkflow);
      else { renderSidebar(); renderContent(); }
      showToast(t('toastSaved'));
    } catch (err) { showToast(err.message); }
  }

  async function selectWorkflowCommit(name, hash) {
    state.selectedCommit = hash;
    state.selectedDiff = '';
    renderContent();
    try {
      const res = await apiGet(`/ui/api/workflows/diff?name=${encodeURIComponent(name)}&commit=${encodeURIComponent(hash)}`);
      state.selectedDiff = res.diff || '(empty diff)';
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function rollbackWorkflow(name, commit) {
    try {
      const res = await apiPost('/ui/api/workflows/rollback', { name, commit });
      state.workflows = res.workflows || state.workflows;
      state.workflowDetail = res.detail || null;
      state.selectedCommit = null;
      state.selectedDiff = '';
      showToast(t('toastSaved'));
      renderSidebar();
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function commitWorkflowDirty(name) {
    try {
      const res = await apiPost('/ui/api/workflows/commit', { name, message: '' });
      state.workflows = res.workflows || state.workflows;
      state.workflowDetail = res.detail || null;
      showToast(t('toastSaved'));
      renderSidebar();
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function openWorkflowPath(name, target, reveal) {
    try {
      await apiPost('/ui/api/workflows/open', { name, target, reveal });
      showToast(t('toastOpened'));
    } catch (err) { showToast(err.message); }
  }

  async function importWorkflowsFromGit(repoUrl, ref, selected) {
    state.wfBusy = true;
    renderContent();
    try {
      const res = await apiPost('/ui/api/workflows/import', { repo_url: repoUrl, ref, selected });
      state.workflows = res.workflows || state.workflows;
      state.wfPanel = '';
      state.wfImport = { url: '', ref: '', names: '' };
      const imported = res.import?.imported || [];
      if (imported.length) {
        state.selectedWorkflow = imported[0];
        await loadWorkflowDetail(state.selectedWorkflow);
      }
      showToast(t('toastImported', imported.length, res.import?.skipped?.length || 0));
    } catch (err) { showToast(err.message); }
    finally {
      state.wfBusy = false;
      renderSidebar();
      renderContent();
    }
  }

  async function toggleWorkflowSyncPanel() {
    if (state.wfPanel === 'sync') {
      state.wfPanel = '';
      renderContent();
      return;
    }
    state.wfPanel = 'sync';
    renderContent();
    try {
      state.wfRemote = await apiGet('/ui/api/workflows/remote');
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function syncWorkflowRemote(action, remoteUrl) {
    state.wfBusy = true;
    renderContent();
    try {
      const res = await apiPost('/ui/api/workflows/sync', { action, remote_url: remoteUrl });
      state.wfRemote = res.remote || state.wfRemote;
      if (action === 'set_remote') state.wfRemoteDraft = null;
      if (res.workflows) state.workflows = res.workflows;
      if (action === 'pull') {
        const names = state.workflows.map(item => item.definition?.name).filter(Boolean);
        if (!names.includes(state.selectedWorkflow)) state.selectedWorkflow = names[0] || null;
        if (state.selectedWorkflow) await loadWorkflowDetail(state.selectedWorkflow);
        else state.workflowDetail = null;
      }
      showToast(t('toastSynced'));
    } catch (err) { showToast(err.message); }
    finally {
      state.wfBusy = false;
      renderSidebar();
      renderContent();
    }
  }

  async function selectAccessView(view = 'access') {
    state.view = view;
    renderSidebar();
    renderContent();
    const revision = state.accessRevision;
    try {
      const [st, acc] = await Promise.all([apiGet('/ui/api/status'), apiGet('/ui/api/access')]);
      state.status = st;
      if (!state.accessBusy && revision === state.accessRevision) state.access = acc;
      renderSidebar();
      renderSovereignBar();
      if (state.view === view) renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function updateAccessSnapshot(url, body, message, raiseError = false) {
    if (state.accessBusy) return null;
    state.accessBusy = true;
    state.accessRevision++;
    try {
      const res = await apiPost(url, body);
      state.access = res.access;
      showToast(t(message));
      return res;
    } catch (err) {
      if (raiseError) throw err;
      showToast(err.message);
      return null;
    } finally {
      state.accessBusy = false;
      state.accessRevision++;
      renderSidebar();
      renderSovereignBar();
      if (state.view === 'access' || state.view === 'connections') renderContent();
      queueAccessSnapshot();
    }
  }

  const changeAccess = (path, body, raiseError) => updateAccessSnapshot(`/ui/api/access/${path}`, body, 'toastSaved', raiseError);
  const changeTunnel = (name, enabled) => updateAccessSnapshot('/ui/api/tunnels/set', { name, enabled }, enabled ? 'tunnelStartRequested' : 'tunnelStopRequested');
  const toggleAccess = (update) => changeAccess('set', update);
  const removeAccessEntry = (kind, id) => changeAccess('remove', { kind, id });
  const disconnectAllExternal = () => changeAccess('disconnect_all', {});

  function showLocalDialog(title, content, actions, closeLabel = t('cancel')) {
    const dialog = el('dialog', { class: 'local-dialog', 'aria-label': title },
      el('header', { class: 'card-title' }, title),
      content,
    );
    const buttons = el('div', { class: 'dialog-actions' }, ...actions,
      el('button', { type: 'button', class: 'btn', onClick: () => dialog.close() }, closeLabel),
    );
    (content instanceof HTMLFormElement ? content : dialog).append(buttons);
    dialog.addEventListener('close', () => dialog.remove(), { once: true });
    document.body.append(dialog);
    dialog.showModal();
    return dialog;
  }

  const dialogField = (label, control) => el('label', { class: 'dialog-field' }, el('span', {}, label), control);
  const dialogInput = (name, options = {}) => el('input', {
    class: 'input-sm', type: 'text', name, autocomplete: 'off', spellcheck: 'false', ...options,
  });

  function accessForm(title, fields, submit) {
    const error = el('p', { class: 'dialog-error', role: 'alert', hidden: true });
    const form = el('form', { class: 'dialog-fields' }, ...fields, error);
    const save = el('button', { type: 'submit', class: 'btn primary' }, t('save'));
    const dialog = showLocalDialog(title, form, [save]);
    form.addEventListener('submit', async event => {
      event.preventDefault();
      save.disabled = true;
      error.hidden = true;
      try {
        const result = await submit(new FormData(form));
        if (result) {
          dialog.close();
          if (result.token) showIssuedToken(result.token);
        }
      } catch (err) {
        error.textContent = err.message;
        error.hidden = false;
      } finally {
        save.disabled = false;
      }
    });
  }

  function showIssuedToken(token) {
    const input = dialogInput('issued-token', { value: token, readonly: true });
    const copy = el('button', { type: 'button', class: 'btn primary', onClick: async () => {
      try {
        await navigator.clipboard.writeText(input.value);
        showToast(t('tokenCopied'));
      } catch {
        input.select();
      }
    } }, t('copyToken'));
    showLocalDialog(t('tokenIssued'),
      el('div', { class: 'dialog-fields' }, el('p', { class: 'card-desc' }, t('tokenHint')), input),
      [copy], t('save'),
    );
    input.select();
  }

  function addCallerDialog() {
    accessForm(t('addCaller'), [
      dialogField(t('callerID'), dialogInput('id', { required: true, placeholder: 'research' })),
      dialogField(t('callerLabel'), dialogInput('label', { placeholder: 'Research' })),
    ], data => changeAccess('caller/add', { id: data.get('id').trim(), label: data.get('label').trim() }, true));
  }

  function addSiteDialog() {
    accessForm(t('addSiteBtn'), [
      dialogField(t('addSiteBtn'), dialogInput('site', { required: true, placeholder: t('addSitePlaceholder') })),
    ], data => changeAccess('web/add', { site: data.get('site').trim(), workflows: [] }, true));
  }

  function addBindingDialog(caller) {
    const kind = el('select', { name: 'kind', class: 'select-sm' },
      ...['bearer', 'oauth', 'openai'].map(value =>
        el('option', { value }, t(value === 'openai' ? 'openaiBinding' : value)),
      ),
    );
    const channel = el('select', { name: 'channel', class: 'select-sm' },
      ...['cloudflare', 'http'].map(value => el('option', { value }, channelName(value))),
    );
    const channelField = dialogField(t('channel'), channel);
    const subject = dialogInput('subject');
    const subjectField = dialogField('', subject);
    const paint = () => {
      const openai = kind.value === 'openai';
      channelField.hidden = openai;
      subjectField.hidden = openai;
      subject.required = kind.value === 'oauth';
      subjectField.firstElementChild.textContent = t(kind.value === 'oauth' ? 'oauthClientID' : 'bindingName');
    };
    kind.addEventListener('change', () => { subject.value = ''; paint(); });
    paint();
    accessForm(`${t('addBinding')} · ${caller.label}`, [dialogField(t('bindingKind'), kind), channelField, subjectField], data =>
      changeAccess('binding/add', {
        caller_id: caller.id,
        kind: kind.value,
        subject: kind.value === 'openai' ? undefined : data.get('subject').trim(),
        channel: kind.value === 'openai' ? 'openai' : channel.value,
      }, true),
    );
  }

  function moveBindingDialog(binding, callers) {
    const options = callers.map(caller => el('option', { value: caller.id }, caller.label));
    accessForm(t('moveBinding'), [
      dialogField(t('callerID'), el('select', { name: 'caller_id', class: 'select-sm' }, ...options)),
    ], data => changeAccess('set', { kind: 'binding', id: binding.id, caller_id: data.get('caller_id') }, true));
  }

  async function connectBrowser(browserId) {
    try {
      await apiPost('/ui/api/browser/connect', { browser_id: browserId });
      state.status = await apiGet('/ui/api/status');
      renderSovereignBar();
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function openSessionPath(path, reveal) {
    try {
      await apiPost('/ui/api/sessions/open', { path, reveal });
      showToast(t('toastOpened'));
    } catch (err) { showToast(err.message); }
  }

  async function renameSession(s) {
    const next = prompt(t('renamePrompt'), sessionDisplayTitle(s));
    if (!next || !next.trim()) return;
    try {
      const res = await apiPost('/ui/api/sessions/rename', { session_id: s.id, title: next.trim() });
      upsertSession(res.session);
      renderSidebar();
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  async function cleanAgentFinished(agentId) {
    if (!confirm(t('cleanFinishedConfirm', agentId))) return;
    try {
      const res = await apiPost('/ui/api/sessions/clean_done', { agent_id: agentId });
      showToast(t('toastDeleted', res.deleted?.sessions ?? 0, res.deleted?.events ?? 0));
      await refreshAll();
    } catch (err) { showToast(err.message); }
  }

  async function kickSession(sid) {
    if (!confirm(t('kickConfirm'))) return;
    try {
      await apiPost('/ui/api/sessions/kick', { session_id: sid });
      showToast(t('toastKicked'));
      await refreshAll();
    } catch (err) { showToast(err.message); }
  }

  async function deleteAudit(req) {
    try {
      const res = await apiPost('/ui/api/audit/delete', req);
      showToast(t('toastDeleted', res.deleted?.sessions ?? 0, res.deleted?.events ?? 0));
      const [sessRes, st] = await Promise.all([apiGet('/ui/api/sessions?limit=200'), apiGet('/ui/api/status')]);
      state.sessions = sessRes.sessions || [];
      state.status = st;
      if (state.view === 'session' && !state.sessions.some((s) => s.id === state.sessionId)) {
        const folders = realAgentFolders();
        if (folders.length) await selectAgent(folders[0].agentId);
        else await selectWorkflowsView();
        return;
      }
      if (state.view === 'agent' && !state.sessions.some((s) => s.agent_id === state.agentId)) {
        const folders = realAgentFolders();
        if (folders.length) await selectAgent(folders[0].agentId);
        else await selectWorkflowsView();
        return;
      }
      renderSidebar();
      renderContent();
    } catch (err) { showToast(err.message); }
  }

  function upsertSession(sess) {
    if (!sess || !sess.id) return;
    const idx = state.sessions.findIndex((s) => s.id === sess.id);
    if (idx >= 0) state.sessions[idx] = sess;
    else state.sessions.unshift(sess);
  }

  function upsertEvent(ev) {
    if (!ev || !ev.id) return;
    if (state.view === 'session' && ev.session_id !== state.sessionId) return;
    if (state.view === 'agent' && ev.agent_id !== state.agentId) return;
    if (state.view !== 'session' && state.view !== 'agent') return;
    if (state.view === 'session' && ev.kind === 'tool_call' && ev.wire) state.sessionWires.add(ev.wire);
    const idx = state.events.findIndex((x) => x.id === ev.id);
    if (idx >= 0) state.events[idx] = ev;
    else state.events.push(ev);
  }

  async function refreshAll() {
    const accessRevision = state.accessRevision;
    const [st, sessRes, wfRes, accRes] = await Promise.all([
      apiGet('/ui/api/status'),
      apiGet('/ui/api/sessions?limit=200'),
      apiGet('/ui/api/workflows'),
      apiGet('/ui/api/access'),
    ]);
    state.status = st;
    state.sessions = sessRes.sessions || [];
    state.workflows = wfRes.workflows || [];
    if (!state.accessBusy && accessRevision === state.accessRevision) state.access = accRes;

    // Initial landing: jump straight to the most recently active real Agent (or Workflows if empty).
    if (!state.view) {
      const folders = realAgentFolders();
      if (folders.length > 0) {
        state.view = 'agent';
        state.agentId = folders[0].agentId;
      } else {
        state.view = 'workflows';
      }
    }

    if (state.view === 'agent' && state.agentId) {
      const ev = await apiGet(`/ui/api/events?agent_id=${encodeURIComponent(state.agentId)}&limit=250`);
      state.events = ev.events || [];
    } else if (state.view === 'session' && state.sessionId) {
      await loadSessionEvents(state.sessionId);
    } else if (state.view === 'workflows') {
      if (!state.selectedWorkflow && state.workflows.length) state.selectedWorkflow = state.workflows[0].definition?.name || null;
      if (state.selectedWorkflow) {
        try { state.workflowDetail = await apiGet(`/ui/api/workflows/detail?name=${encodeURIComponent(state.selectedWorkflow)}&limit=40`); } catch { state.workflowDetail = null; }
      }
    }
    renderSidebar();
    renderSovereignBar();
    renderContent();
  }

  let accessRefreshTimer;
  function queueAccessSnapshot() {
    if (accessRefreshTimer !== undefined) return;
    accessRefreshTimer = setTimeout(async () => {
      accessRefreshTimer = undefined;
      if (state.accessBusy) return; // changeAccess requests a fresh snapshot after the mutation.
      const revision = state.accessRevision;
      try {
        const snapshot = await apiGet('/ui/api/access');
        if (state.accessBusy || revision !== state.accessRevision) return;
        state.access = snapshot;
        renderSidebar();
        renderSovereignBar();
        if (state.view === 'access' || state.view === 'connections') renderContent();
      } catch { /* The stream reconnect or next refresh can recover the snapshot. */ }
    }, 80);
  }

  function connectSSE() {
    const es = new EventSource('/ui/api/stream');
    const dot = $('sseDot');
    es.onopen = () => {
      dot.classList.remove('off');
      dot.textContent = 'LIVE';
      queueAccessSnapshot();
    };
    es.onerror = () => { dot.classList.add('off'); dot.textContent = 'WAIT'; };
    es.addEventListener('event', (msg) => {
      try {
        const pkt = JSON.parse(msg.data);
        if (pkt.session) upsertSession(pkt.session);
        if (pkt.event) {
          upsertEvent(pkt.event);
          if (pkt.event.wire === 'system' && ['access', 'system'].includes(pkt.event.kind)) queueAccessSnapshot();
        }
        renderSidebar();
        if (state.view === 'agent' || state.view === 'session') renderContent();
      } catch { /* ignore */ }
    });
    es.addEventListener('session', (msg) => {
      try {
        const pkt = JSON.parse(msg.data);
        if (pkt.session) upsertSession(pkt.session);
        renderSidebar();
        if (state.view === 'session' && pkt.session?.id === state.sessionId) renderContent();
      } catch { /* ignore */ }
    });
  }

  // --- Wire UI controls ---

  $('langBtn').addEventListener('click', () => {
    lang = lang === 'zh' ? 'en' : 'zh';
    localStorage.setItem('lrmcp_ui_lang', lang);
    applyThemeAndLang();
    renderSidebar();
    renderContent();
  });
  $('themeBtn').addEventListener('click', () => {
    theme = theme === 'dark' ? 'light' : 'dark';
    localStorage.setItem('lrmcp_ui_theme', theme);
    applyThemeAndLang();
  });
  for (const btn of document.querySelectorAll('.nav-item')) {
    btn.addEventListener('click', () => {
      if (btn.dataset.view === 'workflows') void selectWorkflowsView();
      else if (btn.dataset.view === 'access') void selectAccessView();
      else if (btn.dataset.view === 'connections') void selectAccessView('connections');
    });
  }
  $('stopDesktopBtn').addEventListener('click', async () => {
    try {
      await apiPost('/ui/api/desktop/stop', {});
      showToast(t('toastDesktopStopped'));
      state.status = await apiGet('/ui/api/status');
      renderSovereignBar();
    } catch (err) { showToast(err.message); }
  });
  $('lightbox').addEventListener('click', () => $('lightbox').classList.add('hidden'));

  let searchTimer = null;
  $('searchInput').addEventListener('input', (e) => {
    const q = e.target.value.trim();
    clearTimeout(searchTimer);
    if (!q) {
      const folders = realAgentFolders();
      if (folders.length) void selectAgent(folders[0].agentId);
      else void selectWorkflowsView();
      return;
    }
    searchTimer = setTimeout(async () => {
      state.view = 'search';
      state.searchQuery = q;
      renderSidebar();
      const res = await apiGet(`/ui/api/search?q=${encodeURIComponent(q)}&limit=80`);
      state.events = res.events || [];
      renderContent();
    }, 180);
  });

  applyThemeAndLang();
  void refreshAll();
  connectSSE();
})();
