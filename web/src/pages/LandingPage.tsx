import { Link } from "react-router-dom";
import Footer from "@/components/Footer";
import NavBar from "@/components/NavBar";

function LandingPage() {
  return (
    <div className="min-h-screen bg-gray-900 text-white flex flex-col">
      <NavBar />
      <main className="flex-1 flex items-center justify-center">
        <div className="text-center">
          <h1 className="text-5xl font-bold mb-4">Real-time messaging</h1>
          <p className="text-gray-400 mb-8">Connect with anyone, instantly</p>
          <Link
            to="/register"
            className="bg-blue-500 hover:bg-blue-600 px-8 py-3 rounded-lg"
          >
            Get Started
          </Link>
        </div>
      </main>
      <Footer />
    </div>
  );
}

export default LandingPage;
