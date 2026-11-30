// --- Auth & User DTOs ---

export interface ApiUser {
  id: string;
  user_id?: string; // returned by /login and /me
  username: string;
  email?: string;
  avatar_url?: string;
  bio?: string;
  created_at?: string;
}

export interface LoginResponse {
  user_id: string;
  username: string;
  email: string;
  status: string;
  expires_at: string;
}

export interface SignupResponse {
  user_id: string;
  username: string;
  email: string;
}

// --- Direct Conversation DTOs ---

export interface ApiDirectConversation {
  id: string;
  chat_type: "dm" | "random" | "interest";
  user1_id: string;
  user2_id: string;
  last_message_content?: string;
  last_message_at?: string;
  last_message_sender_id?: string;
  created_at: string;
  edges?: {
    user1?: ApiUser;
    user2?: ApiUser;
  };
}

// --- Group DTOs ---

export interface ApiGroup {
  id: string;
  name: string;
  description?: string;
  owner_id: string;
  type: "public" | "private";
  last_message_content?: string;
  last_message_at?: string;
  last_message_sender_id?: string;
  created_at: string;
}

export interface ApiGroupMember {
  id: string;
  group_id: string;
  user_id: string;
  role: "admin" | "member";
  joined_at: string;
}

export interface ApiGroupJoinRequest {
  id: string;
  group_id: string;
  user_id: string;
  status: "pending" | "approved" | "rejected";
  created_at: string;
  edges?: {
    user?: ApiUser;
  };
}

// --- Friend DTOs ---

export interface ApiFriendRequest {
  id: string;
  from_user_id: string;
  to_user_id: string;
  status: "pending" | "accepted" | "rejected";
  source?: "direct" | "random" | "interest" | "group";
  created_at: string;
  edges?: {
    from_user?: ApiUser;
    to_user?: ApiUser;
  };
}

// --- MongoDB Message & Cursor Pagination DTOs ---

export interface ApiMessage {
  id: string;
  dm_id?: string;
  group_id?: string;
  sender_id: string;
  sender_username?: string;
  content: string;
  client_id?: string;
  created_at: string;
}

export interface MessagePageResponse {
  messages: ApiMessage[];
  next_cursor?: string;
  has_more: boolean;
}