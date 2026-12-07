import { grants, mintStudioURL, setAccess, stopDesktop, type Definition, type View } from './grants.js';

// Current-site access, desktop emergency stop, and a shortcut to Studio.
type Messages = Record<string, { message: string }>;
let messages: Messages = {};
let language = 'en';

async function loadLanguage() {
  const saved = (await chrome.storage.local.get({ language: '' })).language as string;
  language = saved || (navigator.languages.some(l => l.toLowerCase().startsWith('zh')) ? 'zh_CN' : 'en');
  messages = await (await fetch(chrome.runtime.getURL(`_locales/${language}/messages.json`))).json();
  document.documentElement.lang = language === 'zh_CN' ? 'zh-CN' : 'en';
  for (const node of document.querySelectorAll<HTMLElement>('[data-i18n]')) node.textContent = t(node.dataset.i18n!);
  $('language').textContent = language === 'zh_CN' ? 'EN' : '中文';
}
const t = (key: string, ...subs: string[]) => (messages[key]?.message ?? '').replace(/\$[A-Z]+\$/g, () => subs.shift() ?? '') || key;
const $ = (id: string) => document.getElementById(id)!;
const status = $('status'), panel = $('panel');

$('language').addEventListener('click', async () => {
  await chrome.storage.local.set({ language: language === 'zh_CN' ? 'en' : 'zh_CN' });
  await loadLanguage(); paintConnection(); render();
});
$('settings').addEventListener('click', event => { event.preventDefault(); void chrome.runtime.openOptionsPage(); });
$('studio').addEventListener('click', async event => {
  event.preventDefault();
  try {
    const url = await mintStudioURL(origin);
    await chrome.tabs.create({ url });
  } catch (error) {
    status.textContent = t('failed', error instanceof Error ? error.message : String(error));
  }
});

function el<K extends keyof HTMLElementTagNameMap>(tag: K, props: Record<string, unknown> = {}, ...children: (Node | string)[]): HTMLElementTagNameMap[K] {
  const node: HTMLElementTagNameMap[K] = document.createElement(tag);
  Object.assign(node, props);
  node.append(...children);
  return node;
}

function row(text: string, title: string, checked: boolean, change: (on: boolean) => void) {
  const box = el('input', { type: 'checkbox', checked });
  box.addEventListener('change', () => change(box.checked));
  return el('label', { className: 'row', title }, box, el('span', {}, text));
}

function section(title: string, on: boolean, toggle: (on: boolean) => void, hint: string, body: HTMLElement | null, expired: boolean) {
  const master = el('input', { type: 'checkbox', checked: on, disabled: expired });
  master.addEventListener('change', () => toggle(master.checked));
  const head = el('label', {}, el('span', { className: on ? 'dot on' : 'dot' }), el('span', {}, title), master);
  const node = el('section', { className: 'uses' }, head);
  if (on || expired) {
    node.append(el('p', { className: 'hint' }, hint));
    if (body) node.append(body);
  }
  return node;
}

let view: View | null = null;
let origin = '';

async function mutate(run: () => Promise<View>, okKey: string) {
  for (const control of panel.querySelectorAll<HTMLInputElement | HTMLButtonElement>('input, button')) control.disabled = true;
  try {
    view = await run();
    status.textContent = t(okKey);
    void chrome.runtime.sendMessage({ type: 'grants-changed' }).catch(() => {});
  } catch (error) {
    status.textContent = t('failed', error instanceof Error ? error.message : String(error));
  }
  paintConnection();
  render();
}

function currentSiteSection(): HTMLElement {
  const site = view!.site;
  const entry = view!.site_access;
  const on = Boolean(entry?.enabled);
  const mode = entry?.mode ?? 'workflows';
  const expired = Boolean(entry?.expires_at && Date.now() >= entry.expires_at * 1000);
  const avail: Definition[] = mode === 'workflows' ? view!.pageTools.filter(item => !item.scopes?.includes('tab')) : [];
  const chosen = new Set(entry?.workflows ?? []);
  const wfRows = avail.map(d => row(d.title || d.name, `${d.name} — ${d.description}`, chosen.has(d.name), checked => {
    const next = new Set(chosen);
    if (checked) next.add(d.name); else next.delete(d.name);
    void mutate(() => setAccess(origin, { kind: 'web', id: site, set_workflows: true, workflows: [...next] }), 'saved');
  }));
  const hint = language === 'zh_CN'
    ? (expired ? '授权已过期，请在活动台调整有效期。'
      : mode === 'read_only' ? '当前模式为只读，可在活动台查看或修改。'
      : mode === 'full' ? '当前模式为完整权限，可在活动台查看或修改。'
      : '此网站可以调用已勾选的工作流。需要读取其他网页时，请在活动台绑定目标页。')
    : (expired ? 'This grant expired. Change its expiration in Studio.'
      : mode === 'read_only' ? 'This site has read-only access. Manage it in Studio.'
      : mode === 'full' ? 'This site has full access. Manage it in Studio.'
      : 'This site can run the selected workflows. Bind target pages in Studio.');
  return section(t('usesTitle'), on, checked => {
    void mutate(() => setAccess(origin, { kind: 'web', id: site, enabled: checked }), 'saved');
  }, hint, wfRows.length ? el('div', { className: 'group' }, el('h4', {}, language === 'zh_CN' ? '允许调用的工作流' : 'Allowed Workflows'), ...wfRows) : null, expired);
}

function paintConnection() {
  const connection = $('connection');
  if (view) {
    const n = view.runtime?.attached_clients ?? 0;
    connection.textContent = n > 0 ? t('connectedSessions', String(n)) : t('connected');
    connection.className = '';
    $('studio').hidden = !view.runtime?.ui_available;
  } else {
    connection.textContent = t('disconnected');
    connection.className = 'off';
    $('studio').hidden = true;
  }
  const host = origin.replace(/^https?:\/\//, ''), site = view?.site.replace(/^https?:\/\//, '') ?? host;
  $('site').replaceChildren(site || '—', ...(site && host !== site ? [el('small', {}, ` · ${host}`)] : []));
}

function render() {
  panel.replaceChildren();
  if (!view) return;
  if (view.runtime?.desktop_owned) {
    const stopBtn = el('button', { type: 'button', className: 'stop-desktop' }, t('stopDesktop'));
    stopBtn.addEventListener('click', () => { void mutate(() => stopDesktop(origin), 'desktopStopped'); });
    panel.append(stopBtn);
  }
  if (origin && view.site) panel.append(currentSiteSection());
  else panel.append(el('p', { className: 'empty' }, t('notAWebsite')));
}

async function main() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  try {
    const url = new URL(tab?.url ?? '');
    if (url.protocol === 'https:' || url.protocol === 'http:') origin = url.origin;
  } catch { /* not a web page */ }
  await loadLanguage();
  try { view = await grants(origin); } catch { view = null; }
  paintConnection();
  render();
}

void main();
