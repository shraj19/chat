import { Link } from "react-router-dom";
import { useAuth } from "@/context/AuthContext";

export default function NavBar() {
  const { user } = useAuth();

  return (
    <nav className="flex justify-between items-center p-4 bg-gray-900 sticky top-0 z-10">
      <Link to="/" className="text-white text-xl font-bold">Relay</Link>
      
      <div className="flex items-center gap-4">
        {user ? (
          <>
            <Link to="/chat" className="text-gray-400 hover:text-white">Chat</Link>
            <Link to="/profile" className="text-white hover:text-gray-400">{user.username}</Link>
          </>
        ) : (
          <Link to="/login" className="text-white hover:text-gray-400">Sign In</Link>
        )}
      </div>
    </nav>
  );
}
