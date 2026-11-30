import { Users } from "lucide-react";
import type { Conversation } from "./types";

interface ConversationItemProps {
  conversation: Conversation;
  isSelected: boolean;
  onClick: () => void;
}

function ConversationItem({ conversation, isSelected, onClick }: ConversationItemProps) {
  const isGroup = conversation.type === "group";
  const unreadCount = conversation.unreadCount ?? 0;

  return (
    <div
      onClick={onClick}
      className={`flex items-center gap-3 px-3 py-3 cursor-pointer border-b border-gray-700/50 transition ${
        isSelected ? "bg-gray-700" : "hover:bg-gray-700/50"
      }`}
    >
      {/* Avatar */}
      <div className="relative shrink-0">
        <div className="w-12 h-12 rounded-full bg-linear-to-br from-blue-500 to-purple-500 flex items-center justify-center font-semibold">
          {isGroup ? <Users size={20} /> : conversation.avatarInitials}
        </div>
        {!isGroup && conversation.isOnline && (
          <span className="absolute bottom-0 right-0 w-3 h-3 rounded-full bg-green-400 border-2 border-gray-800" />
        )}
      </div>

      {/* Info */}
      <div className="flex-1 min-w-0">
        <div className="flex justify-between items-baseline gap-2">
          <span className="font-medium truncate flex items-center gap-1">
            {conversation.name}
            {isGroup && conversation.groupType && (
              <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded bg-gray-600 text-gray-300 shrink-0">
                {conversation.groupType}
              </span>
            )}
          </span>
          <span className="text-xs text-gray-500 shrink-0">
            {conversation.timestamp}
          </span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <p className="text-sm text-gray-400 truncate">
            {conversation.lastMessage || "No messages yet"}
          </p>
          {unreadCount > 0 && (
            <span className="shrink-0 min-w-5 h-5 px-1.5 flex items-center justify-center text-xs font-semibold rounded-full bg-blue-600 text-white">
              {unreadCount > 99 ? "99+" : unreadCount}
            </span>
          )}
        </div>
      </div>
    </div>
  );
}

export default ConversationItem;