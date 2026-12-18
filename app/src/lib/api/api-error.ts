export type ApiErrorCode =
  | 'unauthorized'
  | 'not_provisioned'
  | 'workspace_not_found'
  | 'invalid_workspace'
  | 'project_not_found'
  | 'validation_error'
  | 'http_error'
  | 'network_error';

export interface ApiErrorInit {
  status: number;
  code: ApiErrorCode;
  message: string;
  body?: unknown;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: ApiErrorCode;
  readonly body?: unknown;

  constructor({ status, code, message, body }: ApiErrorInit) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.body = body;
  }
}

export function isApiError(value: unknown): value is ApiError {
  return value instanceof ApiError;
}
