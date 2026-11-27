interface MessageBubbleProps {
  content: string;
  timestamp: string;
  isOwn: boolean;
}

function MessageBubble({ content, timestamp, isOwn }: MessageBubbleProps) {
  return (
    <div className={`flex ${isOwn ? "justify-end" : "justify-start"}`}>
      <div
        className={`px-4 py-2 max-w-xs lg:max-w-md ${
          isOwn
            ? "bg-blue-600 rounded-2xl rounded-br-sm"
            : "bg-gray-700 rounded-2xl rounded-bl-sm"
        }`}
      >
        <p>{content}</p>
        <span
          className={`text-xs mt-1 block ${
            isOwn ? "text-blue-200" : "text-gray-400"
          }`}
        >
          {timestamp}
        </span>
      </div>
    </div>
  );
}

export default MessageBubble;
