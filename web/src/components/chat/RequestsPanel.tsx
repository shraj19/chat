import { X, Check, UserPlus, Users } from "lucide-react";
import type { FriendRequest, GroupJoinRequest } from "./types";

interface RequestsPanelProps {
  open: boolean;
  onClose: () => void;
  friendRequests: FriendRequest[];
  onAcceptFriendRequest: (requestId: string) => void;
  onRejectFriendRequest: (requestId: string) => void;
  /** Only provided when the current user is an admin of the active group. */
  groupJoinRequests?: GroupJoinRequest[];
  onApproveGroupJoin?: (requestId: string) => void;
  onRejectGroupJoin?: (requestId: string) => void;
}

function RequestsPanel({
  open,
  onClose,
  friendRequests,
  onAcceptFriendRequest,
  onRejectFriendRequest,
  groupJoinRequests,
  onApproveGroupJoin,
  onRejectGroupJoin,
}: RequestsPanelProps) {
  if (!open) return null;

  const hasGroupSection = Boolean(groupJoinRequests && groupJoinRequests.length > 0);
  const isEmpty = friendRequests.length === 0 && !hasGroupSection;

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
          <h3 className="font-semibold text-lg">Requests</h3>
          <button
            onClick={onClose}
            className="p-1.5 hover:bg-gray-700 rounded-full transition"
          >
            <X size={18} />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto">
          {isEmpty && (
            <p className="text-gray-500 text-sm text-center py-8">
              No pending requests
            </p>
          )}

          {/* Friend requests */}
          {friendRequests.length > 0 && (
            <div>
              <div className="flex items-center gap-2 px-4 py-2 bg-gray-900/40 text-xs uppercase tracking-wide text-gray-400">
                <UserPlus size={14} />
                Friend Requests
              </div>
              {friendRequests.map((req) => (
                <div
                  key={req.id}
                  className="flex items-center gap-3 px-3 py-3 border-b border-gray-700/50"
                >
                  <div className="w-10 h-10 rounded-full bg-linear-to-br from-blue-500 to-purple-500 flex items-center justify-center font-semibold shrink-0">
                    {req.avatarInitials ?? req.username.slice(0, 2).toUpperCase()}
                  </div>
                  <div className="flex-1 min-w-0">
                    <p className="font-medium truncate">{req.username}</p>
                    <p className="text-xs text-gray-500">Wants to be your friend</p>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <button
                      onClick={() => onAcceptFriendRequest(req.id)}
                      className="p-1.5 rounded-lg bg-green-600 hover:bg-green-700 transition"
                      aria-label="Accept"
                    >
                      <Check size={16} />
                    </button>
                    <button
                      onClick={() => onRejectFriendRequest(req.id)}
                      className="p-1.5 rounded-lg bg-gray-700 hover:bg-gray-600 transition"
                      aria-label="Reject"
                    >
                      <X size={16} />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}

          {/* Group join requests (admin only) */}
          {hasGroupSection && (
            <div>
              <div className="flex items-center gap-2 px-4 py-2 bg-gray-900/40 text-xs uppercase tracking-wide text-gray-400">
                <Users size={14} />
                Group Join Requests
              </div>
              {groupJoinRequests!.map((req) => (
                <div
                  key={req.id}
                  className="flex items-center gap-3 px-3 py-3 border-b border-gray-700/50"
                >
                  <div className="w-10 h-10 rounded-full bg-linear-to-br from-green-500 to-teal-500 flex items-center justify-center font-semibold shrink-0">
                    {req.avatarInitials ?? req.username.slice(0, 2).toUpperCase()}
                  </div>
                  <div className="flex-1 min-w-0">
                    <p className="font-medium truncate">{req.username}</p>
                    <p className="text-xs text-gray-500">Wants to join the group</p>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <button
                      onClick={() => onApproveGroupJoin?.(req.id)}
                      className="p-1.5 rounded-lg bg-green-600 hover:bg-green-700 transition"
                      aria-label="Approve"
                    >
                      <Check size={16} />
                    </button>
                    <button
                      onClick={() => onRejectGroupJoin?.(req.id)}
                      className="p-1.5 rounded-lg bg-gray-700 hover:bg-gray-600 transition"
                      aria-label="Reject"
                    >
                      <X size={16} />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

export default RequestsPanel;