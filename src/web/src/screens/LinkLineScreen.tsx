'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSession, useStartLineLink } from '../api/queries';
import { browser } from '../browser';
import { ErrorMessage } from '../components/ErrorMessage';

// The results the LINE callback sends the person back with
// (/link-line?result=…, internal/httpapi/line.go).
const results = ['linked', 'cancelled', 'taken', 'failed'] as const;
type Result = (typeof results)[number];

function isResult(value: string | null): value is Result {
  return results.some((r) => r === value);
}

// LinkLineScreen asks the person to link LINE, which needs their explicit
// consent: the button works only once they tick the box (AC-09). They may
// skip it for now. When LINE sends them back, it says how it went; the
// address alone cannot say LINE is linked when the session says it is not.
// Once linking starts the button stays disabled, so a second tap cannot
// start a second link. It reads the query string, so its page wraps it in
// <Suspense>.
export function LinkLineScreen() {
  const { t } = useTranslation();
  const asked = useSearchParams().get('result');
  const session = useSession();
  const start = useStartLineLink();
  const [consent, setConsent] = useState(false);
  const starting = useRef(false);
  const consentId = useId();
  const result: string | null =
    asked === 'linked' && session.data?.lineLinked === false ? 'failed' : asked;
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">{t('linkLine.title')}</h1>
      {isResult(result) &&
        (result === 'linked' ? (
          <p role="status" className="text-success">
            {t('linkLine.result.linked')}
          </p>
        ) : (
          <p role="alert" className="text-danger">
            {t(`linkLine.result.${result}`)}
          </p>
        ))}
      {result === 'linked' ? (
        <Link
          href="/"
          className="rounded bg-primary px-4 py-2 text-center text-primary-foreground hover:bg-primary-hover"
        >
          {t('linkLine.continue')}
        </Link>
      ) : (
        <>
          <p>{t('linkLine.why')}</p>
          <div className="flex items-start gap-2">
            <input
              id={consentId}
              type="checkbox"
              checked={consent}
              className="mt-1"
              onChange={(e) => {
                setConsent(e.target.checked);
              }}
            />
            <label htmlFor={consentId}>{t('linkLine.consent')}</label>
          </div>
          <ErrorMessage error={start.error} />
          <button
            type="button"
            disabled={!consent || start.isPending || start.isSuccess}
            className="rounded bg-primary px-4 py-2 text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
            onClick={() => {
              if (starting.current) {
                return;
              }
              starting.current = true;
              start.mutate(undefined, {
                onSuccess: ({ authorizeUrl }) => {
                  browser.assign(authorizeUrl);
                },
                onError: () => {
                  starting.current = false;
                },
              });
            }}
          >
            {t('linkLine.submit')}
          </button>
          <Link href="/" className="text-center underline">
            {t('linkLine.skip')}
          </Link>
        </>
      )}
    </section>
  );
}
