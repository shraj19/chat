import axios from "axios";

const errorMessages: Record<number, string> = {
  400: "Invalid request. Please check your input.",
  401: "Invalid credentials.",
  403: "You don't have permission to do this.",
  404: "Not found.",
  409: "This already exists.",
  429: "Too many attempts. Please wait a moment.",
  500: "Server error. Please try again later.",
  502: "Server is temporarily unavailable.",
  503: "Service unavailable. Please try again later.",
};

export function getErrorMessage(err: unknown, fallback: string): string {
  if (axios.isAxiosError(err)) {
    // Backend sent a custom message — use it first
    if (err.response?.data?.error) {
      return err.response.data.error;
    }
    // Use status code message
    const status = err.response?.status;
    if (status && errorMessages[status]) {
      return errorMessages[status];
    }
    // Network error
    if (err.code === "ERR_NETWORK") {
      return "Network error. Please check your connection.";
    }
  }
  return fallback;
}
