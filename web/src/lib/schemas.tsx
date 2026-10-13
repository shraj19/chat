import { z } from "zod";

export const registerSchema = z.object(
    {
        username: z
        .string()
        .min(3, "Username must be at least 3 characters long")
        .max(15, "Username must be at most 15 characters long")
        .regex(/^[a-zA-Z0-9_]+$/, "Username can only contain letters, numbers, and underscores")
        .describe("The user's username"),

        email: z
        .string()
        .email("Please enter a valid email address")
        .describe("The user's email address"),
        
        password: z
        .string()
        .min(8, "Password must be at least 8 characters long")
        .max(20, "Password must be at most 20 characters long")
        .regex(/[A-Z]/, "Password must contain at least one uppercase letter")
        .regex(/[a-z]/, "Password must contain at least one lowercase letter")
        .regex(/[0-9]/, "Password must contain at least one number")
        .regex(/[^A-Za-z0-9]/, "Password must contain at least one special character")
        .describe("The user's password"),
        
        confirmPassword: z
        .string()
        .describe("The user's confirm password"),
    }
).refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
    path: ["confirmPassword"],
});

export type RegisterSchemaType = z.infer<typeof registerSchema>;

export const loginSchema = z.object({
  username: z
    .string()
    .min(1, "Username is required"),
  password: z
    .string()
    .min(1, "Password is required"),
});

export type LoginSchemaType = z.infer<typeof loginSchema>;