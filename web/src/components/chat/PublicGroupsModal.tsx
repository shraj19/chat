import { X, Users } from "lucide-react";
import type { PublicGroup } from "./types";

interface PublicGroupsModalProps {
  open: boolean;
  onClose: () => void;
  groups: PublicGroup[];
  onJoinGroup: (groupId: string) => void;
}

function PublicGroupsModal({ open, onClose, groups, onJoinGroup }: PublicGroupsModalProps) {
  if (!open) return null;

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
          <h3 className="font-semibold text-lg">Explore Public Groups</h3>
          <button
            onClick={onClose}
            className="p-1.5 hover:bg-gray-700 rounded-full transition"
          >
            <X size={18} />
          </button>
        </div>

        {/* List */}
        <div className="flex-1 overflow-y-auto">
          {groups.length === 0 ? (
            <p className="text-gray-500 text-sm text-center py-8">
              No public groups available
            </p>
          ) : (
            groups.map((group) => (
              <div
                key={group.id}
                className="flex items-center gap-3 px-3 py-3 border-b border-gray-700/50"
              >
                <div className="w-11 h-11 rounded-full bg-linear-to-br from-purple-500 to-pink-500 flex items-center justify-center shrink-0">
                  {group.avatarInitials ? (
                    <span className="font-semibold text-sm">{group.avatarInitials}</span>
                  ) : (
                    <Users size={18} />
                  )}
                </div>
                <div className="flex-1 min-w-0">
                  <p className="font-medium truncate">{group.name}</p>
                  <p className="text-xs text-gray-400 truncate">{group.description}</p>
                  <p className="text-xs text-gray-500 mt-0.5">
                    {group.memberCount} members
                  </p>
                </div>
                <button
                  onClick={() => onJoinGroup(group.id)}
                  className="shrink-0 text-xs px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-700 transition"
                >
                  Join
                </button>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

export default PublicGroupsModal;