export interface Organization {
  id: string;
  name: string;
  role?: string;
}

export interface User {
  id: string;
  email: string;
  full_name: string;
  organization_id: string;
  organizations?: Organization[];
}

export interface Contact {
  id: string;
  phone_number: string;
  name?: string;
  profile_name: string;
  status: string;
  tags: string[];
  metadata?: Record<string, unknown>;
  last_message_at?: string;
  last_message_preview?: string;
  unread_count: number;
  assigned_user_id?: string | null;
  whatsapp_account: string;
  last_inbound_at?: string;
  service_window_open?: boolean;
  updated_at?: string;
}

export interface Message {
  id: string;
  organization_id: string;
  whatsapp_account: string;
  contact_id: string;
  direction: 'incoming' | 'outgoing';
  message_type: string;
  content: string;
  media_url?: string;
  media_mime_type?: string;
  media_filename?: string;
  template_name?: string;
  status: 'pending' | 'sent' | 'delivered' | 'read' | 'failed';
  error_message?: string;
  created_at: string;
  updated_at: string;
}

export interface Template {
  id: string;
  name: string;
  language: string;
  category: string;
  status: string;
  header_type?: string;
  body_text?: string;
  whatsapp_account: string;
}

export interface SyncCursor {
  updated_at: string;
  id: string;
}

export interface SyncResponse {
  messages: Message[];
  has_more: boolean;
  next_cursor: SyncCursor | null;
}

export interface ConflictErrorPayload {
  error: 'conflict';
  assigned_to?: string | null;
  status: string;
  updated_at: string;
}
