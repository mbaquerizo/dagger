import { z } from 'zod';

export const userSchema = z.object({
  id: z.number(),
  email: z.string(),
  name: z.string(),
  avatarUrl: z.string(),
});

export const workspaceSchema = z.object({
  id: z.number(),
  slug: z.string(),
  name: z.string(),
  role: z.string(),
});

export const projectSchema = z.object({
  id: z.number(),
  slug: z.string(),
  name: z.string(),
  role: z.string(),
  displayPrefix: z.string(),
});

export const sessionEnvelopeSchema = z.object({
  user: userSchema,
  workspace: workspaceSchema,
  projects: z.array(projectSchema),
});

export type SessionEnvelope = z.infer<typeof sessionEnvelopeSchema>;
