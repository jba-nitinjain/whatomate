import { StatusBar } from 'expo-status-bar';
import React, { useState } from 'react';
import { SafeAreaView, StyleSheet } from 'react-native';
import { ChatScreen } from './src/screens/ChatScreen';
import { ContactInfoScreen } from './src/screens/ContactInfoScreen';
import { InboxScreen } from './src/screens/InboxScreen';
import { LoginScreen } from './src/screens/LoginScreen';
import { Contact, User } from './src/types';

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [activeContact, setActiveContact] = useState<{
    contact: Contact;
    onEvict: (id: string) => void;
  } | null>(null);
  const [showContactInfo, setShowContactInfo] = useState(false);

  return (
    <SafeAreaView style={styles.safe}>
      <StatusBar style="dark" />
      {!user ? (
        <LoginScreen onSuccess={(u) => setUser(u)} />
      ) : showContactInfo && activeContact ? (
        <ContactInfoScreen
          contact={activeContact.contact}
          onUpdated={(updated) =>
            setActiveContact((prev) => (prev ? { ...prev, contact: updated } : null))
          }
          onBack={() => setShowContactInfo(false)}
        />
      ) : activeContact ? (
        <ChatScreen
          user={user}
          contact={activeContact.contact}
          onEvict={activeContact.onEvict}
          onOpenContactInfo={() => setShowContactInfo(true)}
          onBack={() => setActiveContact(null)}
        />
      ) : (
        <InboxScreen
          user={user}
          onUserChange={setUser}
          onOpenChat={(contact, onEvict) => setActiveContact({ contact, onEvict })}
          onLogout={() => {
            setActiveContact(null);
            setUser(null);
          }}
        />
      )}
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: '#fff' },
});
