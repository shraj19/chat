import MessageBubble from "./MessageBubble";

// TODO: Replace with real type from API
interface Message {
  id: string;
  content: string;
  timestamp: string;
  senderId: string;
}

interface MessageListProps {
  messages: Message[];
  currentUserId: string;
}

function MessageList({ messages, currentUserId }: MessageListProps) {
  return (
    <div className="flex-1 overflow-y-auto p-4 space-y-4">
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
          />
        ))
      )}
    </div>
  );
}

export default MessageList;
