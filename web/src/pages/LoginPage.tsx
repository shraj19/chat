import { useNavigate, Link } from "react-router-dom";
import { useState, type ChangeEvent } from "react";
import Footer from "@/components/Footer";
import { loginSchema } from "@/lib/schemas";
import type { LoginSchemaType } from "@/lib/schemas";
import { useAuth } from "@/context/AuthContext";
import axios from "axios";

function LoginPage() {
  const navigate = useNavigate();
  const { login } = useAuth();

  const [formData, setFormData] = useState<LoginSchemaType>({
    username: "",
    password: "",
  });

  const [errors, setErrors] = useState<Partial<Record<keyof LoginSchemaType | "form", string>>>({});
  const [isLoading, setIsLoading] = useState(false);

  const handleChange = (e: ChangeEvent<HTMLInputElement>) => {
    const { name, value } = e.target;
    setFormData((prev) => ({ ...prev, [name]: value }));
  };

  const handleSubmit = async (e: React.SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();

    const result = loginSchema.safeParse(formData);

    if (!result.success) {
      const fieldErrors: Partial<Record<keyof LoginSchemaType, string>> = {};
      result.error.issues.forEach((err) => {
        const field = err.path[0] as keyof LoginSchemaType;
        fieldErrors[field] = err.message;
      });
      setErrors(fieldErrors);
      return;
    }

    setErrors({});
    setIsLoading(true);

    try {
      await login(formData.username, formData.password);
      navigate("/chat"); // Redirect to chat after successful login
    } catch (err) {
      if (axios.isAxiosError(err) && err.response?.data?.error) {
        setErrors({ form: err.response.data.error });
      } else {
        setErrors({ form: "Login failed. Please check your credentials." });
      }
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="min-h-screen bg-gray-900 text-white flex flex-col">
      {/* Header with logo */}
      <header className="p-4">
        <Link to="/" className="text-xl font-bold hover:text-gray-300">Relay</Link>
      </header>

      <main className="flex-1 flex items-center justify-center">
        <div className="bg-gray-800 p-8 rounded-lg w-full max-w-md">
          <h1 className="text-2xl font-bold mb-6 text-center">Welcome Back</h1>

          {/* OAuth buttons first */}
          <button className="w-full border border-gray-600 p-3 rounded flex items-center justify-center gap-2 hover:bg-gray-700 mb-4">
            <span>G</span>
            Continue with Google
          </button>

          {/* Divider */}
          <div className="flex items-center gap-4 my-6">
            <div className="flex-1 h-px bg-gray-600"></div>
            <span className="text-gray-400 text-sm">or</span>
            <div className="flex-1 h-px bg-gray-600"></div>
          </div>

          {/* Form error */}
          {errors.form && (
            <div className="bg-red-500/20 border border-red-500 text-red-400 p-3 rounded mb-4">
              {errors.form}
            </div>
          )}

          {/* Login form */}
          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <input
                name="username"
                type="text"
                placeholder="Username"
                value={formData.username}
                onChange={handleChange}
                disabled={isLoading}
                className="w-full p-3 rounded bg-gray-700 disabled:opacity-50"
              />
              {errors.username && <p className="text-red-400 text-sm mt-1">{errors.username}</p>}
            </div>

            <div>
              <input
                name="password"
                type="password"
                placeholder="Password"
                value={formData.password}
                onChange={handleChange}
                disabled={isLoading}
                className="w-full p-3 rounded bg-gray-700 disabled:opacity-50"
              />
              {errors.password && <p className="text-red-400 text-sm mt-1">{errors.password}</p>}
            </div>

            <button
              type="submit"
              disabled={isLoading}
              className="w-full bg-blue-500 hover:bg-blue-600 p-3 rounded disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {isLoading ? "Signing in..." : "Sign In"}
            </button>
          </form>

          <p className="text-center text-gray-400 mt-4">
            Don't have an account?{" "}
            <a
              onClick={() => navigate("/register")}
              className="text-blue-400 hover:text-blue-300 cursor-pointer"
            >
              Register
            </a>
          </p>
        </div>
      </main>
      <Footer />
    </div>
  );
}

export default LoginPage;
