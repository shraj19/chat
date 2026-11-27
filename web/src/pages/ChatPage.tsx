import { useState } from "react";
import { useAuth } from "@/context/AuthContext";
import { useNavigate, Link } from "react-router-dom";
import { ChatSidebar, ChatArea } from "@/components/chat";

// TODO: Replace with real types from API
interface Conversation {
  id: string;
  name: string;
  lastMessage: string;
  timestamp: string;
  avatarInitials: string;
  isOnline: boolean;
}

interface Message {
  id: string;
  content: string;
  timestamp: string;
  senderId: string;
}

// Mock data for development - remove when connecting to API
const MOCK_CONVERSATIONS: Conversation[] = [
  {
    id: "1",
    name: "Alice",
    lastMessage: "Hey, how's it going?",
    timestamp: "12:30 PM",
    avatarInitials: "AL",
    isOnline: true,
  },
  {
    id: "2",
    name: "Bob",
    lastMessage: "See you tomorrow!",
    timestamp: "11:45 AM",
    avatarInitials: "BO",
    isOnline: false,
  },
  {
    id: "3",
    name: "Charlie",
    lastMessage: "Thanks for the help 🙏",
    timestamp: "Yesterday",
    avatarInitials: "CH",
    isOnline: true,
  },
];

const MOCK_MESSAGES: Record<string, Message[]> = {
  "1": [
    { id: "m1", content: "Hey, how's it going?", timestamp: "12:30 PM", senderId: "1" },
    { id: "m2", content: "Good! Working on Relay 🚀", timestamp: "12:31 PM", senderId: "me" },
    { id: "m3", content: "Nice! The new design looks great.", timestamp: "12:32 PM", senderId: "1" },
  ],
  "2": [
    { id: "m4", content: "Are we still meeting tomorrow?", timestamp: "11:40 AM", senderId: "me" },
    { id: "m5", content: "See you tomorrow!", timestamp: "11:45 AM", senderId: "2" },
  ],
  "3": [
    { id: "m6", content: "Thanks for the help 🙏", timestamp: "Yesterday", senderId: "3" },
  ],
};

function ChatPage() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  // TODO: Replace with real state management (your task)
  const [selectedConversationId, setSelectedConversationId] = useState<string | null>(null);
  const [conversations] = useState<Conversation[]>(MOCK_CONVERSATIONS);
  const [messages, setMessages] = useState<Record<string, Message[]>>(MOCK_MESSAGES);

  const handleLogout = async () => {
    await logout();
    navigate("/");
  };

  const activeChat = selectedConversationId
    ? conversations.find((c) => c.id === selectedConversationId) || null
    : null;

  const activeMessages = selectedConversationId
    ? messages[selectedConversationId] || []
    : [];

  const handleSendMessage = (content: string) => {
    if (!selectedConversationId) return;

    // TODO: Send to API/WebSocket (your task)
    const newMessage: Message = {
      id: `m${Date.now()}`,
      content,
      timestamp: new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
      senderId: "me",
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
          conversations={conversations}
          selectedId={selectedConversationId}
          onSelect={setSelectedConversationId}
        />
        <ChatArea
          activeChat={activeChat}
          messages={activeMessages}
          currentUserId="me"
          onSendMessage={handleSendMessage}
        />
      </div>
    </div>
  );
}

export default ChatPage;
