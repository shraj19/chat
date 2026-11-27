import ChatHeader from "./ChatHeader";
import MessageList from "./MessageList";
import MessageInput from "./MessageInput";

// TODO: Replace with real types from API
interface Message {
  id: string;
  content: string;
  timestamp: string;
  senderId: string;
}

interface ActiveChat {
  id: string;
  name: string;
  avatarInitials: string;
  isOnline: boolean;
}

interface ChatAreaProps {
  activeChat: ActiveChat | null;
  messages: Message[];
  currentUserId: string;
  onSendMessage: (content: string) => void;
}

function ChatArea({ activeChat, messages, currentUserId, onSendMessage }: ChatAreaProps) {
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

  return (
    <main className="flex-1 flex flex-col bg-gray-900">
      <ChatHeader
        name={activeChat.name}
        avatarInitials={activeChat.avatarInitials}
        isOnline={activeChat.isOnline}
      />
      <MessageList messages={messages} currentUserId={currentUserId} />
      <MessageInput onSend={onSendMessage} />
    </main>
  );
}

export default ChatArea;
