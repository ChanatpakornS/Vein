'use client';

import type { TFunction } from 'i18next';
import type { Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';

// ErrorMessage shows a refusal in the reader's language: an API error by its
// code and parameters, anything else as a general failure. It can take focus,
// so a screen can move focus to it after a failed submit; id lets a field
// name it in aria-describedby. Buddhist-era dates are Plan 5's (AC-11).
export function ErrorMessage({
  error,
  id,
  ref,
}: {
  error: unknown;
  id?: string;
  ref?: Ref<HTMLParagraphElement>;
}) {
  const { t, i18n } = useTranslation();
  if (!error) {
    return null;
  }
  let text = t('error.unknown');
  if (error instanceof ApiError && error.code === 'locked') {
    text = lockText(t, i18n.language, error.params.until);
  } else if (error instanceof ApiError && i18n.exists(`error.${error.code}`)) {
    text = t(`error.${error.code}`, error.params);
  }
  return (
    <p id={id} ref={ref} tabIndex={-1} role="alert" className="text-red-700">
      {text}
    </p>
  );
}

// lockText says when a lock ends: the local time when it ends today, the
// time and date when it ends another day, and "later" when the server gave
// no time that can be read.
function lockText(t: TFunction, language: string, until: unknown): string {
  const end = typeof until === 'string' ? new Date(until) : null;
  if (!end || Number.isNaN(end.getTime())) {
    return t('lock.later');
  }
  const time = end.toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit' });
  if (end.toDateString() === new Date().toDateString()) {
    return t('error.locked', { time });
  }
  const date = end.toLocaleDateString(language, { day: 'numeric', month: 'long' });
  return t('lock.onDate', { time, date });
}
