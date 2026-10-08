'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';
import { useSignIn } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { useFocusOnError } from '../components/useFocusOnError';

// SignInScreen signs a person in with their staff ID and password. Once
// signed in the form stays disabled until the next screen opens.
export function SignInScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const signIn = useSignIn();
  const [staffId, setStaffId] = useState('');
  const [password, setPassword] = useState('');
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
          { staffId, password },
          {
            onSuccess: (session) => {
              router.replace(session.passwordSet ? '/' : '/set-password');
            },
            onError: () => {
              sending.current = false;
            },
          },
        );
      }}
    >
      <h1 className="text-xl font-semibold">{t('signIn.title')}</h1>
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
          label={t('signIn.password')}
          type="password"
          value={password}
          onChange={setPassword}
          autoComplete="current-password"
          invalid={refused}
          errorId={errorId}
        />
        <ErrorMessage id={errorId} ref={alertRef} error={signIn.error} />
        <button type="submit" className="rounded bg-slate-800 px-4 py-2 text-white">
          {t('signIn.submit')}
        </button>
      </fieldset>
      <Link href="/first-sign-in" className="text-center underline">
        {t('signIn.firstTime')}
      </Link>
    </form>
  );
}
