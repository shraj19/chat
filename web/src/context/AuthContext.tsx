import {
  createContext,
  useContext,
  useState,
  useEffect,
  type ReactNode,
} from "react";
import { authApi } from "@/lib/api";
import type { ApiUser } from "@/types/api";

interface AuthContextType {
  user: ApiUser | null;
  isLoading: boolean;
  login: (username: string, password: string) => Promise<void>;
  register: (username: string, email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextType | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<ApiUser | null>(null);
  const [isLoading, setIsLoading] = useState(true);

  // Check if user is logged in on mount
  useEffect(() => {
    authApi
      .me()
      .then((me) => setUser({ ...me, id: me.id || me.user_id || "" }))
      .catch(() => setUser(null))
      .finally(() => setIsLoading(false));
  }, []);

  // Clear session state if any API call returns 401
  useEffect(() => {
    const handleUnauthorized = () => setUser(null);
    window.addEventListener("relay:unauthorized", handleUnauthorized);
    return () =>
      window.removeEventListener("relay:unauthorized", handleUnauthorized);
  }, []);

  const login = async (username: string, password: string) => {
    const res = await authApi.login({ username, password });
    setUser({
      id: res.user_id,
      user_id: res.user_id,
      username: res.username,
      email: res.email,
    });
  };

  const register = async (username: string, email: string, password: string) => {
    await authApi.register({ username, email, password });
    await login(username, password);
  };

  const logout = async () => {
    await authApi.logout();
    setUser(null);
  };

  return (
    <AuthContext.Provider value={{ user, isLoading, login, register, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error("useAuth must be used within AuthProvider");
  }
  return context;
}