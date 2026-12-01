import { useState } from "react";
import { Search, Plus, Users, Compass } from "lucide-react";
import ConversationItem from "./ConversationItem";
import type { Conversation, SidebarTab, User } from "./types";

interface ChatSidebarProps {
  activeTab: SidebarTab;
  onTabChange: (tab: SidebarTab) => void;
  dms: Conversation[];
  groups: Conversation[];
  friends: User[];
  /** Pending friend + group join requests, shown as a badge on the Friends tab. */
  pendingRequestCount: number;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onNewDM: () => void;
  onCreateGroup: () => void;
  onExploreGroups: () => void;
  onStartDM: (userId: string) => void;
}

const TABS: { key: SidebarTab; label: string }[] = [
  { key: "dm", label: "DMs" },
  { key: "groups", label: "Groups" },
  { key: "friends", label: "Friends" },
];

function ChatSidebar({
  activeTab,
  onTabChange,
  dms,
  groups,
  friends,
  pendingRequestCount,
  selectedId,
  onSelect,
  onNewDM,
  onCreateGroup,
  onExploreGroups,
  onStartDM,
}: ChatSidebarProps) {
  const [search, setSearch] = useState("");

  const query = search.trim().toLowerCase();
  const filteredDms = query
    ? dms.filter((c) => c.name.toLowerCase().includes(query))
    : dms;
  const filteredGroups = query
    ? groups.filter((c) => c.name.toLowerCase().includes(query))
    : groups;
  const filteredFriends = query
    ? friends.filter((f) => f.username.toLowerCase().includes(query))
    : friends;

  return (
    <aside className="w-72 bg-gray-800 border-r border-gray-700 flex flex-col">
      {/* Header */}
      <div className="p-3 border-b border-gray-700">
        <div className="flex items-center justify-between mb-3">
          <h2 className="font-semibold text-lg">Chats</h2>
        </div>

        {/* 3-tab switcher */}
        <div className="flex bg-gray-700 rounded-lg p-1 mb-3">
          {TABS.map((tab) => {
            const isActive = activeTab === tab.key;
            const showBadge = tab.key === "friends" && pendingRequestCount > 0;
            return (
              <button
                key={tab.key}
                onClick={() => onTabChange(tab.key)}
                className={`relative flex-1 text-sm py-1.5 rounded-md transition flex items-center justify-center gap-1 ${
                  isActive
                    ? "bg-gray-900 text-white font-medium"
                    : "text-gray-400 hover:text-white"
                }`}
              >
                {tab.label}
                {showBadge && (
                  <span className="min-w-4 h-4 px-1 flex items-center justify-center text-[10px] font-semibold rounded-full bg-red-500 text-white">
                    {pendingRequestCount > 99 ? "99+" : pendingRequestCount}
                  </span>
                )}
              </button>
            );
          })}
        </div>

        {/* Action buttons */}
        <div className="flex flex-col gap-2 mb-3">
          <button
            onClick={onNewDM}
            className="flex items-center gap-2 text-sm px-3 py-2 rounded-lg bg-blue-600 hover:bg-blue-700 transition"
          >
            <Plus size={16} />
            New DM
          </button>
          <div className="flex gap-2">
            <button
              onClick={onCreateGroup}
              className="flex-1 flex items-center justify-center gap-1.5 text-sm px-2 py-2 rounded-lg bg-gray-700 hover:bg-gray-600 transition"
            >
              <Users size={16} />
              Create Group
            </button>
            <button
              onClick={onExploreGroups}
              className="flex-1 flex items-center justify-center gap-1.5 text-sm px-2 py-2 rounded-lg bg-gray-700 hover:bg-gray-600 transition"
            >
              <Compass size={16} />
              Explore
            </button>
          </div>
        </div>

        {/* Search */}
        <div className="relative">
          <Search
            size={18}
            className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500"
          />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search..."
            className="w-full bg-gray-700 text-white pl-10 pr-4 py-2 rounded-lg text-sm focus:outline-none focus:ring-1 focus:ring-blue-500"
          />
        </div>
      </div>

      {/* List */}
      <div className="flex-1 overflow-y-auto">
        {activeTab === "dm" &&
          (filteredDms.length === 0 ? (
            <EmptyState label="No conversations yet" />
          ) : (
            filteredDms.map((conv) => (
              <ConversationItem
                key={conv.id}
                conversation={conv}
                isSelected={conv.id === selectedId}
                onClick={() => onSelect(conv.id)}
              />
            ))
          ))}

        {activeTab === "groups" &&
          (filteredGroups.length === 0 ? (
            <EmptyState label="No groups yet" />
          ) : (
            filteredGroups.map((conv) => (
              <ConversationItem
                key={conv.id}
                conversation={conv}
                isSelected={conv.id === selectedId}
                onClick={() => onSelect(conv.id)}
              />
            ))
          ))}

        {activeTab === "friends" &&
          (filteredFriends.length === 0 ? (
            <EmptyState label="No friends yet" />
          ) : (
            filteredFriends.map((friend) => (
              <div
                key={friend.id}
                className="flex items-center gap-3 px-3 py-3 border-b border-gray-700/50 hover:bg-gray-700/50 transition"
              >
                <div className="relative shrink-0">
                  <div className="w-12 h-12 rounded-full bg-linear-to-br from-green-500 to-teal-500 flex items-center justify-center font-semibold">
                    {friend.avatarInitials ?? friend.username.slice(0, 2).toUpperCase()}
                  </div>
                  {friend.isOnline && (
                    <span className="absolute bottom-0 right-0 w-3 h-3 rounded-full bg-green-400 border-2 border-gray-800" />
                  )}
                </div>
                <div className="flex-1 min-w-0">
                  <p className="font-medium truncate">{friend.username}</p>
                  <p className="text-xs text-gray-500">
                    {friend.isOnline ? "Online" : "Offline"}
                  </p>
                </div>
                <button
                  onClick={() => onStartDM(friend.id)}
                  className="shrink-0 text-xs px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-700 transition"
                >
                  Message
                </button>
              </div>
            ))
          ))}
      </div>
    </aside>
  );
}

function EmptyState({ label }: { label: string }) {
  return (
    <p className="text-gray-500 text-sm text-center py-8">{label}</p>
  );
}

export default ChatSidebar;