import * as FileSystem from 'expo-file-system';
import * as SecureStore from 'expo-secure-store';
import { MMKV } from 'react-native-mmkv';

const MMKV_KEY_STORE = 'pushly_mmkv_enc_key';

export interface OutboxItem {
  localId: string;
  userId: string;
  orgId: string;
  contactId: string;
  kind: 'text' | 'media' | 'template';
  content?: string;
  localFileUri?: string;
  mimeType?: string;
  filename?: string;
  mediaId?: string;
  templatePayload?: Record<string, unknown>;
  status: 'failed' | 'sending';
  terminalError?: string;
  isWindowExpired?: boolean;
  createdAt: string;
}

export interface OutboxStore {
  getString(key: string): string | undefined;
  set(key: string, value: string): void;
  delete(key: string): void;
}

let cachedStorage: OutboxStore | null = null;

async function getEncryptedStorage(): Promise<OutboxStore> {
  if (cachedStorage) return cachedStorage;
  let encKey = await SecureStore.getItemAsync(MMKV_KEY_STORE);
  if (!encKey) {
    encKey = `${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`;
    await SecureStore.setItemAsync(MMKV_KEY_STORE, encKey);
  }
  cachedStorage = new MMKV({ id: 'pushly-outbox', encryptionKey: encKey });
  return cachedStorage;
}

export function outboxStorageKey(userId: string, orgId: string): string {
  return `outbox:${userId}:${orgId}`;
}

export async function persistMediaForRetry(sourceUri: string, filename: string): Promise<string> {
  const dir = `${FileSystem.documentDirectory}outbox-media/`;
  await FileSystem.makeDirectoryAsync(dir, { intermediates: true });
  const dest = `${dir}${Date.now()}-${filename.replace(/[^a-zA-Z0-9._-]/g, '_')}`;
  await FileSystem.copyAsync({ from: sourceUri, to: dest });
  return dest;
}

export async function cleanupMediaFile(uri?: string): Promise<void> {
  if (!uri) return;
  try {
    await FileSystem.deleteAsync(uri, { idempotent: true });
  } catch {
    // Ignore cleanup errors
  }
}

export class OutboxService {
  private getStore: () => Promise<OutboxStore>;

  constructor(storeOverride?: OutboxStore) {
    this.getStore = storeOverride ? async () => storeOverride : getEncryptedStorage;
  }

  async list(userId: string, orgId: string): Promise<OutboxItem[]> {
    const store = await this.getStore();
    const raw = store.getString(outboxStorageKey(userId, orgId));
    if (!raw) return [];
    try {
      return JSON.parse(raw) as OutboxItem[];
    } catch {
      return [];
    }
  }

  async upsert(item: OutboxItem): Promise<void> {
    const store = await this.getStore();
    const items = await this.list(item.userId, item.orgId);
    const idx = items.findIndex((i) => i.localId === item.localId);
    if (idx >= 0) {
      items[idx] = item;
    } else {
      items.push(item);
    }
    store.set(outboxStorageKey(item.userId, item.orgId), JSON.stringify(items));
  }

  async remove(userId: string, orgId: string, localId: string): Promise<void> {
    const store = await this.getStore();
    const items = await this.list(userId, orgId);
    const target = items.find((i) => i.localId === localId);
    if (target?.localFileUri) {
      await cleanupMediaFile(target.localFileUri);
    }
    const next = items.filter((i) => i.localId !== localId);
    store.set(outboxStorageKey(userId, orgId), JSON.stringify(next));
  }

  async purgeOrg(userId: string, orgId: string): Promise<void> {
    const store = await this.getStore();
    const items = await this.list(userId, orgId);
    for (const item of items) {
      await cleanupMediaFile(item.localFileUri);
    }
    store.delete(outboxStorageKey(userId, orgId));
  }
}

export const outboxService = new OutboxService();
