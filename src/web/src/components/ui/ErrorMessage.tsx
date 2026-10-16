'use client';

import type { TFunction } from 'i18next';
import type { Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '@/lib/api/client';

// ErrorMessage shows a refusal in the reader's language: an API error by its
// code and parameters, anything else as a general failure. It can take focus,
// so a screen can move focus to it after a failed submit; id lets a field
// name it in aria-describedby. A screen whose words for a code differ
// from the general ones gives scope: scope.<code> is then read before
// error.<code>. Buddhist-era dates are Plan 5's (AC-11).
export function ErrorMessage({
  error,
  id,
  ref,
  scope,
}: {
  error: unknown;
  id?: string;
  ref?: Ref<HTMLParagraphElement>;
  scope?: string;
}) {
  const { t, i18n } = useTranslation();
  if (!error) {
    return null;
  }
  let text = t('error.unknown');
  if (error instanceof ApiError && error.code === 'locked') {
    text = lockText(t, i18n.language, error.params.until);
  } else if (error instanceof ApiError) {
    const key = [`${scope ?? 'error'}.${error.code}`, `error.${error.code}`].find((k) =>
      i18n.exists(k),
    );
    if (key) {
      text = t(key, { ...error.params, ...contextOf(error) });
    }
  }
  return (
    <p id={id} ref={ref} tabIndex={-1} role="alert" className="font-medium text-danger">
      {text}
    </p>
  );
}

// contextOf picks the variant of error's text its parameters call for: a
// roster file's header cell that should be empty, rather than hold a day's
// number, reads error.roster_header_invalid_empty.
function contextOf(error: ApiError): { context?: string } {
  const { want } = error.params;
  if (error.code === 'roster_header_invalid' && !(typeof want === 'number' && want > 0)) {
    return { context: 'empty' };
  }
  return {};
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
