'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '@/lib/api/client';
import { useSignInWithCode } from '@/lib/api/queries';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { buttonClass } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { useFocusOnError } from '@/lib/useFocusOnError';

// FirstSignInScreen signs an invited person in, the first time, with their
// staff ID and the one-time code they were given; they then set a password
// (AC-09). Once the code is accepted the form stays disabled, so a second
// tap cannot resend a code that is now used.
export function FirstSignInScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const signIn = useSignInWithCode();
  const [staffId, setStaffId] = useState('');
  const [code, setCode] = useState('');
  const sending = useRef(false);
  const staffIdRef = useRef<HTMLInputElement>(null);
  const alertRef = useRef<HTMLParagraphElement>(null);
  const errorId = useId();
  const refused = signIn.error instanceof ApiError && signIn.error.code === 'invalid_credentials';
  useFocusOnError(signIn.error, () => (refused ? staffIdRef.current : alertRef.current));
  return (
    <form
      className="mx-auto flex w-full max-w-sm flex-col gap-5 sm:pt-8"
      onSubmit={(e) => {
        e.preventDefault();
        if (sending.current) {
          return;
        }
        sending.current = true;
        signIn.mutate(
          { staffId, code },
          {
            onSuccess: () => {
              router.replace('/set-password');
            },
            onError: () => {
              sending.current = false;
            },
          },
        );
      }}
    >
      <h1 className="text-2xl font-semibold">{t('firstSignIn.title')}</h1>
      <p>{t('firstSignIn.hint')}</p>
      <Card>
        <fieldset
          disabled={signIn.isPending || signIn.isSuccess}
          className="flex min-w-0 flex-col gap-4"
        >
          <Field
            ref={staffIdRef}
            label={t('signIn.staffId')}
            value={staffId}
            onChange={setStaffId}
            autoComplete="username"
            invalid={refused}
            errorId={errorId}
          />
          <Field
            label={t('firstSignIn.code')}
            value={code}
            onChange={setCode}
            autoComplete="one-time-code"
            invalid={refused}
            errorId={errorId}
          />
          <ErrorMessage id={errorId} ref={alertRef} error={signIn.error} />
          <button type="submit" className={buttonClass('primary', 'w-full')}>
            {t('firstSignIn.submit')}
          </button>
        </fieldset>
      </Card>
      <Link
        href="/sign-in"
        className="inline-flex min-h-11 items-center justify-center text-center font-medium text-primary underline"
      >
        {t('firstSignIn.havePassword')}
      </Link>
    </form>
  );
}
