import axios from "axios";

const api = axios.create({
  baseURL: "/api",
  withCredentials: true,
});

// Response types matching backend
export interface User {
  user_id: string;
  username: string;
  email: string;
  created_at?: string;
}

export interface LoginResponse extends User {
  status: string;
  expires_at: string;
}

export interface SignupResponse {
  user_id: string;
  username: string;
  email: string;
}

export const authApi = {
  login: (data: { username: string; password: string }) =>
    api.post<LoginResponse>("/login", data),

  register: (data: { username: string; email: string; password: string }) =>
    api.post<SignupResponse>("/signup", data),

  logout: () => api.post<{ status: string }>("/logout"),

  me: () => api.get<User>("/me"),
};

export default api;
