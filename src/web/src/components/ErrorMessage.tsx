'use client';

import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';

// ErrorMessage shows a refusal in the reader's language: an API error by its
// code and parameters, anything else as a general failure. A lock's end
// time is shown as a local time; Buddhist-era dates are Plan 5's (AC-11).
export function ErrorMessage({ error }: { error: unknown }) {
  const { t, i18n } = useTranslation();
  if (!error) {
    return null;
  }
  let text = t('error.unknown');
  if (error instanceof ApiError && i18n.exists(`error.${error.code}`)) {
    const params: Record<string, unknown> = { ...error.params };
    if (typeof params.until === 'string') {
      params.time = new Date(params.until).toLocaleTimeString(i18n.language, {
        hour: '2-digit',
        minute: '2-digit',
      });
    }
    text = t(`error.${error.code}`, params);
  }
  return (
    <p role="alert" className="text-red-700">
      {text}
    </p>
  );
}
