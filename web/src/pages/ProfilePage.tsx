import { useAuth } from "@/context/AuthContext";
import { Link } from "react-router-dom";
import Footer from "@/components/Footer";

function ProfilePage() {
  const { user, logout } = useAuth();

  return (
    <div className="min-h-screen bg-gray-900 text-white flex flex-col">
      <header className="p-4 sticky top-0 bg-gray-900 z-10 flex justify-between items-center">
        <Link to="/" className="text-xl font-bold hover:text-gray-300">
          Relay
        </Link>
        <div className="flex items-center gap-4">
          <Link to="/chat" className="text-gray-400 hover:text-white">
            Chat
          </Link>
          <button
            onClick={logout}
            className="text-red-400 hover:text-red-300"
          >
            Logout
          </button>
        </div>
      </header>

      <main className="flex-1 flex items-center justify-center">
        <div className="bg-gray-800 p-8 rounded-lg w-full max-w-md">
          <h1 className="text-2xl font-bold mb-6 text-center">Profile</h1>

          <div className="space-y-4">
            <div>
              <label className="text-gray-400 text-sm">Username</label>
              <p className="text-lg">{user?.username}</p>
            </div>

            <div>
              <label className="text-gray-400 text-sm">Email</label>
              <p className="text-lg">{user?.email}</p>
            </div>
          </div>
        </div>
      </main>

      <Footer />
    </div>
  );
}

export default ProfilePage;
