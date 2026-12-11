import * as DocumentPicker from 'expo-document-picker';
import * as ImageManipulator from 'expo-image-manipulator';
import * as ImagePicker from 'expo-image-picker';
import React, { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  FlatList,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { apiClient, ApiError } from '../api/client';
import { OutboxItem, outboxService, persistMediaForRetry } from '../services/outbox';
import { ConflictErrorPayload, Contact, Message, Template, User } from '../types';

interface ChatScreenProps {
  user: User;
  contact: Contact;
  onEvict: (contactId: string) => void;
  onOpenContactInfo: (contact: Contact) => void;
  onBack: () => void;
}

export function ChatScreen({
  user,
  contact: initialContact,
  onEvict,
  onOpenContactInfo,
  onBack,
}: ChatScreenProps) {
  const [contact, setContact] = useState<Contact>(initialContact);
  const [messages, setMessages] = useState<Message[]>([]);
  const [failedItems, setFailedItems] = useState<OutboxItem[]>([]);
  const [draft, setDraft] = useState('');
  const [showTemplates, setShowTemplates] = useState(false);
  const [templates, setTemplates] = useState<Template[]>([]);

  const isWindowOpen = contact.last_inbound_at
    ? Date.now() - new Date(contact.last_inbound_at).getTime() < 24 * 60 * 60 * 1000
    : Boolean(contact.service_window_open);

  const loadMessages = useCallback(async () => {
    try {
      const res = await apiClient.request<{ messages?: Message[] } | Message[]>(
        `/api/contacts/${contact.id}/messages?limit=50`
      );
      const list = Array.isArray(res) ? res : res.messages ?? [];
      setMessages(list);
      const outbox = await outboxService.list(user.id, user.organization_id);
      setFailedItems(outbox.filter((item) => item.contactId === contact.id));
    } catch (err) {
      if (err instanceof ApiError && (err.status === 403 || err.status === 404)) {
        onEvict(contact.id);
        onBack();
      }
    }
  }, [contact.id, onBack, onEvict, user.id, user.organization_id]);

  useEffect(() => {
    void loadMessages();
  }, [loadMessages]);

  const sendText = async (textToSend: string, existingLocalId?: string) => {
    const trimmed = textToSend.trim();
    if (!trimmed) return;
    if (!existingLocalId) setDraft('');

    const localId = existingLocalId || `${Date.now()}-${Math.random().toString(36).slice(2)}`;
    try {
      const sent = await apiClient.request<Message>(`/api/contacts/${contact.id}/messages`, {
        method: 'POST',
        body: JSON.stringify({ content: trimmed, message_type: 'text' }),
      });
      setMessages((prev) => [...prev, sent]);
      if (existingLocalId) {
        await outboxService.remove(user.id, user.organization_id, existingLocalId);
        setFailedItems((prev) => prev.filter((i) => i.localId !== existingLocalId));
      }
    } catch (err) {
      const isTerminal4xx = err instanceof ApiError && err.status >= 400 && err.status < 500;
      const item: OutboxItem = {
        localId,
        userId: user.id,
        orgId: user.organization_id,
        contactId: contact.id,
        kind: 'text',
        content: trimmed,
        status: 'failed',
        terminalError: isTerminal4xx ? (err as ApiError).message : undefined,
        isWindowExpired: isTerminal4xx && /24|window|template/i.test((err as ApiError).message),
        createdAt: new Date().toISOString(),
      };
      await outboxService.upsert(item);
      setFailedItems((prev) => [...prev.filter((i) => i.localId !== localId), item]);
    }
  };

  const sendMedia = async (uri: string, mimeType: string, filename: string, existingItem?: OutboxItem) => {
    const localId = existingItem?.localId || `${Date.now()}-${Math.random().toString(36).slice(2)}`;
    const persistedUri = existingItem?.localFileUri || (await persistMediaForRetry(uri, filename));

    try {
      const form = new FormData();
      form.append('contact_id', contact.id);
      form.append('file', {
        uri: persistedUri,
        type: mimeType,
        name: filename,
      } as unknown as Blob);

      const sent = await apiClient.request<Message>('/api/messages/media', {
        method: 'POST',
        body: form,
      });
      setMessages((prev) => [...prev, sent]);
      await outboxService.remove(user.id, user.organization_id, localId);
      setFailedItems((prev) => prev.filter((i) => i.localId !== localId));
    } catch (err) {
      const item: OutboxItem = {
        localId,
        userId: user.id,
        orgId: user.organization_id,
        contactId: contact.id,
        kind: 'media',
        localFileUri: persistedUri,
        mimeType,
        filename,
        status: 'failed',
        terminalError: err instanceof ApiError && err.status >= 400 && err.status < 500 ? err.message : undefined,
        createdAt: new Date().toISOString(),
      };
      await outboxService.upsert(item);
      setFailedItems((prev) => [...prev.filter((i) => i.localId !== localId), item]);
    }
  };

  const handlePickImage = async () => {
    const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
    if (res.canceled || !res.assets[0]) return;
    const asset = res.assets[0];
    const manipulated = await ImageManipulator.manipulateAsync(
      asset.uri,
      [{ resize: { width: Math.min(asset.width || 1600, 1600) } }],
      { compress: 0.8, format: ImageManipulator.SaveFormat.JPEG }
    );
    await sendMedia(manipulated.uri, 'image/jpeg', asset.fileName || 'photo.jpg');
  };

  const handlePickDocument = async () => {
    const res = await DocumentPicker.getDocumentAsync({ copyToCacheDirectory: true });
    if (res.canceled || !res.assets[0]) return;
    const doc = res.assets[0];
    if (doc.size && doc.size > 16 * 1024 * 1024) {
      Alert.alert('File too large', 'WhatsApp documents must be under 16MB.');
      return;
    }
    await sendMedia(doc.uri, doc.mimeType || 'application/pdf', doc.name);
  };

  const handleAssignToMe = async () => {
    try {
      await apiClient.request(`/api/contacts/${contact.id}/assign`, {
        method: 'PUT',
        body: JSON.stringify({
          user_id: user.id,
          expected_updated_at: contact.updated_at,
        }),
      });
      setContact((prev) => ({ ...prev, assigned_user_id: user.id }));
      Alert.alert('Assigned', 'Chat assigned to you.');
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        const conflict = err.data as ConflictErrorPayload;
        setContact((prev) => ({
          ...prev,
          assigned_user_id: conflict.assigned_to ?? prev.assigned_user_id,
          status: conflict.status ?? prev.status,
          updated_at: conflict.updated_at ?? prev.updated_at,
        }));
        Alert.alert('Updated by another agent', 'Chat state was reconciled.');
      } else {
        Alert.alert('Assign failed', err instanceof Error ? err.message : 'Unable to assign');
      }
    }
  };

  const openTemplatePicker = async () => {
    try {
      const res = await apiClient.request<{ templates?: Template[] } | Template[]>('/api/templates');
      setTemplates(Array.isArray(res) ? res : res.templates ?? []);
      setShowTemplates(true);
    } catch {
      Alert.alert('Error', 'Could not load templates.');
    }
  };

  const sendTemplate = async (tpl: Template) => {
    setShowTemplates(false);
    try {
      const sent = await apiClient.request<Message>(`/api/contacts/${contact.id}/messages`, {
        method: 'POST',
        body: JSON.stringify({
          message_type: 'template',
          template_name: tpl.name,
          body_params: [],
          header_params: [],
          button_params: [],
        }),
      });
      setMessages((prev) => [...prev, sent]);
    } catch (err) {
      Alert.alert('Template failed', err instanceof Error ? err.message : 'Send failed');
    }
  };

  return (
    <KeyboardAvoidingView
      style={styles.container}
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
    >
      <View style={styles.header}>
        <Pressable onPress={onBack}>
          <Text style={styles.link}>Back</Text>
        </Pressable>
        <Pressable onPress={() => onOpenContactInfo(contact)}>
          <Text style={styles.title}>{contact.profile_name || contact.phone_number}</Text>
        </Pressable>
        <Pressable onPress={handleAssignToMe}>
          <Text style={styles.link}>Assign Me</Text>
        </Pressable>
      </View>

      <FlatList
        data={messages}
        keyExtractor={(m) => m.id}
        contentContainerStyle={styles.list}
        renderItem={({ item }) => (
          <View style={[styles.bubble, item.direction === 'outgoing' ? styles.out : styles.in]}>
            <Text style={styles.bubbleText}>{item.content || `[${item.message_type}]`}</Text>
          </View>
        )}
      />

      {failedItems.map((item) => (
        <View key={item.localId} style={styles.failedBar}>
          <Text style={styles.failedText}>
            Failed: {item.content || item.filename}
          </Text>
          {item.isWindowExpired ? (
            <Pressable onPress={openTemplatePicker}>
              <Text style={styles.retryLink}>Send Template</Text>
            </Pressable>
          ) : (
            <Pressable
              onPress={() => {
                if (item.kind === 'text' && item.content) {
                  void sendText(item.content, item.localId);
                } else if (item.kind === 'media' && item.localFileUri) {
                  void sendMedia(
                    item.localFileUri,
                    item.mimeType || 'application/octet-stream',
                    item.filename || 'file',
                    item
                  );
                }
              }}
            >
              <Text style={styles.retryLink}>Retry</Text>
            </Pressable>
          )}
        </View>
      ))}

      {showTemplates && (
        <View style={styles.templateDrawer}>
          {templates.slice(0, 5).map((tpl) => (
            <Pressable key={tpl.id} style={styles.tplRow} onPress={() => void sendTemplate(tpl)}>
              <Text style={styles.tplName}>{tpl.name}</Text>
            </Pressable>
          ))}
        </View>
      )}

      {isWindowOpen ? (
        <View style={styles.composer}>
          <Pressable onPress={handlePickImage} style={styles.attachBtn}>
            <Text>Img</Text>
          </Pressable>
          <Pressable onPress={handlePickDocument} style={styles.attachBtn}>
            <Text>Doc</Text>
          </Pressable>
          <TextInput
            style={styles.input}
            placeholder="Message..."
            value={draft}
            onChangeText={setDraft}
          />
          <Pressable style={styles.sendBtn} onPress={() => void sendText(draft)}>
            <Text style={styles.sendText}>Send</Text>
          </Pressable>
        </View>
      ) : (
        <Pressable style={styles.windowExpiredBar} onPress={openTemplatePicker}>
          <Text style={styles.windowExpiredText}>
            24h window closed — Tap to send a Template
          </Text>
        </Pressable>
      )}
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: '#f8fafc' },
  header: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    padding: 16,
    backgroundColor: '#fff',
    borderBottomWidth: 1,
    borderColor: '#e2e8f0',
  },
  title: { fontSize: 16, fontWeight: '700', color: '#0f172a' },
  link: { color: '#16a34a', fontWeight: '600' },
  list: { padding: 16, gap: 8 },
  bubble: { padding: 10, borderRadius: 10, maxWidth: '80%' },
  in: { alignSelf: 'flex-start', backgroundColor: '#fff' },
  out: { alignSelf: 'flex-end', backgroundColor: '#dcfce7' },
  bubbleText: { fontSize: 15, color: '#0f172a' },
  failedBar: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    backgroundColor: '#fee2e2',
    padding: 10,
    marginHorizontal: 12,
    borderRadius: 8,
    marginBottom: 6,
  },
  failedText: { color: '#991b1b', fontSize: 13 },
  retryLink: { color: '#b91c1c', fontWeight: '700', fontSize: 13 },
  templateDrawer: { backgroundColor: '#fff', padding: 12, borderTopWidth: 1, borderColor: '#e2e8f0' },
  tplRow: { paddingVertical: 8 },
  tplName: { fontSize: 14, fontWeight: '600', color: '#0f172a' },
  composer: {
    flexDirection: 'row',
    alignItems: 'center',
    padding: 10,
    backgroundColor: '#fff',
    borderTopWidth: 1,
    borderColor: '#e2e8f0',
    gap: 8,
  },
  attachBtn: { padding: 8, backgroundColor: '#f1f5f9', borderRadius: 6 },
  input: { flex: 1, borderWidth: 1, borderColor: '#cbd5e1', borderRadius: 8, padding: 8 },
  sendBtn: { backgroundColor: '#16a34a', paddingHorizontal: 14, paddingVertical: 10, borderRadius: 8 },
  sendText: { color: '#fff', fontWeight: '600' },
  windowExpiredBar: { backgroundColor: '#fef3c7', padding: 14, alignItems: 'center' },
  windowExpiredText: { color: '#92400e', fontWeight: '600' },
});
