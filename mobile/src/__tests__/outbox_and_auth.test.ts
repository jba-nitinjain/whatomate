jest.mock('react-native', () => ({ Platform: { OS: 'android' } }));
jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(),
  setItemAsync: jest.fn(),
  deleteItemAsync: jest.fn(),
}));
jest.mock('expo-file-system', () => ({
  documentDirectory: 'file:///docs/',
  makeDirectoryAsync: jest.fn(),
  copyAsync: jest.fn(),
  deleteAsync: jest.fn(),
}));
jest.mock('react-native-mmkv', () => ({
  MMKV: jest.fn(),
}));

import { ApiClient, isTokenExpiringSoon, TokenStorage } from '../api/client';
import { OutboxService, OutboxStore } from '../services/outbox';

function makeMemoryStore(): OutboxStore {
  const map = new Map<string, string>();
  return {
    getString: (k) => map.get(k),
    set: (k, v) => {
      map.set(k, v);
    },
    delete: (k) => {
      map.delete(k);
    },
  };
}

function fakeJwt(expOffsetSeconds: number): string {
  const header = Buffer.from(JSON.stringify({ alg: 'HS256', typ: 'JWT' })).toString('base64url');
  const payload = Buffer.from(
    JSON.stringify({ exp: Math.floor(Date.now() / 1000) + expOffsetSeconds })
  ).toString('base64url');
  return `${header}.${payload}.sig`;
}

describe('OutboxService', () => {
  it('isolates items by (userId, orgId) and purges org on logout', async () => {
    const outbox = new OutboxService(makeMemoryStore());
    await outbox.upsert({
      localId: '1',
      userId: 'u1',
      orgId: 'o1',
      contactId: 'c1',
      kind: 'text',
      content: 'hi org1',
      status: 'failed',
      createdAt: '2026-12-12T00:00:00Z',
    });
    await outbox.upsert({
      localId: '2',
      userId: 'u1',
      orgId: 'o2',
      contactId: 'c2',
      kind: 'text',
      content: 'hi org2',
      status: 'failed',
      createdAt: '2026-12-12T00:00:00Z',
    });

    expect(await outbox.list('u1', 'o1')).toHaveLength(1);
    expect(await outbox.list('u1', 'o2')).toHaveLength(1);

    await outbox.purgeOrg('u1', 'o1');
    expect(await outbox.list('u1', 'o1')).toHaveLength(0);
    expect(await outbox.list('u1', 'o2')).toHaveLength(1);
  });
});

describe('ApiClient', () => {
  it('detects expiring JWTs', () => {
    expect(isTokenExpiringSoon(fakeJwt(10), 30)).toBe(true);
    expect(isTokenExpiringSoon(fakeJwt(120), 30)).toBe(false);
  });

  it('deduplicates concurrent refreshAccessToken calls (single-flight mutex)', async () => {
    let access = 'old-access';
    let refresh = 'old-refresh';
    const storage: TokenStorage = {
      getAccessToken: async () => access,
      setAccessToken: async (t) => {
        access = t;
      },
      getRefreshToken: async () => refresh,
      setRefreshToken: async (t) => {
        refresh = t;
      },
      clearTokens: async () => {
        access = '';
        refresh = '';
      },
    };

    const fetchMock = jest.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        data: { access_token: 'new-access', refresh_token: 'new-refresh' },
      }),
    });
    global.fetch = fetchMock as unknown as typeof fetch;

    const client = new ApiClient(storage);
    const [t1, t2, t3] = await Promise.all([
      client.refreshAccessToken(),
      client.refreshAccessToken(),
      client.refreshAccessToken(),
    ]);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(t1).toBe('new-access');
    expect(t2).toBe('new-access');
    expect(t3).toBe('new-access');
    expect(refresh).toBe('new-refresh');
  });
});
