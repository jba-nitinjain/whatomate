import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  AppState,
  FlatList,
  Pressable,
  RefreshControl,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { apiClient, ApiError } from '../api/client';
import { outboxService } from '../services/outbox';
import { Contact, SyncCursor, SyncResponse, User } from '../types';

interface InboxScreenProps {
  user: User;
  onUserChange: (user: User) => void;
  onOpenChat: (contact: Contact, onEvict: (id: string) => void) => void;
  onLogout: () => void;
}

export function InboxScreen({ user, onUserChange, onOpenChat, onLogout }: InboxScreenProps) {
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const cursorRef = useRef<SyncCursor | null>(null);

  const loadInbox = useCallback(async () => {
    try {
      const res = await apiClient.request<{ contacts?: Contact[] } | Contact[]>(
        '/api/contacts?page=1&limit=50'
      );
      const list = Array.isArray(res) ? res : res.contacts ?? [];
      setContacts(list);
      const maxUpdated = list.reduce<string | null>((max, c) => {
        const ts = c.updated_at || c.last_message_at;
        if (!ts) return max;
        return !max || ts > max ? ts : max;
      }, null);
      if (maxUpdated) {
        cursorRef.current = {
          updated_at: maxUpdated,
          id: '00000000-0000-0000-0000-000000000000',
        };
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onLogout();
      }
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [onLogout]);

  const runDeltaSync = useCallback(async () => {
    if (!cursorRef.current) {
      await loadInbox();
      return;
    }

    let pages = 0;
    let cursor: SyncCursor | null = cursorRef.current;
    let hasMore = true;

    try {
      while (hasMore && pages < 5 && cursor) {
        const params: string = `updated_since=${encodeURIComponent(cursor.updated_at)}&last_message_id=${encodeURIComponent(cursor.id)}&limit=100`;
        const sync: SyncResponse = await apiClient.request<SyncResponse>(`/api/messages/sync?${params}`);
        pages += 1;
        hasMore = sync.has_more;
        if (sync.next_cursor) {
          cursor = sync.next_cursor;
          cursorRef.current = sync.next_cursor;
        }
      }
      if (hasMore) {
        await loadInbox();
      } else {
        await loadInbox();
      }
    } catch {
      await loadInbox();
    }
  }, [loadInbox]);

  useEffect(() => {
    void loadInbox();
  }, [loadInbox]);

  useEffect(() => {
    let closeWs: (() => void) | undefined;
    void apiClient
      .connectWebSocket(() => {
        void loadInbox();
      })
      .then((close) => {
        closeWs = close;
      });

    const sub = AppState.addEventListener('change', (state) => {
      if (state === 'active') {
        void runDeltaSync();
      }
    });

    return () => {
      closeWs?.();
      sub.remove();
    };
  }, [loadInbox, runDeltaSync]);

  const handleSwitchOrg = async () => {
    const orgs = user.organizations ?? [];
    if (orgs.length <= 1) {
      Alert.alert('Organizations', 'Only one organization available.');
      return;
    }
    const nextOrg = orgs.find((o) => o.id !== user.organization_id);
    if (!nextOrg) return;

    try {
      const res = await apiClient.request<{ user: User }>('/api/auth/switch-org', {
        method: 'POST',
        body: JSON.stringify({ organization_id: nextOrg.id }),
      });
      cursorRef.current = null;
      setContacts([]);
      onUserChange(res.user);
      await loadInbox();
    } catch (err) {
      Alert.alert('Switch failed', err instanceof Error ? err.message : 'Unable to switch org');
    }
  };

  const handleLogoutPress = async () => {
    await outboxService.purgeOrg(user.id, user.organization_id);
    await apiClient.logout();
    onLogout();
  };

  const evictContact = (contactId: string) => {
    setContacts((prev) => prev.filter((c) => c.id !== contactId));
  };

  return (
    <View style={styles.container}>
      <View style={styles.header}>
        <Text style={styles.headerTitle}>Inbox</Text>
        <View style={styles.headerActions}>
          <Pressable onPress={handleSwitchOrg} style={styles.headerBtn}>
            <Text style={styles.headerBtnText}>Switch Org</Text>
          </Pressable>
          <Pressable onPress={handleLogoutPress} style={styles.headerBtn}>
            <Text style={styles.headerBtnText}>Logout</Text>
          </Pressable>
        </View>
      </View>

      {loading ? (
        <ActivityIndicator style={styles.loader} />
      ) : (
        <FlatList
          data={contacts}
          keyExtractor={(item) => item.id}
          refreshControl={
            <RefreshControl
              refreshing={refreshing}
              onRefresh={() => {
                setRefreshing(true);
                void runDeltaSync();
              }}
            />
          }
          renderItem={({ item }) => (
            <Pressable style={styles.row} onPress={() => onOpenChat(item, evictContact)}>
              <View style={styles.rowTop}>
                <Text style={styles.name}>{item.profile_name || item.phone_number}</Text>
                {item.unread_count > 0 && (
                  <View style={styles.badge}>
                    <Text style={styles.badgeText}>{item.unread_count}</Text>
                  </View>
                )}
              </View>
              <Text style={styles.preview} numberOfLines={1}>
                {item.last_message_preview || item.phone_number}
              </Text>
            </Pressable>
          )}
          ListEmptyComponent={<Text style={styles.empty}>No conversations found.</Text>}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: '#fff' },
  header: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    padding: 16,
    borderBottomWidth: 1,
    borderColor: '#e2e8f0',
  },
  headerTitle: { fontSize: 20, fontWeight: '700', color: '#0f172a' },
  headerActions: { flexDirection: 'row', gap: 12 },
  headerBtn: { paddingHorizontal: 10, paddingVertical: 6, backgroundColor: '#f1f5f9', borderRadius: 6 },
  headerBtnText: { fontSize: 13, fontWeight: '600', color: '#334155' },
  loader: { marginTop: 40 },
  row: { padding: 16, borderBottomWidth: 1, borderColor: '#f1f5f9' },
  rowTop: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  name: { fontSize: 16, fontWeight: '600', color: '#0f172a' },
  preview: { fontSize: 13, color: '#64748b', marginTop: 4 },
  badge: {
    backgroundColor: '#16a34a',
    borderRadius: 12,
    paddingHorizontal: 8,
    paddingVertical: 2,
  },
  badgeText: { color: '#fff', fontSize: 12, fontWeight: '700' },
  empty: { textAlign: 'center', marginTop: 48, color: '#64748b' },
});
