import React, { useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import { apiClient, ApiError } from '../api/client';
import { Contact } from '../types';

interface ContactInfoScreenProps {
  contact: Contact;
  onUpdated: (contact: Contact) => void;
  onBack: () => void;
}

export function ContactInfoScreen({ contact, onUpdated, onBack }: ContactInfoScreenProps) {
  const [name, setName] = useState(contact.profile_name || '');
  const [tagsText, setTagsText] = useState((contact.tags ?? []).join(', '));
  const [saving, setSaving] = useState(false);

  const handleSave = async () => {
    const prevName = contact.profile_name;
    const prevTags = contact.tags;
    const nextTags = tagsText
      .split(',')
      .map((t) => t.trim())
      .filter(Boolean);

    setSaving(true);
    try {
      await apiClient.request(`/api/contacts/${contact.id}`, {
        method: 'PUT',
        body: JSON.stringify({ profile_name: name }),
      });
      await apiClient.request(`/api/contacts/${contact.id}/tags`, {
        method: 'PUT',
        body: JSON.stringify({ tags: nextTags }),
      });
      onUpdated({ ...contact, profile_name: name, tags: nextTags });
      Alert.alert('Saved', 'Contact updated.');
    } catch (err) {
      setName(prevName);
      setTagsText((prevTags ?? []).join(', '));
      const msg =
        err instanceof ApiError && err.status === 403
          ? 'You do not have permission to edit contacts.'
          : err instanceof Error
          ? err.message
          : 'Update failed';
      Alert.alert('Error', msg);
    } finally {
      setSaving(false);
    }
  };

  return (
    <View style={styles.container}>
      <View style={styles.header}>
        <Pressable onPress={onBack}>
          <Text style={styles.link}>Back</Text>
        </Pressable>
        <Text style={styles.title}>Contact Info</Text>
        <View style={{ width: 40 }} />
      </View>

      <View style={styles.form}>
        <Text style={styles.label}>Phone</Text>
        <Text style={styles.readonly}>{contact.phone_number}</Text>

        <Text style={styles.label}>Name</Text>
        <TextInput style={styles.input} value={name} onChangeText={setName} />

        <Text style={styles.label}>Tags (comma-separated)</Text>
        <TextInput style={styles.input} value={tagsText} onChangeText={setTagsText} />

        <Pressable style={styles.button} onPress={handleSave} disabled={saving}>
          <Text style={styles.buttonText}>{saving ? 'Saving...' : 'Save'}</Text>
        </Pressable>
      </View>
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
  title: { fontSize: 16, fontWeight: '700' },
  link: { color: '#16a34a', fontWeight: '600' },
  form: { padding: 16, gap: 12 },
  label: { fontSize: 13, fontWeight: '600', color: '#475569' },
  readonly: { fontSize: 15, color: '#0f172a', paddingVertical: 6 },
  input: { borderWidth: 1, borderColor: '#cbd5e1', borderRadius: 8, padding: 10, fontSize: 15 },
  button: { backgroundColor: '#16a34a', borderRadius: 8, padding: 12, alignItems: 'center', marginTop: 8 },
  buttonText: { color: '#fff', fontWeight: '600', fontSize: 15 },
});
