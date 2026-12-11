export interface ApiError {
  code: string;
  message: string;
}

const TOKEN_KEY = 'paysplit_access_token';

export function getStoredToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function setStoredToken(token: string | null) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  } else {
    localStorage.removeItem(TOKEN_KEY);
  }
}

export async function apiFetch<T>(path: string, options: RequestInit = {}): Promise<T> {
  const token = getStoredToken();
  const headers = new Headers(options.headers || {});
  if (!headers.has('Content-Type') && !(options.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json');
  }
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const res = await fetch(path, { ...options, headers });
  if (!res.ok) {
    let errBody: ApiError = { code: 'REQUEST_FAILED', message: `HTTP ${res.status}` };
    try {
      const parsed = await res.json();
      if (parsed?.error) errBody = parsed.error;
    } catch {
      // ignore JSON parse error
    }
    throw errBody;
  }

  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

export function formatNaira(kobo: number): string {
  const naira = kobo / 100;
  return new Intl.NumberFormat('en-NG', {
    style: 'currency',
    currency: 'NGN',
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
  }).format(naira);
}