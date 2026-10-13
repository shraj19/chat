import { Link } from "react-router-dom";

export default function NavBar() {
  return (
    <nav className="flex justify-between items-center p-4 bg-gray-900">
      {/* Logo */}
      <Link to="/" className="text-white text-xl font-bold">Relay</Link>
      {/* Navigation Links */}
      <div className="space-x-4">
        <Link to="/login" className="text-white hover:text-gray-400">
          Sign In
        </Link>
      </div>
    </nav>
  );
}
