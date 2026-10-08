'use client';

import { useRouter } from 'next/navigation';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSession, useSetPassword } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// MIN_PASSWORD_LENGTH is the server's rule (auth.MinPasswordLength), shown as
// a hint; the server is the one that enforces it.
const MIN_PASSWORD_LENGTH = 8;

// SetPasswordScreen sets the person's password: right after a first
// sign-in, with no current password, or later, with it. Then a person
// without LINE linked is asked to link it (AC-09).
export function SetPasswordScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const session = useSession();
  const setPassword = useSetPassword();
  const [current, setCurrent] = useState('');
  const [password, setNew] = useState('');
  const [confirm, setConfirm] = useState('');
  const [mismatch, setMismatch] = useState(false);
  const signedOut = session.data === null;
  useEffect(() => {
    if (signedOut) {
      router.replace('/sign-in');
    }
  }, [router, signedOut]);
  if (!session.data) {
    return <p>{t('app.loading')}</p>;
  }
  const needsCurrent = session.data.passwordSet;
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (password !== confirm) {
          setMismatch(true);
          return;
        }
        setMismatch(false);
        setPassword.mutate(needsCurrent ? { currentPassword: current, password } : { password }, {
          onSuccess: (s) => {
            router.replace(s.lineLinked ? '/' : '/link-line');
          },
        });
      }}
    >
      <h1 className="text-xl font-semibold">{t('setPassword.title')}</h1>
      {needsCurrent && (
        <Field
          label={t('setPassword.current')}
          type="password"
          value={current}
          onChange={setCurrent}
          autoComplete="current-password"
        />
      )}
      <Field
        label={t('setPassword.new')}
        type="password"
        value={password}
        onChange={setNew}
        autoComplete="new-password"
        hint={t('setPassword.hint', { min: MIN_PASSWORD_LENGTH })}
      />
      <Field
        label={t('setPassword.confirm')}
        type="password"
        value={confirm}
        onChange={setConfirm}
        autoComplete="new-password"
      />
      {mismatch && (
        <p role="alert" className="text-red-700">
          {t('setPassword.mismatch')}
        </p>
      )}
      <ErrorMessage error={setPassword.error} />
      <button
        type="submit"
        disabled={setPassword.isPending}
        className="rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('setPassword.submit')}
      </button>
    </form>
  );
}
