import { queryOptions } from '@tanstack/react-query';
import { isApiError } from './api-error';
import { apiFetch } from './api-fetch';
import { type SessionEnvelope, sessionEnvelopeSchema } from './schemas';

export const sessionQueryKey = ['session'] as const;

export async function bootstrapSession(): Promise<SessionEnvelope> {
  try {
    return await apiFetch('/api/v1/me', {
      method: 'GET',
      schema: sessionEnvelopeSchema,
    });
  } catch (error) {
    if (
      isApiError(error) &&
      error.status === 404 &&
      error.code === 'not_provisioned'
    ) {
      return apiFetch('/api/v1/session', {
        method: 'POST',
        schema: sessionEnvelopeSchema,
      });
    }

    throw error;
  }
}

export const sessionQueryOptions = queryOptions({
  queryKey: sessionQueryKey,
  queryFn: bootstrapSession,
  staleTime: 60_000,
  retry: (failureCount, error) =>
    failureCount < 1 && (!isApiError(error) || error.status >= 500),
});
