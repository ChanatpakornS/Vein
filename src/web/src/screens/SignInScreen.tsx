'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSignIn } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// SignInScreen signs a person in with their staff ID and password.
export function SignInScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const signIn = useSignIn();
  const [staffId, setStaffId] = useState('');
  const [password, setPassword] = useState('');
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        signIn.mutate(
          { staffId, password },
          {
            onSuccess: (session) => {
              router.replace(session.passwordSet ? '/' : '/set-password');
            },
          },
        );
      }}
    >
      <h1 className="text-xl font-semibold">{t('signIn.title')}</h1>
      <Field
        label={t('signIn.staffId')}
        value={staffId}
        onChange={setStaffId}
        autoComplete="username"
      />
      <Field
        label={t('signIn.password')}
        type="password"
        value={password}
        onChange={setPassword}
        autoComplete="current-password"
      />
      <ErrorMessage error={signIn.error} />
      <button
        type="submit"
        disabled={signIn.isPending}
        className="rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('signIn.submit')}
      </button>
      <Link href="/first-sign-in" className="text-center underline">
        {t('signIn.firstTime')}
      </Link>
    </form>
  );
}
