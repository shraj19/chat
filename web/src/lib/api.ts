import axios from "axios";
import type {
  ApiDirectConversation,
  ApiFriendRequest,
  ApiGroup,
  ApiGroupJoinRequest,
  ApiGroupMember,
  ApiUser,
  LoginResponse,
  MessagePageResponse,
  SignupResponse,
} from "@/types/api";

const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || "/api",
  withCredentials: true,
});

// Central error + 401 session-expiry interceptor
api.interceptors.response.use(
  (response) => response,
  (error) => {
    const status = error.response?.status;
    const url: string = error.config?.url || "";

    if (status === 401 && !url.includes("/me") && !url.includes("/login")) {
      window.dispatchEvent(new Event("relay:unauthorized"));
    }

    const message =
      error.response?.data?.error || error.message || "Request failed";
    return Promise.reject(new Error(message));
  }
);

// --- Auth ---

export const authApi = {
  login: (data: { username: string; password: string }) =>
    api.post<LoginResponse>("/login", data).then((r) => r.data),

  register: (data: { username: string; email: string; password: string }) =>
    api.post<SignupResponse>("/signup", data).then((r) => r.data),

  logout: () => api.post<{ status: string }>("/logout").then((r) => r.data),

  me: () => api.get<ApiUser>("/me").then((r) => r.data),
};

// --- Direct Messages ---

export const dmApi = {
  list: () =>
    api.get<{ dms: ApiDirectConversation[] }>("/dm/list").then((r) => r.data.dms ?? []),

  create: (targetUserId: string) =>
    api
      .post<{ dm: ApiDirectConversation; created: boolean }>("/dm/create", {
        target_user_id: targetUserId,
      })
      .then((r) => r.data),

  messages: (dmId: string, cursor?: string, limit = 50) =>
    api
      .get<MessagePageResponse>(`/dm/${dmId}/messages`, {
        params: { limit, ...(cursor ? { cursor } : {}) },
      })
      .then((r) => r.data),
};

// --- Groups ---

export const groupApi = {
  list: () =>
    api.get<{ groups: ApiGroup[] }>("/group/list").then((r) => r.data.groups ?? []),

  publicGroups: () =>
    api.get<{ groups: ApiGroup[] }>("/group/public").then((r) => r.data.groups ?? []),

  create: (data: { name: string; description: string; type: "public" | "private" }) =>
    api
      .post<{ group: ApiGroup; created: boolean }>("/group/create", data)
      .then((r) => r.data),

  // Public groups return { member }, private groups return { request }
  join: (groupId: string) =>
    api
      .post<{ member?: ApiGroupMember; request?: ApiGroupJoinRequest }>(
        `/group/${groupId}/join`
      )
      .then((r) => r.data),

  messages: (groupId: string, cursor?: string, limit = 50) =>
    api
      .get<MessagePageResponse>(`/group/${groupId}/messages`, {
        params: { limit, ...(cursor ? { cursor } : {}) },
      })
      .then((r) => r.data),

  pendingRequests: (groupId: string) =>
    api
      .get<{ requests: ApiGroupJoinRequest[] }>(`/group/${groupId}/requests`)
      .then((r) => r.data.requests ?? []),

  approveRequest: (groupId: string, requestId: string) =>
    api
      .post<{ member: ApiGroupMember }>(
        `/group/${groupId}/requests/${requestId}/approve`
      )
      .then((r) => r.data.member),

  rejectRequest: (groupId: string, requestId: string) =>
    api
      .post<{ request: ApiGroupJoinRequest }>(
        `/group/${groupId}/requests/${requestId}/reject`
      )
      .then((r) => r.data.request),
};

// --- Friends ---

export const friendApi = {
  list: () =>
    api.get<{ friends: ApiUser[] }>("/friend/list").then((r) => r.data.friends ?? []),

  pending: () =>
    api
      .get<{ requests: ApiFriendRequest[] }>("/friend/pending")
      .then((r) => r.data.requests ?? []),

  request: (toUserId: string, source = "direct") =>
    api
      .post<{ request: ApiFriendRequest }>("/friend/request", {
        to_user_id: toUserId,
        source,
      })
      .then((r) => r.data.request),

  accept: (requestId: string) =>
    api
      .post<{ request: ApiFriendRequest }>(`/friend/${requestId}/accept`)
      .then((r) => r.data.request),

  reject: (requestId: string) =>
    api
      .post<{ request: ApiFriendRequest }>(`/friend/${requestId}/reject`)
      .then((r) => r.data.request),
};

// --- Users & Presence ---

export const userApi = {
  search: (query: string) =>
    api
      .get<{ users: ApiUser[] }>("/users/search", { params: { q: query } })
      .then((r) => r.data.users ?? []),

  presence: (userIds: string[]) =>
    api
      .get<{ online: Record<string, boolean> }>("/presence", {
        params: { ids: userIds.join(",") },
      })
      .then((r) => r.data.online ?? {}),
};

export default api;