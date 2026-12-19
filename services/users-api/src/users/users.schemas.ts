import { z } from 'zod';

export const createUserSchema = z.object({
  name: z.string().trim().min(1).max(200),
  // Stored lowercase: the unique index is on lower(email), this keeps the data consistent.
  email: z.email().trim().toLowerCase().max(320),
  password: z.string().min(8).max(128),
});

export type CreateUser = z.infer<typeof createUserSchema>;
