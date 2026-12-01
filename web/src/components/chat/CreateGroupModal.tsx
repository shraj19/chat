import { useState } from "react";
import { X } from "lucide-react";
import type { CreateGroupInput, GroupType } from "./types";

interface CreateGroupModalProps {
  open: boolean;
  onClose: () => void;
  onCreateGroup: (input: CreateGroupInput) => void;
}

function CreateGroupModal({ open, onClose, onCreateGroup }: CreateGroupModalProps) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [type, setType] = useState<GroupType>("private");

  if (!open) return null;

  const canSubmit = name.trim().length > 0;

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    onCreateGroup({
      name: name.trim(),
      description: description.trim(),
      type,
    });
    setName("");
    setDescription("");
    setType("private");
    onClose();
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
      onClick={onClose}
    >
      <form
        onSubmit={handleSubmit}
        className="w-full max-w-md bg-gray-800 rounded-xl border border-gray-700 shadow-xl"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-4 py-3 border-b border-gray-700">
          <h3 className="font-semibold text-lg">Create Group</h3>
          <button
            type="button"
            onClick={onClose}
            className="p-1.5 hover:bg-gray-700 rounded-full transition"
          >
            <X size={18} />
          </button>
        </div>

        {/* Body */}
        <div className="p-4 space-y-4">
          <div>
            <label className="block text-sm text-gray-400 mb-1">Name</label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Group name"
              className="w-full bg-gray-700 text-white px-3 py-2 rounded-lg text-sm focus:outline-none focus:ring-1 focus:ring-blue-500"
            />
          </div>

          <div>
            <label className="block text-sm text-gray-400 mb-1">Description</label>
            <textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="What is this group about?"
              rows={3}
              className="w-full bg-gray-700 text-white px-3 py-2 rounded-lg text-sm focus:outline-none focus:ring-1 focus:ring-blue-500 resize-none"
            />
          </div>

          <div>
            <label className="block text-sm text-gray-400 mb-1">Type</label>
            <div className="flex bg-gray-700 rounded-lg p-1">
              <button
                type="button"
                onClick={() => setType("public")}
                className={`flex-1 text-sm py-1.5 rounded-md transition ${
                  type === "public"
                    ? "bg-gray-900 text-white font-medium"
                    : "text-gray-400 hover:text-white"
                }`}
              >
                Public
              </button>
              <button
                type="button"
                onClick={() => setType("private")}
                className={`flex-1 text-sm py-1.5 rounded-md transition ${
                  type === "private"
                    ? "bg-gray-900 text-white font-medium"
                    : "text-gray-400 hover:text-white"
                }`}
              >
                Private
              </button>
            </div>
            <p className="text-xs text-gray-500 mt-1.5">
              {type === "public"
                ? "Anyone can discover and join this group."
                : "Only invited members can join this group."}
            </p>
          </div>
        </div>

        {/* Footer */}
        <div className="flex justify-end gap-2 px-4 py-3 border-t border-gray-700">
          <button
            type="button"
            onClick={onClose}
            className="px-4 py-2 rounded-lg bg-gray-700 hover:bg-gray-600 text-sm transition"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={!canSubmit}
            className="px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-700 text-sm transition disabled:opacity-50 disabled:cursor-not-allowed"
          >
            Create
          </button>
        </div>
      </form>
    </div>
  );
}

export default CreateGroupModal;