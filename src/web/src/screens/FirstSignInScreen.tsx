'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';
import { useSignInWithCode } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { useFocusOnError } from '../components/useFocusOnError';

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
      className="flex flex-col gap-4"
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
      <h1 className="text-xl font-semibold">{t('firstSignIn.title')}</h1>
      <p>{t('firstSignIn.hint')}</p>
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
        <button type="submit" className="rounded bg-slate-800 px-4 py-2 text-white">
          {t('firstSignIn.submit')}
        </button>
      </fieldset>
      <Link href="/sign-in" className="text-center underline">
        {t('firstSignIn.havePassword')}
      </Link>
    </form>
  );
}
