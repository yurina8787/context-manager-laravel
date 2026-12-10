export class ApiError extends Error {
    readonly status: number;
    readonly fieldErrors: Record<string, string>;

    constructor(status: number, message: string, fieldErrors: Record<string, string> = {}) {
        super(message);
        this.name = 'ApiError';
        this.status = status;
        this.fieldErrors = fieldErrors;
    }
}

function readCsrfToken(): string {
    if (typeof document === 'undefined') {
        return '';
    }
    const prefix = 'XSRF-TOKEN=';
    for (const part of document.cookie.split(';')) {
        const trimmed = part.trim();
        if (trimmed.startsWith(prefix)) {
            try {
                return decodeURIComponent(trimmed.slice(prefix.length));
            } catch {
                return trimmed.slice(prefix.length);
            }
        }
    }
    return '';
}

export async function apiJson<T>(
    url: string,
    options: { method?: string; body?: unknown; signal?: AbortSignal } = {},
): Promise<T> {
    const method = options.method ?? 'GET';
    const headers: Record<string, string> = {
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
    };
    const token = readCsrfToken();
    if (token) {
        headers['X-XSRF-TOKEN'] = token;
    }
    let payload: string | undefined;
    if (options.body !== undefined) {
        headers['Content-Type'] = 'application/json';
        payload = JSON.stringify(options.body);
    }

    const res = await fetch(url, {
        method,
        headers,
        body: payload,
        credentials: 'same-origin',
        signal: options.signal,
    });

    if (res.status === 204) {
        return undefined as T;
    }

    const raw = await res.text();
    let parsed: Record<string, unknown> = {};
    if (raw) {
        try {
            parsed = JSON.parse(raw) as Record<string, unknown>;
        } catch {
            parsed = { message: raw };
        }
    }

    if (!res.ok) {
        const fieldErrors: Record<string, string> = {};
        if (parsed.errors && typeof parsed.errors === 'object') {
            for (const [k, v] of Object.entries(parsed.errors as Record<string, unknown>)) {
                if (Array.isArray(v) && typeof v[0] === 'string') {
                    fieldErrors[k] = v[0];
                } else if (typeof v === 'string') {
                    fieldErrors[k] = v;
                }
            }
        }
        const firstField = Object.values(fieldErrors)[0];
        let fallback = `リクエストに失敗しました (HTTP ${res.status})`;
        if (res.status === 419 || (res.status === 403 && res.headers.get('x-csrf-error'))) {
            fallback = 'セッションまたは CSRF トークンの有効期限が切れました。画面を再読込してください。';
        } else if (res.status === 401) {
            fallback = 'セッションが切れています。再ログインしてください。';
        }
        const msg = (typeof parsed.message === 'string' && parsed.message) || firstField || fallback;
        throw new ApiError(res.status, msg, fieldErrors);
    }

    return parsed as T;
}
