import MessageBubble from "./MessageBubble";
import type { Message } from "./types";

interface MessageListProps {
  messages: Message[];
  currentUserId: string;
  /** Group conversations show sender name labels. */
  isGroup?: boolean;
  hasMore?: boolean;
  isLoadingMore?: boolean;
  onLoadMore?: () => void;
}

function MessageList({
  messages,
  currentUserId,
  isGroup = false,
  hasMore = false,
  isLoadingMore = false,
  onLoadMore,
}: MessageListProps) {
  return (
    <div className="flex-1 overflow-y-auto p-4 space-y-4">
      {hasMore && onLoadMore && (
        <div className="flex justify-center">
          <button
            onClick={onLoadMore}
            disabled={isLoadingMore}
            className="text-sm px-4 py-2 rounded-lg bg-gray-700 hover:bg-gray-600 transition disabled:opacity-50 disabled:cursor-not-allowed"
          >
            {isLoadingMore ? "Loading..." : "Load older messages"}
          </button>
        </div>
      )}

      {messages.length === 0 ? (
        <p className="text-gray-500 text-sm text-center py-8">
          No messages yet. Start the conversation!
        </p>
      ) : (
        messages.map((msg) => (
          <MessageBubble
            key={msg.id}
            content={msg.content}
            timestamp={msg.timestamp}
            isOwn={msg.senderId === currentUserId}
            senderName={isGroup ? msg.senderName : undefined}
          />
        ))
      )}
    </div>
  );
}

export default MessageList;