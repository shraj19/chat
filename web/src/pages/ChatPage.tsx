import { useAuth } from "@/context/AuthContext";
import { useNavigate, Link } from "react-router-dom";

function ChatPage() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  const handleLogout = async () => {
    await logout();
    navigate("/");
  };

  return (
    <div className="min-h-screen bg-gray-900 text-white">
      <header className="flex justify-between items-center p-4 bg-gray-800 sticky top-0 z-10">
        <Link to="/" className="text-xl font-bold hover:text-gray-300">Relay</Link>
        <div className="flex items-center gap-4">
          <span className="text-gray-400">Welcome, {user?.username}</span>
          <button
            onClick={handleLogout}
            className="bg-red-500 hover:bg-red-600 px-4 py-2 rounded"
          >
            Logout
          </button>
        </div>
      </header>
      <main className="p-4">
        <p className="text-gray-400">Chat page coming soon...</p>
      </main>
    </div>
  );
}

export default ChatPage;
