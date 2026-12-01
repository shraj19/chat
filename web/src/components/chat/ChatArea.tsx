import ChatHeader from "./ChatHeader";
import MessageList from "./MessageList";
import MessageInput from "./MessageInput";
import type { ConversationType, GroupType, Message } from "./types";

interface ActiveChat {
  id: string;
  name: string;
  avatarInitials: string;
  type: ConversationType;
  isOnline?: boolean;
  groupType?: GroupType;
  isAdmin?: boolean;
}

interface ChatAreaProps {
  activeChat: ActiveChat | null;
  messages: Message[];
  currentUserId: string;
  onSendMessage: (content: string) => void;
  hasMore?: boolean;
  isLoadingMore?: boolean;
  onLoadMore?: () => void;
  onOpenRequests?: () => void;
}

function ChatArea({
  activeChat,
  messages,
  currentUserId,
  onSendMessage,
  hasMore = false,
  isLoadingMore = false,
  onLoadMore,
  onOpenRequests,
}: ChatAreaProps) {
  if (!activeChat) {
    return (
      <main className="flex-1 flex flex-col bg-gray-900 items-center justify-center">
        <div className="text-center">
          <p className="text-gray-500 text-lg mb-2">No chat selected</p>
          <p className="text-gray-600 text-sm">
            Select a conversation to start messaging
          </p>
        </div>
      </main>
    );
  }

  const isGroup = activeChat.type === "group";

  return (
    <main className="flex-1 flex flex-col bg-gray-900">
      <ChatHeader
        name={activeChat.name}
        avatarInitials={activeChat.avatarInitials}
        type={activeChat.type}
        isOnline={activeChat.isOnline}
        groupType={activeChat.groupType}
        isAdmin={activeChat.isAdmin}
        onOpenRequests={onOpenRequests}
      />
      <MessageList
        messages={messages}
        currentUserId={currentUserId}
        isGroup={isGroup}
        hasMore={hasMore}
        isLoadingMore={isLoadingMore}
        onLoadMore={onLoadMore}
      />
      <MessageInput onSend={onSendMessage} />
    </main>
  );
}

export default ChatArea;