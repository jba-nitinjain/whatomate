import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

export const BASE_URL = 'https://whatomate.bu-so.com';
export const APP_VERSION = '1.0.0';

const ACCESS_TOKEN_KEY = 'pushly_access_token';
const REFRESH_TOKEN_KEY = 'pushly_refresh_token';

export class ApiError extends Error {
  status: number;
  data: unknown;

  constructor(status: number, message: string, data?: unknown) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

export interface TokenStorage {
  getAccessToken(): Promise<string | null>;
  setAccessToken(token: string): Promise<void>;
  getRefreshToken(): Promise<string | null>;
  setRefreshToken(token: string): Promise<void>;
  clearTokens(): Promise<void>;
}

export const defaultTokenStorage: TokenStorage = {
  getAccessToken: () => SecureStore.getItemAsync(ACCESS_TOKEN_KEY),
  setAccessToken: (token: string) => SecureStore.setItemAsync(ACCESS_TOKEN_KEY, token),
  getRefreshToken: () => SecureStore.getItemAsync(REFRESH_TOKEN_KEY),
  setRefreshToken: (token: string) => SecureStore.setItemAsync(REFRESH_TOKEN_KEY, token),
  clearTokens: async () => {
    await SecureStore.deleteItemAsync(ACCESS_TOKEN_KEY);
    await SecureStore.deleteItemAsync(REFRESH_TOKEN_KEY);
  },
};

export function decodeJwtExp(token: string): number | null {
  try {
    const parts = token.split('.');
    if (parts.length !== 3) return null;
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
    const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4);
    const decoded =
      typeof atob === 'function'
        ? atob(padded)
        : Buffer.from(padded, 'base64').toString('utf8');
    const payload = JSON.parse(decoded) as { exp?: number };
    return typeof payload.exp === 'number' ? payload.exp : null;
  } catch {
    return null;
  }
}

export function isTokenExpiringSoon(token: string, bufferSeconds = 30): boolean {
  const exp = decodeJwtExp(token);
  if (!exp) return true;
  return Date.now() / 1000 >= exp - bufferSeconds;
}

export class ApiClient {
  private storage: TokenStorage;
  private refreshPromise: Promise<string | null> | null = null;
  private onAuthFailure?: () => void;

  constructor(storage: TokenStorage = defaultTokenStorage, onAuthFailure?: () => void) {
    this.storage = storage;
    this.onAuthFailure = onAuthFailure;
  }

  private defaultHeaders(token?: string | null, isMultipart = false): Record<string, string> {
    const headers: Record<string, string> = {
      'X-Whatomate-Client': 'pushly-mobile',
      'X-Client-Platform': Platform.OS,
      'X-App-Version': APP_VERSION,
    };
    if (!isMultipart) {
      headers['Content-Type'] = 'application/json';
    }
    if (token) {
      headers['Authorization'] = `Bearer ${token}`;
    }
    return headers;
  }

  /**
   * Single-flight JWT refresh mutex: concurrent 401s and WS reconnects
   * share one in-flight /api/auth/refresh request.
   */
  async refreshAccessToken(): Promise<string | null> {
    if (this.refreshPromise) {
      return this.refreshPromise;
    }

    this.refreshPromise = (async () => {
      try {
        const refreshToken = await this.storage.getRefreshToken();
        if (!refreshToken) {
          this.onAuthFailure?.();
          return null;
        }

        const res = await fetch(`${BASE_URL}/api/auth/refresh`, {
          method: 'POST',
          headers: this.defaultHeaders(null),
          body: JSON.stringify({ refresh_token: refreshToken }),
        });

        if (!res.ok) {
          await this.storage.clearTokens();
          this.onAuthFailure?.();
          return null;
        }

        const json = (await res.json()) as {
          data?: { access_token?: string; refresh_token?: string };
        };
        const nextAccess = json.data?.access_token;
        const nextRefresh = json.data?.refresh_token;
        if (!nextAccess) {
          await this.storage.clearTokens();
          this.onAuthFailure?.();
          return null;
        }

        await this.storage.setAccessToken(nextAccess);
        if (nextRefresh) {
          await this.storage.setRefreshToken(nextRefresh);
        }
        return nextAccess;
      } finally {
        this.refreshPromise = null;
      }
    })();

    return this.refreshPromise;
  }

  async ensureFreshToken(): Promise<string | null> {
    const token = await this.storage.getAccessToken();
    if (!token) return null;
    if (isTokenExpiringSoon(token)) {
      return this.refreshAccessToken();
    }
    return token;
  }

  async request<T>(path: string, init: RequestInit = {}, retryOn401 = true): Promise<T> {
    const token = await this.storage.getAccessToken();
    const isMultipart = typeof FormData !== 'undefined' && init.body instanceof FormData;
    const headers = {
      ...this.defaultHeaders(token, isMultipart),
      ...(init.headers as Record<string, string> | undefined),
    };

    const res = await fetch(`${BASE_URL}${path}`, { ...init, headers });

    if (res.status === 401 && retryOn401) {
      const nextToken = await this.refreshAccessToken();
      if (nextToken) {
        return this.request<T>(path, init, false);
      }
    }

    const text = await res.text();
    const parsed = text ? (JSON.parse(text) as { data?: T; error?: string; message?: string }) : {};

    if (!res.ok) {
      throw new ApiError(
        res.status,
        parsed.message || parsed.error || `HTTP ${res.status}`,
        parsed.data ?? parsed
      );
    }

    return (parsed.data !== undefined ? parsed.data : parsed) as T;
  }

  async login(email: string, password: string) {
    const res = await this.request<{
      access_token: string;
      refresh_token: string;
      user: unknown;
    }>(
      '/api/auth/login',
      {
        method: 'POST',
        body: JSON.stringify({ email, password }),
      },
      false
    );
    await this.storage.setAccessToken(res.access_token);
    await this.storage.setRefreshToken(res.refresh_token);
    return res;
  }

  async logout() {
    try {
      await this.request('/api/auth/logout', { method: 'POST' }, false);
    } catch {
      // Ignore network errors on logout
    }
    await this.storage.clearTokens();
  }

  async connectWebSocket(
    onMessage: (event: { type: string; payload: unknown }) => void,
    onOpen?: () => void,
    onClose?: () => void
  ): Promise<() => void> {
    let closedByCaller = false;
    let attempt = 0;
    let socket: WebSocket | null = null;
    let timer: ReturnType<typeof setTimeout> | null = null;

    const connect = async () => {
      if (closedByCaller) return;
      const accessToken = await this.ensureFreshToken();
      if (!accessToken) return;

      let wsToken = accessToken;
      try {
        const res = await this.request<{ token: string }>('/api/auth/ws-token');
        if (res.token) wsToken = res.token;
      } catch {
        // Fallback to accessToken if ws-token endpoint fails
      }

      const wsUrl =
        BASE_URL.replace(/^http/, 'ws') +
        `/ws?platform=${encodeURIComponent(Platform.OS)}&v=${encodeURIComponent(APP_VERSION)}`;

      socket = new WebSocket(wsUrl);
      socket.onopen = () => {
        attempt = 0;
        socket?.send(JSON.stringify({ type: 'auth', payload: { token: wsToken } }));
        onOpen?.();
      };
      socket.onmessage = (evt) => {
        try {
          onMessage(JSON.parse(String(evt.data)));
        } catch {
          // Ignore malformed frames
        }
      };
      socket.onclose = () => {
        onClose?.();
        if (closedByCaller) return;
        const baseDelay = Math.min(30000, 1000 * Math.pow(2, attempt));
        const jitter = Math.random() * 500;
        attempt += 1;
        timer = setTimeout(connect, baseDelay + jitter);
      };
    };

    void connect();

    return () => {
      closedByCaller = true;
      if (timer) clearTimeout(timer);
      socket?.close();
    };
  }
}

export const apiClient = new ApiClient();
