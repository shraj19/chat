interface Conversation {
  id: string;
  name: string;
  lastMessage: string;
  timestamp: string;
  avatarInitials: string;
}

interface ConversationItemProps {
  conversation: Conversation;
  isSelected: boolean;
  onClick: () => void;
}

function ConversationItem({ conversation, isSelected, onClick }: ConversationItemProps) {
  return (
    <div
      onClick={onClick}
      className={`flex items-center gap-3 px-3 py-3 cursor-pointer border-b border-gray-700/50 transition ${
        isSelected ? "bg-gray-700" : "hover:bg-gray-700/50"
      }`}
    >
      {/* Avatar */}
      <div className="w-12 h-12 rounded-full bg-linear-to-br from-blue-500 to-purple-500 flex items-center justify-center font-semibold shrink-0">
        {conversation.avatarInitials}
      </div>
      {/* Info */}
      <div className="flex-1 min-w-0">
        <div className="flex justify-between items-baseline">
          <span className="font-medium truncate">{conversation.name}</span>
          <span className="text-xs text-gray-500 shrink-0 ml-2">
            {conversation.timestamp}
          </span>
        </div>
        <p className="text-sm text-gray-400 truncate">
          {conversation.lastMessage}
        </p>
      </div>
    </div>
  );
}

export default ConversationItem;
