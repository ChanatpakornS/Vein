'use client';

import { useRouter } from 'next/navigation';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '@/lib/api/client';
import { useSession, useSetPassword } from '@/lib/api/queries';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { buttonClass } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { useFocusOnError } from '@/lib/useFocusOnError';

// MIN_PASSWORD_LENGTH is the server's rule (auth.MinPasswordLength), shown as
// a hint; the server is the one that enforces it.
const MIN_PASSWORD_LENGTH = 8;

// The refusals about the new password itself.
const passwordRules = [
  'password_too_short',
  'password_too_long',
  'password_invalid',
  'password_is_staff_id',
];

// SetPasswordScreen sets the person's password: right after a first
// sign-in, with no current password, or later, with it. Then a person
// without LINE linked is asked to link it (AC-09). Once saved, the form
// stays as it was, and disabled, until the next screen opens.
export function SetPasswordScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const session = useSession();
  const setPassword = useSetPassword();
  const [current, setCurrent] = useState('');
  const [password, setNew] = useState('');
  const [confirm, setConfirm] = useState('');
  const [mismatch, setMismatch] = useState(false);
  // sentWithCurrent is whether the last submit asked for the current
  // password, so the field does not appear once saving sets a password.
  const [sentWithCurrent, setSentWithCurrent] = useState<boolean | null>(null);
  const sending = useRef(false);
  const currentRef = useRef<HTMLInputElement>(null);
  const newRef = useRef<HTMLInputElement>(null);
  const confirmRef = useRef<HTMLInputElement>(null);
  const alertRef = useRef<HTMLParagraphElement>(null);
  const errorId = useId();
  const mismatchId = useId();
  const code = setPassword.error instanceof ApiError ? setPassword.error.code : '';
  const wrongCurrent = code === 'wrong_password';
  const badNew = passwordRules.includes(code);
  useFocusOnError(setPassword.error, () =>
    wrongCurrent ? currentRef.current : badNew ? newRef.current : alertRef.current,
  );
  const signedOut = session.data === null;
  useEffect(() => {
    if (signedOut) {
      router.replace('/sign-in');
    }
  }, [router, signedOut]);
  if (!session.data) {
    return session.isError ? <ErrorMessage error={session.error} /> : <p>{t('app.loading')}</p>;
  }
  const needsCurrent = sentWithCurrent ?? session.data.passwordSet;
  return (
    <form
      className="mx-auto flex w-full max-w-sm flex-col gap-5 sm:pt-8"
      onSubmit={(e) => {
        e.preventDefault();
        if (sending.current) {
          return;
        }
        setPassword.reset();
        if (password !== confirm) {
          setMismatch(true);
          confirmRef.current?.focus();
          return;
        }
        setMismatch(false);
        setSentWithCurrent(needsCurrent);
        sending.current = true;
        setPassword.mutate(needsCurrent ? { currentPassword: current, password } : { password }, {
          onSuccess: (s) => {
            router.replace(s.lineLinked ? '/' : '/link-line');
          },
          onError: () => {
            sending.current = false;
          },
        });
      }}
    >
      <h1 className="text-2xl font-semibold">{t('setPassword.title')}</h1>
      <Card>
        <fieldset
          disabled={setPassword.isPending || setPassword.isSuccess}
          className="flex min-w-0 flex-col gap-4"
        >
          {needsCurrent && (
            <Field
              ref={currentRef}
              label={t('setPassword.current')}
              type="password"
              value={current}
              onChange={setCurrent}
              autoComplete="current-password"
              invalid={wrongCurrent}
              errorId={errorId}
            />
          )}
          <Field
            ref={newRef}
            label={t('setPassword.new')}
            type="password"
            value={password}
            onChange={setNew}
            autoComplete="new-password"
            hint={t('setPassword.hint', { min: MIN_PASSWORD_LENGTH })}
            invalid={badNew}
            errorId={errorId}
          />
          <Field
            ref={confirmRef}
            label={t('setPassword.confirm')}
            type="password"
            value={confirm}
            onChange={setConfirm}
            autoComplete="new-password"
            invalid={mismatch}
            errorId={mismatchId}
          />
          {mismatch && (
            <p id={mismatchId} role="alert" className="font-medium text-danger">
              {t('setPassword.mismatch')}
            </p>
          )}
          <ErrorMessage id={errorId} ref={alertRef} error={setPassword.error} />
          <button type="submit" className={buttonClass('primary', 'w-full')}>
            {t('setPassword.submit')}
          </button>
        </fieldset>
      </Card>
    </form>
  );
}
