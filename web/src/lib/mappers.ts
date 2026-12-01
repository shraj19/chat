import type {
  Conversation,
  FriendRequest,
  GroupJoinRequest,
  Message,
  PublicGroup,
  User,
} from "@/components/chat";
import type {
  ApiDirectConversation,
  ApiFriendRequest,
  ApiGroup,
  ApiGroupJoinRequest,
  ApiMessage,
  ApiUser,
} from "@/types/api";

function getInitials(name: string): string {
  return name.trim().slice(0, 2).toUpperCase() || "??";
}

function formatTime(iso?: string): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function mapDMToConversation(
  dm: ApiDirectConversation,
  currentUserId: string,
  onlineMap: Record<string, boolean> = {}
): Conversation {
  const partner =
    dm.user1_id === currentUserId ? dm.edges?.user2 : dm.edges?.user1;
  const partnerId = dm.user1_id === currentUserId ? dm.user2_id : dm.user1_id;
  const name = partner?.username || "Direct Chat";

  return {
    id: dm.id,
    type: "dm",
    name,
    lastMessage: dm.last_message_content ?? "",
    timestamp: formatTime(dm.last_message_at ?? dm.created_at),
    avatarInitials: getInitials(name),
    isOnline: Boolean(onlineMap[partnerId]),
  };
}

export function mapGroupToConversation(
  group: ApiGroup,
  currentUserId: string
): Conversation {
  return {
    id: group.id,
    type: "group",
    name: group.name,
    lastMessage: group.last_message_content ?? "",
    timestamp: formatTime(group.last_message_at ?? group.created_at),
    avatarInitials: getInitials(group.name),
    groupType: group.type,
    isAdmin: group.owner_id === currentUserId,
  };
}

export function mapApiGroupToPublicGroup(group: ApiGroup): PublicGroup {
  return {
    id: group.id,
    name: group.name,
    description: group.description ?? "",
    memberCount: 0, // populate when backend includes member count
    avatarInitials: getInitials(group.name),
  };
}

export function mapApiMessage(msg: ApiMessage): Message {
  return {
    id: msg.id,
    content: msg.content,
    timestamp: formatTime(msg.created_at),
    senderId: msg.sender_id,
    senderName: msg.sender_username,
  };
}

export function mapApiUser(
  user: ApiUser,
  onlineMap: Record<string, boolean> = {}
): User {
  const id = user.id || user.user_id || "";
  return {
    id,
    username: user.username,
    avatarInitials: getInitials(user.username),
    isOnline: Boolean(onlineMap[id]),
  };
}

export function mapFriendRequest(req: ApiFriendRequest): FriendRequest {
  const username = req.edges?.from_user?.username || "Unknown";
  return {
    id: req.id,
    userId: req.from_user_id,
    username,
    avatarInitials: getInitials(username),
  };
}

export function mapGroupJoinRequest(req: ApiGroupJoinRequest): GroupJoinRequest {
  const username = req.edges?.user?.username || "Unknown";
  return {
    id: req.id,
    groupId: req.group_id,
    username,
    avatarInitials: getInitials(username),
  };
}