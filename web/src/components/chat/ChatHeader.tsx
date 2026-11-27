import { MoreVertical } from "lucide-react";

interface ChatHeaderProps {
  name: string;
  avatarInitials: string;
  isOnline?: boolean;
}

function ChatHeader({ name, avatarInitials, isOnline = false }: ChatHeaderProps) {
  return (
    <div className="flex items-center justify-between px-4 py-3 bg-gray-800 border-b border-gray-700">
      <div className="flex items-center gap-3">
        <div className="w-10 h-10 rounded-full bg-linear-to-br from-green-500 to-teal-500 flex items-center justify-center font-semibold">
          {avatarInitials}
        </div>
        <div>
          <h3 className="font-medium">{name}</h3>
          <p className={`text-xs ${isOnline ? "text-green-400" : "text-gray-500"}`}>
            {isOnline ? "Online" : "Offline"}
          </p>
        </div>
      </div>
      <button className="p-2 hover:bg-gray-700 rounded-full transition">
        <MoreVertical size={20} />
      </button>
    </div>
  );
}

export default ChatHeader;
