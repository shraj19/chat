import { MoreVertical, Users, Inbox } from "lucide-react";
import type { ConversationType, GroupType } from "./types";

interface ChatHeaderProps {
  name: string;
  avatarInitials: string;
  type: ConversationType;
  /** DM only. */
  isOnline?: boolean;
  /** Group only. */
  groupType?: GroupType;
  /** Group only: whether the current user is an admin. */
  isAdmin?: boolean;
  /** Group admin only: opens the RequestsPanel. */
  onOpenRequests?: () => void;
}

function ChatHeader({
  name,
  avatarInitials,
  type,
  isOnline = false,
  groupType,
  isAdmin = false,
  onOpenRequests,
}: ChatHeaderProps) {
  const isGroup = type === "group";

  return (
    <div className="flex items-center justify-between px-4 py-3 bg-gray-800 border-b border-gray-700">
      <div className="flex items-center gap-3 min-w-0">
        <div className="w-10 h-10 rounded-full bg-linear-to-br from-green-500 to-teal-500 flex items-center justify-center font-semibold shrink-0">
          {isGroup ? <Users size={18} /> : avatarInitials}
        </div>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h3 className="font-medium truncate">{name}</h3>
            {isGroup && groupType && (
              <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded bg-gray-600 text-gray-300 shrink-0">
                {groupType}
              </span>
            )}
          </div>
          {!isGroup && (
            <p className={`text-xs ${isOnline ? "text-green-400" : "text-gray-500"}`}>
              {isOnline ? "Online" : "Offline"}
            </p>
          )}
          {isGroup && (
            <p className="text-xs text-gray-500">
              {isAdmin ? "Admin" : "Member"}
            </p>
          )}
        </div>
      </div>

      <div className="flex items-center gap-1">
        {isGroup && isAdmin && onOpenRequests && (
          <button
            onClick={onOpenRequests}
            className="p-2 hover:bg-gray-700 rounded-full transition"
            aria-label="Requests"
          >
            <Inbox size={20} />
          </button>
        )}
        <button className="p-2 hover:bg-gray-700 rounded-full transition">
          <MoreVertical size={20} />
        </button>
      </div>
    </div>
  );
}

export default ChatHeader;