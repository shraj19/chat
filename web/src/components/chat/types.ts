export type ConversationType = "dm" | "group";

export type GroupType = "public" | "private";

export type SidebarTab = "dm" | "groups" | "friends";

export interface Conversation {
  id: string;
  type: ConversationType;
  name: string;
  lastMessage: string;
  timestamp: string;
  avatarInitials: string;
  /** DM only: whether the partner is currently online. */
  isOnline?: boolean;
  /** Unread message count for this conversation. */
  unreadCount?: number;
  /** Group only: public or private. */
  groupType?: GroupType;
  /** Group only: whether the current user is an admin. */
  isAdmin?: boolean;
}

export interface Message {
  id: string;
  content: string;
  timestamp: string;
  senderId: string;
  /** Group messages only: display name of the sender. */
  senderName?: string;
}

export interface User {
  id: string;
  username: string;
  avatarInitials?: string;
  isOnline?: boolean;
}

export interface PublicGroup {
  id: string;
  name: string;
  description: string;
  memberCount: number;
  avatarInitials?: string;
}

export interface FriendRequest {
  id: string;
  userId: string;
  username: string;
  avatarInitials?: string;
}

export interface GroupJoinRequest {
  id: string;
  groupId: string;
  username: string;
  avatarInitials?: string;
}

export interface CreateGroupInput {
  name: string;
  description: string;
  type: GroupType;
}