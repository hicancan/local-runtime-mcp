import { packagedConfig } from './runtime_config.js';
async function postGrant(payload) {
    const stored = await chrome.storage.local.get({ address: '', token: '' });
    const address = stored.address || packagedConfig.address || '127.0.0.1:9315';
    const token = stored.token || packagedConfig.token || '';
    if (!token)
        throw new Error('not configured');
    const response = await fetch(`http://${address}/v1/grants`, {
        method: 'POST', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
    });
    const body = await response.json().catch(() => null);
    if (!response.ok)
        throw new Error(body?.error || `lrmcp ${response.status}`);
    return body;
}
export async function grants(origin) {
    return postGrant({ method: 'get', origin });
}
export async function setAccess(origin, access) {
    return postGrant({ method: 'set_access', origin, access });
}
export async function stopDesktop(origin) {
    return postGrant({ method: 'stop_desktop', origin });
}
export async function mintStudioURL(origin) {
    const stored = await chrome.storage.local.get({ address: '', token: '' });
    const address = stored.address || packagedConfig.address || '127.0.0.1:9315';
    const token = stored.token || packagedConfig.token || '';
    if (!token)
        throw new Error('not configured');
    const response = await fetch(`http://${address}/v1/grants`, {
        method: 'POST', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
        body: JSON.stringify({ method: 'ui_bootstrap', origin }),
    });
    const body = await response.json().catch(() => null);
    if (!response.ok || !body?.url)
        throw new Error(body?.error || `lrmcp ${response.status}`);
    return body.url;
}
/** Whether a grant's site covers a page origin: the same origin, or a subdomain under the same scheme. */
export function covers(site, origin) {
    try {
        const s = new URL(site), o = new URL(origin);
        if (s.protocol !== o.protocol)
            return false;
        if (s.port || o.port)
            return s.host === o.host;
        return o.hostname === s.hostname || o.hostname.endsWith(`.${s.hostname}`);
    }
    catch {
        return false;
    }
}
/** Whether the active page is currently authorized to call lrmcp. */
export function roles(view, origin) {
    if (!view)
        return { uses: false, provides: false };
    const own = view.grants.find(grant => covers(grant.site, origin));
    const fresh = !own?.expires_at || Date.now() < own.expires_at * 1000;
    return { uses: Boolean(own?.use && fresh), provides: Boolean(own?.provide) };
}
