import { useState } from "react";
import { useAuth } from "@/context/AuthContext";
import { useNavigate, Link } from "react-router-dom";
import {
  ChatSidebar,
  ChatArea,
  NewDMModal,
  CreateGroupModal,
  PublicGroupsModal,
  RequestsPanel,
  type Conversation,
  type Message,
  type SidebarTab,
  type User,
  type PublicGroup,
  type FriendRequest,
  type GroupJoinRequest,
  type CreateGroupInput,
} from "@/components/chat";

// TODO: Replace mock data with real API/WebSocket data.
const MOCK_FRIENDS: User[] = [
  { id: "1", username: "Alice", avatarInitials: "AL", isOnline: true },
  { id: "2", username: "Bob", avatarInitials: "BO", isOnline: false },
  { id: "3", username: "Charlie", avatarInitials: "CH", isOnline: true },
];

const MOCK_USERS: User[] = [
  { id: "u1", username: "dave", avatarInitials: "DA", isOnline: true },
  { id: "u2", username: "erin", avatarInitials: "ER", isOnline: false },
  { id: "u3", username: "frank", avatarInitials: "FR", isOnline: true },
];

const MOCK_DMS: Conversation[] = [
  {
    id: "1",
    type: "dm",
    name: "Alice",
    lastMessage: "Hey, how's it going?",
    timestamp: "12:30 PM",
    avatarInitials: "AL",
    isOnline: true,
    unreadCount: 2,
  },
  {
    id: "2",
    type: "dm",
    name: "Bob",
    lastMessage: "See you tomorrow!",
    timestamp: "11:45 AM",
    avatarInitials: "BO",
    isOnline: false,
  },
  {
    id: "3",
    type: "dm",
    name: "Charlie",
    lastMessage: "Thanks for the help 🙏",
    timestamp: "Yesterday",
    avatarInitials: "CH",
    isOnline: true,
    unreadCount: 1,
  },
];

const MOCK_GROUPS: Conversation[] = [
  {
    id: "g1",
    type: "group",
    name: "Relay Devs",
    lastMessage: "Ship it 🚀",
    timestamp: "1:15 PM",
    avatarInitials: "RD",
    groupType: "private",
    isAdmin: true,
    unreadCount: 5,
  },
  {
    id: "g2",
    type: "group",
    name: "Design Corner",
    lastMessage: "New mockups posted",
    timestamp: "10:00 AM",
    avatarInitials: "DC",
    groupType: "public",
    isAdmin: false,
  },
];

const MOCK_PUBLIC_GROUPS: PublicGroup[] = [
  {
    id: "pg1",
    name: "Go Enthusiasts",
    description: "All things Go programming",
    memberCount: 128,
    avatarInitials: "GO",
  },
  {
    id: "pg2",
    name: "React Wizards",
    description: "Frontend tips and tricks",
    memberCount: 342,
    avatarInitials: "RE",
  },
];

const MOCK_FRIEND_REQUESTS: FriendRequest[] = [
  { id: "fr1", userId: "u1", username: "dave", avatarInitials: "DA" },
  { id: "fr2", userId: "u2", username: "erin", avatarInitials: "ER" },
];

const MOCK_GROUP_JOIN_REQUESTS: GroupJoinRequest[] = [
  { id: "gj1", groupId: "g1", username: "frank", avatarInitials: "FR" },
];

const MOCK_MESSAGES: Record<string, Message[]> = {
  "1": [
    { id: "m1", content: "Hey, how's it going?", timestamp: "12:30 PM", senderId: "1", senderName: "Alice" },
    { id: "m2", content: "Good! Working on Relay 🚀", timestamp: "12:31 PM", senderId: "me" },
    { id: "m3", content: "Nice! The new design looks great.", timestamp: "12:32 PM", senderId: "1", senderName: "Alice" },
  ],
  "2": [
    { id: "m4", content: "Are we still meeting tomorrow?", timestamp: "11:40 AM", senderId: "me" },
    { id: "m5", content: "See you tomorrow!", timestamp: "11:45 AM", senderId: "2", senderName: "Bob" },
  ],
  "3": [
    { id: "m6", content: "Thanks for the help 🙏", timestamp: "Yesterday", senderId: "3", senderName: "Charlie" },
  ],
  g1: [
    { id: "gm1", content: "Hey team, ready to ship?", timestamp: "1:10 PM", senderId: "u1", senderName: "dave" },
    { id: "gm2", content: "Almost! Just fixing one bug.", timestamp: "1:12 PM", senderId: "me" },
    { id: "gm3", content: "Ship it 🚀", timestamp: "1:15 PM", senderId: "u3", senderName: "frank" },
  ],
  g2: [
    { id: "gm4", content: "New mockups posted", timestamp: "10:00 AM", senderId: "u2", senderName: "erin" },
  ],
};

const CURRENT_USER_ID = "me";

function ChatPage() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  const [activeTab, setActiveTab] = useState<SidebarTab>("dm");
  const [selectedConversationId, setSelectedConversationId] = useState<string | null>(null);
  const [conversations, setConversations] = useState<Conversation[]>([
    ...MOCK_DMS,
    ...MOCK_GROUPS,
  ]);
  const [messages, setMessages] = useState<Record<string, Message[]>>(MOCK_MESSAGES);

  const [friends] = useState<User[]>(MOCK_FRIENDS);
  const [userSearchResults, setUserSearchResults] = useState<User[]>([]);
  const [publicGroups] = useState<PublicGroup[]>(MOCK_PUBLIC_GROUPS);
  const [friendRequests, setFriendRequests] = useState<FriendRequest[]>(MOCK_FRIEND_REQUESTS);
  const [groupJoinRequests, setGroupJoinRequests] =
    useState<GroupJoinRequest[]>(MOCK_GROUP_JOIN_REQUESTS);

  const [isNewDMOpen, setIsNewDMOpen] = useState(false);
  const [isCreateGroupOpen, setIsCreateGroupOpen] = useState(false);
  const [isPublicGroupsOpen, setIsPublicGroupsOpen] = useState(false);
  const [isRequestsOpen, setIsRequestsOpen] = useState(false);

  const [hasMore, setHasMore] = useState(true);
  const [isLoadingMore, setIsLoadingMore] = useState(false);

  const dms = conversations.filter((c) => c.type === "dm");
  const groups = conversations.filter((c) => c.type === "group");

  const activeChat = selectedConversationId
    ? conversations.find((c) => c.id === selectedConversationId) || null
    : null;

  const activeMessages = selectedConversationId
    ? messages[selectedConversationId] || []
    : [];

  const pendingRequestCount = friendRequests.length + groupJoinRequests.length;

  const handleLogout = async () => {
    await logout();
    navigate("/");
  };

  const handleSelect = (id: string) => {
    setSelectedConversationId(id);
    setHasMore(true);
  };

  const handleStartDM = (userId: string) => {
    const existing = conversations.find(
      (c) => c.type === "dm" && c.id === userId,
    );
    if (existing) {
      setSelectedConversationId(existing.id);
    } else {
      const userMeta = MOCK_USERS.find((u) => u.id === userId);
      const newDm: Conversation = {
        id: userId,
        type: "dm",
        name: userMeta?.username ?? "Unknown",
        lastMessage: "",
        timestamp: "",
        avatarInitials:
          userMeta?.avatarInitials ?? (userMeta?.username.slice(0, 2).toUpperCase() ?? "??"),
        isOnline: userMeta?.isOnline ?? false,
      };
      setConversations((prev) => [newDm, ...prev]);
      setSelectedConversationId(newDm.id);
    }
    setActiveTab("dm");
    setIsNewDMOpen(false);
  };

  const handleSearchUsers = (query: string) => {
    const q = query.trim().toLowerCase();
    setUserSearchResults(
      q ? MOCK_USERS.filter((u) => u.username.toLowerCase().includes(q)) : [],
    );
  };

  const handleSendFriendRequest = (_userId: string) => {
    // TODO: Send friend request via API (wired later).
  };

  const handleCreateGroup = (input: CreateGroupInput) => {
    const newGroup: Conversation = {
      id: `g${Date.now()}`,
      type: "group",
      name: input.name,
      lastMessage: "",
      timestamp: "",
      avatarInitials: input.name.slice(0, 2).toUpperCase(),
      groupType: input.type,
      isAdmin: true,
    };
    setConversations((prev) => [newGroup, ...prev]);
    setSelectedConversationId(newGroup.id);
    setActiveTab("groups");
    setIsCreateGroupOpen(false);
  };

  const handleJoinGroup = (groupId: string) => {
    const group = publicGroups.find((g) => g.id === groupId);
    if (!group) return;
    const newGroup: Conversation = {
      id: group.id,
      type: "group",
      name: group.name,
      lastMessage: "",
      timestamp: "",
      avatarInitials: group.avatarInitials ?? group.name.slice(0, 2).toUpperCase(),
      groupType: "public",
      isAdmin: false,
    };
    setConversations((prev) =>
      prev.some((c) => c.id === newGroup.id) ? prev : [newGroup, ...prev],
    );
    setSelectedConversationId(newGroup.id);
    setActiveTab("groups");
    setIsPublicGroupsOpen(false);
  };

  const handleAcceptFriendRequest = (requestId: string) => {
    setFriendRequests((prev) => prev.filter((r) => r.id !== requestId));
  };

  const handleRejectFriendRequest = (requestId: string) => {
    setFriendRequests((prev) => prev.filter((r) => r.id !== requestId));
  };

  const handleApproveGroupJoin = (requestId: string) => {
    setGroupJoinRequests((prev) => prev.filter((r) => r.id !== requestId));
  };

  const handleRejectGroupJoin = (requestId: string) => {
    setGroupJoinRequests((prev) => prev.filter((r) => r.id !== requestId));
  };

  const handleLoadMore = () => {
    if (isLoadingMore || !hasMore) return;
    setIsLoadingMore(true);
    // TODO: Fetch older messages from API (wired later).
    window.setTimeout(() => {
      setIsLoadingMore(false);
      setHasMore(false);
    }, 600);
  };

  const handleSendMessage = (content: string) => {
    if (!selectedConversationId) return;

    // TODO: Send to API/WebSocket (wired later).
    const newMessage: Message = {
      id: `m${Date.now()}`,
      content,
      timestamp: new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
      senderId: CURRENT_USER_ID,
    };

    setMessages((prev) => ({
      ...prev,
      [selectedConversationId]: [...(prev[selectedConversationId] || []), newMessage],
    }));
  };

  return (
    <div className="h-screen bg-gray-900 text-white flex flex-col overflow-hidden">
      {/* Header */}
      <header className="flex justify-between items-center px-4 py-3 bg-gray-800 border-b border-gray-700">
        <Link to="/" className="text-xl font-bold hover:text-gray-300">
          Relay
        </Link>
        <div className="flex items-center gap-4">
          <Link
            to="/profile"
            className="text-gray-400 hover:text-white transition"
          >
            {user?.username}
          </Link>
          <button
            onClick={handleLogout}
            className="text-gray-400 hover:text-red-400 text-sm transition"
          >
            Logout
          </button>
        </div>
      </header>

      {/* Main Content */}
      <div className="flex flex-1 overflow-hidden">
        <ChatSidebar
          activeTab={activeTab}
          onTabChange={setActiveTab}
          dms={dms}
          groups={groups}
          friends={friends}
          pendingRequestCount={pendingRequestCount}
          selectedId={selectedConversationId}
          onSelect={handleSelect}
          onNewDM={() => setIsNewDMOpen(true)}
          onCreateGroup={() => setIsCreateGroupOpen(true)}
          onExploreGroups={() => setIsPublicGroupsOpen(true)}
          onStartDM={handleStartDM}
        />
        <ChatArea
          activeChat={activeChat}
          messages={activeMessages}
          currentUserId={CURRENT_USER_ID}
          onSendMessage={handleSendMessage}
          hasMore={hasMore}
          isLoadingMore={isLoadingMore}
          onLoadMore={handleLoadMore}
          onOpenRequests={() => setIsRequestsOpen(true)}
        />
      </div>

      {/* Modals & Panels */}
      <NewDMModal
        open={isNewDMOpen}
        onClose={() => setIsNewDMOpen(false)}
        onSearchUsers={handleSearchUsers}
        results={userSearchResults}
        onStartDM={handleStartDM}
        onSendFriendRequest={handleSendFriendRequest}
      />
      <CreateGroupModal
        open={isCreateGroupOpen}
        onClose={() => setIsCreateGroupOpen(false)}
        onCreateGroup={handleCreateGroup}
      />
      <PublicGroupsModal
        open={isPublicGroupsOpen}
        onClose={() => setIsPublicGroupsOpen(false)}
        groups={publicGroups}
        onJoinGroup={handleJoinGroup}
      />
      <RequestsPanel
        open={isRequestsOpen}
        onClose={() => setIsRequestsOpen(false)}
        friendRequests={friendRequests}
        onAcceptFriendRequest={handleAcceptFriendRequest}
        onRejectFriendRequest={handleRejectFriendRequest}
        groupJoinRequests={
          activeChat?.type === "group" && activeChat.isAdmin
            ? groupJoinRequests
            : undefined
        }
        onApproveGroupJoin={handleApproveGroupJoin}
        onRejectGroupJoin={handleRejectGroupJoin}
      />
    </div>
  );
}

export default ChatPage;