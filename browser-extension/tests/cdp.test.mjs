import assert from 'node:assert/strict';
import { test } from 'node:test';
import { dataHTML, serveCDP } from '../../internal/browser/extension/cdp.js';

const auth = { token: 'secret', instance_id: 'inst', boot_id: 'boot' };
const flush = () => new Promise(resolve => setTimeout(resolve, 0));

function event() {
  const listeners = new Set();
  return { listeners, addListener: f => listeners.add(f), removeListener: f => listeners.delete(f), fire: (...args) => { for (const f of listeners) f(...args); } };
}

function fixture(t) {
  const saved = { socket: globalThis.WebSocket, chrome: globalThis.chrome };
  class Socket {
    static OPEN = 1; static instances = [];
    readyState = 1; sent = []; closed = false;
    constructor(url) { this.url = url; Socket.instances.push(this); }
    send(value) { this.sent.push(JSON.parse(value)); }
    close() { this.closed = true; }
    message(value) { this.onmessage?.({ data: JSON.stringify(value) }); }
    reply(id) { return this.sent.find(m => m.id === id); }
  }
  const storage = {}, attached = new Set(), commands = [];
  const debuggerTargets = [
    { id: 'A', tabId: 1, type: 'page', title: 'Mine', url: 'https://a.test' },
    { id: 'OTHER', tabId: 99, type: 'page', title: 'Other profile', url: 'https://b.test' },
    { id: 'W', type: 'worker', title: 'worker', url: 'https://a.test/w.js' },
  ];
  const chrome = {
    storage: { local: { set: async v => Object.assign(storage, v), remove: async k => { delete storage[k]; } } },
    tabs: { query: async () => [{ id: 1 }], onRemoved: event(), remove: async () => {}, create: async () => ({ id: 2 }), update: async () => ({}) },
    windows: { create: async () => ({ tabs: [{ id: 3 }] }), update: async () => ({}) },
    debugger: {
      onEvent: event(), onDetach: event(),
      getTargets: async () => debuggerTargets,
      attach: async ({ targetId }) => { if (attached.has(targetId)) throw new Error('Another debugger is already attached'); attached.add(targetId); },
      detach: async ({ targetId }) => { attached.delete(targetId); },
      sendCommand: async (target, method, params) => { commands.push({ target, method, params }); return { ok: method }; },
    },
  };
  globalThis.WebSocket = Socket; globalThis.chrome = chrome;
  t.after(() => { globalThis.WebSocket = saved.socket; globalThis.chrome = saved.chrome; });
  return { Socket, storage, attached, commands, chrome, debuggerTargets };
}

async function ready(f, abort) {
  const pending = serveCDP('127.0.0.1:9315', auth, abort.signal);
  const socket = f.Socket.instances.at(-1);
  assert.equal(socket.url, 'ws://127.0.0.1:9315/v1/cdp');
  socket.onopen();
  assert.deepEqual(socket.sent.shift(), { type: 'authenticate', ...auth });
  socket.message({ type: 'probe', nonce: 'N0NCE' });
  await flush();
  assert.equal(f.storage.lrmcpProfileProbe, 'N0NCE');
  assert.deepEqual(socket.sent.shift(), { type: 'probed' });
  socket.message({ type: 'ready', profile: 'edge/Default' });
  await flush();
  assert.equal(f.storage.lrmcpProfileProbe, undefined);
  return { socket, pending };
}

test('the profile proves itself, then lists only its own tabs', async t => {
  const f = fixture(t), abort = new AbortController();
  const { socket, pending } = await ready(f, abort);
  socket.message({ id: 1, method: 'Target.getTargets' });
  await flush(); await flush();
  assert.deepEqual(socket.reply(1).result.targetInfos.map(i => i.targetId), ['A']);
  assert.equal(socket.reply(1).result.targetInfos[0].browserContextId, 'inst');
  socket.message({ id: 2, method: 'Browser.getVersion' });
  socket.message({ id: 3, method: 'SystemInfo.getInfo' });
  await flush();
  assert.match(socket.reply(2).result.userAgent, /./);
  assert.equal(socket.reply(3).error.code, -32601);
  assert.match(socket.reply(3).error.message, /remote debugging port/);
  abort.abort(); await pending;
  assert.equal(socket.closed, true);
});

test('sessions route to chrome.debugger and detaching is reported', async t => {
  const f = fixture(t), abort = new AbortController();
  const { socket, pending } = await ready(f, abort);
  socket.message({ id: 1, method: 'Target.attachToTarget', params: { targetId: 'A', flatten: true } });
  await flush();
  assert.deepEqual(socket.reply(1).result, { sessionId: 'T.A' });
  socket.message({ id: 2, method: 'Target.attachToTarget', params: { targetId: 'A', flatten: true } });
  await flush();
  assert.deepEqual(socket.reply(2).result, { sessionId: 'T.A' }, 'attaching twice reuses the session');

  socket.message({ id: 3, sessionId: 'T.A', method: 'Runtime.evaluate', params: { expression: '1' } });
  await flush();
  assert.deepEqual(f.commands.at(-1), { target: { targetId: 'A' }, method: 'Runtime.evaluate', params: { expression: '1' } });
  assert.deepEqual(socket.reply(3).result, { ok: 'Runtime.evaluate' });

  // A frame attaches as a child session; its commands go through the root target.
  f.chrome.debugger.onEvent.fire({ targetId: 'A' }, 'Target.attachedToTarget', { sessionId: 'CHILD', targetInfo: { type: 'iframe' } });
  f.chrome.debugger.onEvent.fire({ targetId: 'A', sessionId: 'CHILD' }, 'Page.frameNavigated', { frame: {} });
  assert.equal(socket.sent.at(-2).sessionId, 'T.A');
  assert.equal(socket.sent.at(-1).sessionId, 'CHILD');
  socket.message({ id: 4, sessionId: 'CHILD', method: 'DOM.enable' });
  await flush();
  assert.deepEqual(f.commands.at(-1).target, { targetId: 'A', sessionId: 'CHILD' });

  socket.message({ id: 5, sessionId: 'NOPE', method: 'DOM.enable' });
  await flush();
  assert.equal(socket.reply(5).error.code, -32001);

  socket.message({ id: 6, method: 'Target.detachFromTarget', params: { sessionId: 'T.A' } });
  await flush(); await flush();
  assert.equal(f.attached.has('A'), false);
  assert.ok(socket.sent.some(m => m.method === 'Target.detachedFromTarget' && m.params.sessionId === 'T.A'));
  assert.deepEqual(socket.reply(6).result, {});

  // The user cancelling the debugging bar detaches too, and is reported.
  socket.message({ id: 7, method: 'Target.attachToTarget', params: { targetId: 'A' } });
  await flush();
  f.attached.delete('A');
  f.chrome.debugger.onDetach.fire({ targetId: 'A' }, 'canceled_by_user');
  assert.deepEqual(socket.sent.at(-1).params, { sessionId: 'T.A', targetId: 'A', reason: 'canceled_by_user' });
  abort.abort(); await pending;
});

test('ending the endpoint detaches every tab and drops its listeners', async t => {
  const f = fixture(t), abort = new AbortController();
  const { socket, pending } = await ready(f, abort);
  socket.message({ id: 1, method: 'Target.attachToTarget', params: { targetId: 'A' } });
  await flush();
  assert.equal(f.attached.has('A'), true);
  socket.onclose();
  await assert.rejects(pending, /closed/);
  await flush();
  assert.equal(f.attached.size, 0);
  assert.equal(f.chrome.debugger.onEvent.listeners.size, 0);
  assert.equal(f.chrome.tabs.onRemoved.listeners.size, 0);
});

test('a new tab opens in the background unless asked to be active', async t => {
  const f = fixture(t), abort = new AbortController();
  let created;
  f.chrome.tabs.create = async opts => { created = opts; f.debuggerTargets.push({ id: 'NEW', tabId: 2, type: 'page', title: '', url: opts.url }); return { id: 2 }; };
  const { socket, pending } = await ready(f, abort);
  socket.message({ id: 1, method: 'Target.createTarget', params: { url: 'about:blank', background: true } });
  await flush(); await flush(); await flush();
  assert.deepEqual(created, { url: 'about:blank', active: false });
  assert.deepEqual(socket.reply(1).result, { targetId: 'NEW' });
  abort.abort(); await pending;
});

test('an HTML data: URL becomes the blank page\'s document and loads', async t => {
  const f = fixture(t), abort = new AbortController();
  f.chrome.debugger.sendCommand = async (target, method, params) => {
    f.commands.push({ target, method, params });
    return method === 'Page.getFrameTree' ? { frameTree: { frame: { id: 'F' } } } : {};
  };
  const { socket, pending } = await ready(f, abort);
  socket.message({ id: 1, method: 'Target.attachToTarget', params: { targetId: 'A' } });
  await flush();
  socket.message({ id: 2, sessionId: 'T.A', method: 'Page.navigate', params: { url: 'data:text/html;charset=utf-8,%3Ctitle%3E%E4%BD%A0%E5%A5%BD%3C%2Ftitle%3E' } });
  await flush(); await flush();
  assert.deepEqual(f.commands.at(-1), { target: { targetId: 'A' }, method: 'Page.setDocumentContent', params: { frameId: 'F', html: '<title>你好</title>' } });
  assert.equal(socket.sent.at(-2).method, 'Page.loadEventFired');
  assert.equal(socket.sent.at(-2).sessionId, 'T.A');
  assert.deepEqual(socket.reply(2).result, { frameId: 'F', loaderId: '' });
  socket.message({ id: 3, sessionId: 'T.A', method: 'Page.navigate', params: { url: 'data:image/png;base64,AAAA' } });
  await flush();
  assert.match(socket.reply(3).error.message, /text\/html/);
  abort.abort(); await pending;
});

test('data: URL bodies decode as text or base64', () => {
  assert.equal(dataHTML('data:text/html,<b>hi</b>'), '<b>hi</b>');
  assert.equal(dataHTML('data:text/html;base64,' + Buffer.from('<i>好</i>').toString('base64')), '<i>好</i>');
  assert.equal(dataHTML('data:text/html,100%'), '100%');
});
