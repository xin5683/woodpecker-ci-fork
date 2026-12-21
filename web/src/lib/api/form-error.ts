import { ApiRequestError } from '~/lib/api/client';

export interface ApiFormError<Field extends string> {
  field?: Field;
  message: string;
  status?: number;
}

// Places a failed save on the form field it is about, going by the sentinel text the
// server puts in its message. Anything unmatched stays a form-level error.
export function apiFormError<Field extends string>(
  error: unknown,
  fields: Partial<Record<Field, string>>,
  conflictField?: Field,
): ApiFormError<Field> {
  const message = error instanceof Error ? error.message : String(error);
  const status = error instanceof ApiRequestError ? error.status : undefined;
  if (status === 409 && conflictField !== undefined) {
    return { field: conflictField, message, status };
  }

  const field = (Object.keys(fields) as Field[]).find((name) => {
    const marker = fields[name];
    return marker !== undefined && message.includes(marker);
  });
  return { field, message, status };
}
