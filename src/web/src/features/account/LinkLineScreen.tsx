'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSession, useStartLineLink } from '@/lib/api/queries';
import { browser } from '@/lib/browser';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Button, buttonClass } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { checkClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { Screen } from '@/components/ui/Screen';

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
    <Screen title={t('linkLine.title')}>
      {isResult(result) &&
        (result === 'linked' ? (
          <Notice tone="success" role="status">
            {t('linkLine.result.linked')}
          </Notice>
        ) : (
          <Notice tone="danger" role="alert">
            {t(`linkLine.result.${result}`)}
          </Notice>
        ))}
      {result === 'linked' ? (
        <Link href="/" className={buttonClass('primary')}>
          {t('linkLine.continue')}
        </Link>
      ) : (
        <>
          <Card>
            <p>{t('linkLine.why')}</p>
            {/* The label is the row's tap target, at least 44 px tall. */}
            <div className="flex items-start gap-3">
              <input
                id={consentId}
                type="checkbox"
                checked={consent}
                className={`${checkClass} mt-3`}
                onChange={(e) => {
                  setConsent(e.target.checked);
                }}
              />
              <label htmlFor={consentId} className="min-h-11 min-w-0 flex-1 py-2">
                {t('linkLine.consent')}
              </label>
            </div>
            <ErrorMessage error={start.error} />
            <Button
              disabled={!consent || start.isPending || start.isSuccess}
              className="w-full"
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
            </Button>
          </Card>
          <Link
            href="/"
            className="inline-flex min-h-11 items-center justify-center text-center font-medium text-primary underline"
          >
            {t('linkLine.skip')}
          </Link>
        </>
      )}
    </Screen>
  );
}
