import { useState } from "react";
import { Search, X, MessageSquare, UserPlus } from "lucide-react";
import type { User } from "./types";

interface NewDMModalProps {
  open: boolean;
  onClose: () => void;
  onSearchUsers: (query: string) => void;
  results: User[];
  onStartDM: (userId: string) => void;
  onSendFriendRequest: (userId: string) => void;
}

function NewDMModal({
  open,
  onClose,
  onSearchUsers,
  results,
  onStartDM,
  onSendFriendRequest,
}: NewDMModalProps) {
  const [query, setQuery] = useState("");

  if (!open) return null;

  const handleChange = (value: string) => {
    setQuery(value);
    onSearchUsers(value);
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
      onClick={onClose}
    >
      <div
        className="w-full max-w-md bg-gray-800 rounded-xl border border-gray-700 shadow-xl flex flex-col max-h-[80vh]"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-4 py-3 border-b border-gray-700">
          <h3 className="font-semibold text-lg">New Message</h3>
          <button
            onClick={onClose}
            className="p-1.5 hover:bg-gray-700 rounded-full transition"
          >
            <X size={18} />
          </button>
        </div>

        {/* Search */}
        <div className="p-3 border-b border-gray-700">
          <div className="relative">
            <Search
              size={18}
              className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500"
            />
            <input
              type="text"
              value={query}
              onChange={(e) => handleChange(e.target.value)}
              placeholder="Search users..."
              className="w-full bg-gray-700 text-white pl-10 pr-4 py-2 rounded-lg text-sm focus:outline-none focus:ring-1 focus:ring-blue-500"
            />
          </div>
        </div>

        {/* Results */}
        <div className="flex-1 overflow-y-auto">
          {results.length === 0 ? (
            <p className="text-gray-500 text-sm text-center py-8">
              {query ? "No users found" : "Type to search for users"}
            </p>
          ) : (
            results.map((user) => (
              <div
                key={user.id}
                className="flex items-center gap-3 px-3 py-3 border-b border-gray-700/50"
              >
                <div className="w-10 h-10 rounded-full bg-linear-to-br from-blue-500 to-purple-500 flex items-center justify-center font-semibold shrink-0">
                  {user.avatarInitials ?? user.username.slice(0, 2).toUpperCase()}
                </div>
                <div className="flex-1 min-w-0">
                  <p className="font-medium truncate">{user.username}</p>
                  <p className="text-xs text-gray-500">
                    {user.isOnline ? "Online" : "Offline"}
                  </p>
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <button
                    onClick={() => onStartDM(user.id)}
                    className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-700 transition"
                  >
                    <MessageSquare size={14} />
                    Message
                  </button>
                  <button
                    onClick={() => onSendFriendRequest(user.id)}
                    className="flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg bg-gray-700 hover:bg-gray-600 transition"
                  >
                    <UserPlus size={14} />
                    Add Friend
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

export default NewDMModal;