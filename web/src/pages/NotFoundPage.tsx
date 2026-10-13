import { Link } from "react-router-dom";

function NotFoundPage() {
  return (
    <div className="min-h-screen bg-gray-900 text-white flex flex-col items-center justify-center">
      <h1 className="text-9xl font-bold text-gray-700">404</h1>
      <p className="text-2xl mt-4">Page not found</p>
      <p className="text-gray-400 mt-2">The page you're looking for doesn't exist.</p>
      <Link
        to="/"
        className="mt-8 bg-blue-500 hover:bg-blue-600 px-6 py-3 rounded-lg"
      >
        Back to Home
      </Link>
    </div>
  );
}

export default NotFoundPage;
