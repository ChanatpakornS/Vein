'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSignInWithCode } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// FirstSignInScreen signs an invited person in, the first time, with their
// staff ID and the one-time code they were given; they then set a password
// (AC-09).
export function FirstSignInScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const signIn = useSignInWithCode();
  const [staffId, setStaffId] = useState('');
  const [code, setCode] = useState('');
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        signIn.mutate(
          { staffId, code },
          {
            onSuccess: () => {
              router.replace('/set-password');
            },
          },
        );
      }}
    >
      <h1 className="text-xl font-semibold">{t('firstSignIn.title')}</h1>
      <p>{t('firstSignIn.hint')}</p>
      <Field
        label={t('signIn.staffId')}
        value={staffId}
        onChange={setStaffId}
        autoComplete="username"
      />
      <Field
        label={t('firstSignIn.code')}
        value={code}
        onChange={setCode}
        autoComplete="one-time-code"
      />
      <ErrorMessage error={signIn.error} />
      <button
        type="submit"
        disabled={signIn.isPending}
        className="rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('firstSignIn.submit')}
      </button>
      <Link href="/sign-in" className="text-center underline">
        {t('firstSignIn.havePassword')}
      </Link>
    </form>
  );
}
