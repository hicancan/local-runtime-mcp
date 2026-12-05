// This profile as a CDP endpoint. lrmcp speaks plain CDP to it over a dedicated
// socket. chrome.debugger has no browser root, so the few browser-level methods lrmcp
// needs (Browser.getVersion and the Target.* set) are answered here with chrome.tabs;
// every session command goes to chrome.debugger. Installing the extension with the
// "debugger" permission was the consent, so no connection waits for an "Allow" click,
// and only this profile's tabs are ever reachable. Before serving, the extension
// proves which profile it is (see the probe below); lrmcp then names it as such.
// A top-level session is named after its target; child sessions (frames, workers)
// keep the ids CDP gives them and are routed through their root target.
const TOP = 'T.';
const PROBE_KEY = 'lrmcpProfileProbe';
class CDPError extends Error {
    code;
    constructor(code, message) {
        super(message);
        this.code = code;
    }
}
export function serveCDP(address, auth, signal) {
    return new Promise((resolve, reject) => {
        const socket = new WebSocket(`ws://${address}/v1/cdp`);
        const attached = new Set();
        const roots = new Map();
        const tabTargets = new Map();
        let ready = false, settled = false;
        const emit = (frame) => { if (socket.readyState === WebSocket.OPEN)
            socket.send(JSON.stringify(frame)); };
        const released = (targetId, reason) => {
            if (!attached.delete(targetId))
                return;
            for (const [session, root] of roots)
                if (root === targetId)
                    roots.delete(session);
            emit({ method: 'Target.detachedFromTarget', params: { sessionId: TOP + targetId, targetId, reason } });
        };
        const onEvent = (source, method, params) => {
            if (!source.targetId || !attached.has(source.targetId))
                return;
            if (method === 'Target.attachedToTarget' && params?.sessionId)
                roots.set(params.sessionId, source.targetId);
            if (method === 'Target.detachedFromTarget' && params?.sessionId)
                roots.delete(params.sessionId);
            emit({ method, params, sessionId: source.sessionId ?? TOP + source.targetId });
        };
        const onDetach = (source, reason) => { if (source.targetId)
            released(source.targetId, reason); };
        const onRemoved = (tabId) => {
            const targetId = tabTargets.get(tabId);
            if (!targetId)
                return;
            tabTargets.delete(tabId);
            released(targetId, 'target_closed');
            emit({ method: 'Target.targetDestroyed', params: { targetId } });
        };
        const finish = (error) => {
            if (settled)
                return;
            settled = true;
            signal.removeEventListener('abort', abort);
            chrome.debugger.onEvent.removeListener(onEvent);
            chrome.debugger.onDetach.removeListener(onDetach);
            chrome.tabs.onRemoved.removeListener(onRemoved);
            for (const targetId of attached)
                void chrome.debugger.detach({ targetId }).catch(() => { });
            attached.clear();
            socket.onopen = socket.onmessage = socket.onerror = socket.onclose = null;
            socket.close();
            error ? reject(error) : resolve();
        };
        const abort = () => finish();
        signal.addEventListener('abort', abort, { once: true });
        if (signal.aborted) {
            finish();
            return;
        }
        async function targets() {
            const tabs = new Set((await chrome.tabs.query({})).map(tab => tab.id));
            const out = [];
            for (const target of await chrome.debugger.getTargets()) {
                if (target.tabId === undefined || !tabs.has(target.tabId))
                    continue;
                tabTargets.set(target.tabId, target.id);
                out.push({ targetId: target.id, type: target.type, title: target.title, url: target.url, attached: attached.has(target.id), browserContextId: auth.instance_id });
            }
            return out;
        }
        async function tabOf(targetId) {
            const target = (await chrome.debugger.getTargets()).find(t => t.id === targetId);
            if (target?.tabId === undefined)
                throw new CDPError(-32602, `No target with given id found: ${targetId}`);
            return target.tabId;
        }
        async function createTarget(params) {
            const url = typeof params.url === 'string' && params.url ? params.url : 'about:blank';
            const focused = params.background !== true;
            let tabId;
            if (params.newWindow === true) {
                tabId = (await chrome.windows.create({ url, focused }))?.tabs?.[0]?.id;
            }
            else {
                try {
                    tabId = (await chrome.tabs.create({ url, active: focused })).id;
                }
                catch {
                    // The profile is loaded but has no window: a tab needs one of its own.
                    tabId = (await chrome.windows.create({ url, focused }))?.tabs?.[0]?.id;
                }
            }
            if (tabId === undefined)
                throw new CDPError(-32000, 'browser did not create a tab');
            for (let i = 0; i < 125; i++) {
                const target = (await chrome.debugger.getTargets()).find(t => t.tabId === tabId);
                if (target) {
                    tabTargets.set(tabId, target.id);
                    return target.id;
                }
                await new Promise(r => setTimeout(r, 40));
            }
            throw new CDPError(-32000, 'new tab did not become a debug target within 5s');
        }
        // Browsers refuse to let an extension navigate a tab to a data: URL, so an HTML
        // one becomes the document of the blank page instead, and loads like one.
        async function openData(targetId, sessionId, url) {
            const html = dataHTML(url);
            const tree = await chrome.debugger.sendCommand({ targetId }, 'Page.getFrameTree');
            const frameId = tree.frameTree.frame.id;
            await chrome.debugger.sendCommand({ targetId }, 'Page.setDocumentContent', { frameId, html });
            emit({ method: 'Page.loadEventFired', params: { timestamp: performance.now() / 1000 }, sessionId });
            return { frameId, loaderId: '' };
        }
        async function handle(frame) {
            const method = frame.method ?? '';
            const params = frame.params ?? {};
            if (frame.sessionId) {
                const top = frame.sessionId.startsWith(TOP) ? frame.sessionId.slice(TOP.length) : undefined;
                const root = top ?? roots.get(frame.sessionId);
                if (!root || !attached.has(root))
                    throw new CDPError(-32001, `Session with given id not found: ${frame.sessionId}`);
                if (method === 'Page.navigate' && top !== undefined && typeof params.url === 'string' && /^data:/i.test(params.url)) {
                    return openData(root, frame.sessionId, params.url);
                }
                return chrome.debugger.sendCommand(top !== undefined ? { targetId: root } : { targetId: root, sessionId: frame.sessionId }, method, params);
            }
            switch (method) {
                case 'Browser.getVersion':
                    return { protocolVersion: '1.3', product: productOf(navigator.userAgent), userAgent: navigator.userAgent };
                case 'Target.getTargets':
                    return { targetInfos: await targets() };
                case 'Target.getTargetInfo': {
                    const info = (await targets()).find(t => t.targetId === params.targetId);
                    if (!info)
                        throw new CDPError(-32602, `No target with given id found: ${params.targetId}`);
                    return { targetInfo: info };
                }
                case 'Target.createTarget':
                    return { targetId: await createTarget(params) };
                case 'Target.closeTarget':
                    await chrome.tabs.remove(await tabOf(params.targetId));
                    return { success: true };
                case 'Target.activateTarget': {
                    const tab = await chrome.tabs.update(await tabOf(params.targetId), { active: true });
                    if (tab?.windowId !== undefined)
                        await chrome.windows.update(tab.windowId, { focused: true });
                    return {};
                }
                case 'Target.attachToTarget': {
                    const targetId = String(params.targetId ?? '');
                    if (!attached.has(targetId)) {
                        await chrome.debugger.attach({ targetId }, '1.3');
                        attached.add(targetId);
                    }
                    return { sessionId: TOP + targetId };
                }
                case 'Target.detachFromTarget': {
                    const session = String(params.sessionId ?? '');
                    if (session.startsWith(TOP)) {
                        const targetId = session.slice(TOP.length);
                        if (attached.has(targetId))
                            await chrome.debugger.detach({ targetId }).catch(() => { });
                        released(targetId, 'detached');
                        return {};
                    }
                    const root = roots.get(session);
                    if (!root)
                        throw new CDPError(-32001, `Session with given id not found: ${session}`);
                    return chrome.debugger.sendCommand({ targetId: root }, 'Target.detachFromTarget', { sessionId: session });
                }
                default:
                    throw new CDPError(-32601, `'${method}' is not available through the lrmcp extension; it needs the browser's remote debugging port`);
            }
        }
        socket.onopen = () => socket.send(JSON.stringify({ type: 'authenticate', ...auth }));
        socket.onerror = () => finish(new Error('CDP endpoint connection failed'));
        socket.onclose = () => finish(new Error('CDP endpoint connection closed'));
        socket.onmessage = event => {
            if (settled || typeof event.data !== 'string')
                return;
            let frame;
            try {
                frame = JSON.parse(event.data);
            }
            catch {
                finish(new Error('invalid CDP frame'));
                return;
            }
            if (!ready) {
                if (frame.type === 'error') {
                    finish(new Error(frame.error || 'CDP endpoint rejected'));
                    return;
                }
                if (frame.type === 'probe' && typeof frame.nonce === 'string') {
                    // lrmcp finds which profile directory this is by where the nonce lands on disk.
                    chrome.storage.local.set({ [PROBE_KEY]: frame.nonce }).then(() => emit({ type: 'probed' }), error => finish(error instanceof Error ? error : new Error(String(error))));
                    return;
                }
                if (frame.type !== 'ready') {
                    finish(new Error('invalid CDP endpoint handshake'));
                    return;
                }
                ready = true;
                void chrome.storage.local.remove(PROBE_KEY).catch(() => { });
                chrome.debugger.onEvent.addListener(onEvent);
                chrome.debugger.onDetach.addListener(onDetach);
                chrome.tabs.onRemoved.addListener(onRemoved);
                return;
            }
            const id = frame.id;
            if (typeof id !== 'number')
                return;
            handle(frame).then(result => emit({ id, result: result ?? {} }), error => emit({ id, error: { code: error instanceof CDPError ? error.code : -32000, message: error instanceof Error ? error.message : String(error) } }));
        };
    });
}
export function dataHTML(url) {
    const comma = url.indexOf(',');
    if (comma < 0)
        throw new CDPError(-32602, 'invalid data: URL');
    const meta = url.slice(5, comma).split(';').map(p => p.trim().toLowerCase());
    if (meta[0] !== 'text/html') {
        throw new CDPError(-32000, 'through the lrmcp extension a data: URL can only be text/html (browsers do not let extensions navigate to data: URLs)');
    }
    const body = url.slice(comma + 1);
    if (meta.includes('base64'))
        return new TextDecoder().decode(Uint8Array.from(atob(decodeURIComponent(body)), c => c.charCodeAt(0)));
    try {
        return decodeURIComponent(body);
    }
    catch {
        return body;
    }
}
function productOf(userAgent) {
    return userAgent.match(/Edg\/[\d.]+/)?.[0] ?? userAgent.match(/Chrome\/[\d.]+/)?.[0] ?? 'Chromium';
}
