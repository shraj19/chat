import { Search, Plus } from "lucide-react";
import ConversationItem from "./ConversationItem";

// TODO: Replace with real type from API
interface Conversation {
  id: string;
  name: string;
  lastMessage: string;
  timestamp: string;
  avatarInitials: string;
}

interface ChatSidebarProps {
  conversations: Conversation[];
  selectedId: string | null;
  onSelect: (id: string) => void;
}

function ChatSidebar({ conversations, selectedId, onSelect }: ChatSidebarProps) {
  return (
    <aside className="w-72 bg-gray-800 border-r border-gray-700 flex flex-col">
      {/* Header */}
      <div className="p-3 border-b border-gray-700">
        <div className="flex items-center justify-between mb-3">
          <h2 className="font-semibold text-lg">Chats</h2>
          <button className="p-2 hover:bg-gray-700 rounded-full transition">
            <Plus size={20} />
          </button>
        </div>
        {/* Search */}
        <div className="relative">
          <Search
            size={18}
            className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500"
          />
          <input
            type="text"
            placeholder="Search conversations..."
            className="w-full bg-gray-700 text-white pl-10 pr-4 py-2 rounded-lg text-sm focus:outline-none focus:ring-1 focus:ring-blue-500"
          />
        </div>
      </div>

      {/* Conversation List */}
      <div className="flex-1 overflow-y-auto">
        {conversations.length === 0 ? (
          <p className="text-gray-500 text-sm text-center py-8">
            No conversations yet
          </p>
        ) : (
          conversations.map((conv) => (
            <ConversationItem
              key={conv.id}
              conversation={conv}
              isSelected={conv.id === selectedId}
              onClick={() => onSelect(conv.id)}
            />
          ))
        )}
      </div>
    </aside>
  );
}

export default ChatSidebar;
