import { packagedConfig } from './runtime_config.js';

// The owner's slim popup reads and updates unified external access grants
// through lrmcp's authenticated loopback bridge. No web page reaches this path.
export type Definition = {
  name: string;
  title?: string;
  description: string;
  scopes?: string[];
  origins?: string[];
  programs?: string[];
  annotations: { readOnlyHint: boolean; destructiveHint: boolean };
};
export type Grant = { Site: string; Use?: boolean; Provide?: boolean; Mode?: string; Capabilities?: Record<string, string>; Tools?: string[] };
export type AccessEntry = {
  kind: 'web' | 'remote' | 'client';
  id: string;
  label: string;
  channel?: string;
  auth_label?: string;
  detail?: string;
  enabled: boolean;
  configured: boolean;
  removable?: boolean;
  state: string;
  mode: 'workflows' | 'read_only' | 'full';
  workflows?: string[];
  expires_at?: number;
  ttl_remaining_seconds?: number;
  last_error?: string;
};
export type AccessSnapshot = {
  entries: AccessEntry[];
  available_workflows: Definition[];
  active_external: number;
};
export type AccessUpdate = {
  kind: 'web';
  id: string;
  enabled?: boolean;
  mode?: 'workflows' | 'read_only' | 'full';
  workflows?: string[];
  set_workflows?: boolean;
  ttl_seconds?: number;
};
export type RuntimeSummary = { attached_clients: number; desktop_owned: boolean; ui_available?: boolean };
export type View = {
  site: string;
  grants: Grant[];
  pageTools: Definition[];
  machine: Definition[];
  access?: AccessSnapshot;
  runtime?: RuntimeSummary;
};

type GrantAction =
  | { method: 'get'; origin: string }
  | { method: 'set_access'; origin: string; access: AccessUpdate }
  | { method: 'stop_desktop'; origin: string };

async function postGrant(payload: GrantAction): Promise<View> {
  const stored = await chrome.storage.local.get({ address: '', token: '' });
  const address = stored.address || packagedConfig.address || '127.0.0.1:9315';
  const token = stored.token || packagedConfig.token || '';
  if (!token) throw new Error('not configured');
  const response = await fetch(`http://${address}/v1/grants`, {
    method: 'POST', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const body = await response.json().catch(() => null);
  if (!response.ok) throw new Error(body?.error || `lrmcp ${response.status}`);
  return body as View;
}

export async function grants(origin: string): Promise<View> {
  return postGrant({ method: 'get', origin });
}

export async function setAccess(origin: string, access: AccessUpdate): Promise<View> {
  return postGrant({ method: 'set_access', origin, access });
}

export async function stopDesktop(origin: string): Promise<View> {
  return postGrant({ method: 'stop_desktop', origin });
}

export async function mintStudioURL(origin: string): Promise<string> {
  const stored = await chrome.storage.local.get({ address: '', token: '' });
  const address = stored.address || packagedConfig.address || '127.0.0.1:9315';
  const token = stored.token || packagedConfig.token || '';
  if (!token) throw new Error('not configured');
  const response = await fetch(`http://${address}/v1/grants`, {
    method: 'POST', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({ method: 'ui_bootstrap', origin }),
  });
  const body = await response.json().catch(() => null);
  if (!response.ok || !body?.url) throw new Error(body?.error || `lrmcp ${response.status}`);
  return body.url as string;
}

/** Whether a grant's site covers a page origin: the same origin, or a subdomain under the same scheme. */
export function covers(site: string, origin: string): boolean {
  try {
    const s = new URL(site), o = new URL(origin);
    if (s.protocol !== o.protocol) return false;
    if (s.port || o.port) return s.host === o.host;
    return o.hostname === s.hostname || o.hostname.endsWith(`.${s.hostname}`);
  } catch { return false; }
}

/** Whether the active page is currently authorized to call lrmcp. */
export function roles(view: View | null, origin: string): { uses: boolean; provides: boolean } {
  if (!view) return { uses: false, provides: false };
  const own = view.grants.find(grant => covers(grant.Site, origin));
  return { uses: Boolean(own?.Use), provides: Boolean(own?.Provide) };
}
