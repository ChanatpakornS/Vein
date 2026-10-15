'use client';

import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '@/lib/api/client';
import { useSignIn } from '@/lib/api/queries';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { buttonClass } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { useFocusOnError } from '@/lib/useFocusOnError';

// SignInScreen signs a person in with their staff ID and password, then
// opens the page SessionGate sent them from (?next=), or home. Once signed
// in the form stays disabled until the next screen opens. It reads the
// query string, so its page wraps it in <Suspense>.
export function SignInScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const next = useSearchParams().get('next');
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
      className="mx-auto flex w-full max-w-sm flex-col gap-5 sm:pt-8"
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
              router.replace(session.passwordSet ? safeNext(next) : '/set-password');
            },
            onError: () => {
              sending.current = false;
            },
          },
        );
      }}
    >
      <h1 className="text-2xl font-semibold">{t('signIn.title')}</h1>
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
            label={t('signIn.password')}
            type="password"
            value={password}
            onChange={setPassword}
            autoComplete="current-password"
            invalid={refused}
            errorId={errorId}
          />
          <ErrorMessage id={errorId} ref={alertRef} error={signIn.error} />
          <button type="submit" className={buttonClass('primary', 'w-full')}>
            {t('signIn.submit')}
          </button>
        </fieldset>
      </Card>
      <Link
        href="/first-sign-in"
        className="inline-flex min-h-11 items-center justify-center text-center font-medium text-primary underline"
      >
        {t('signIn.firstTime')}
      </Link>
    </form>
  );
}

// safeNext is next if it is a page of this app, else home, so a link that
// names another site cannot send a person there after signing in. It reads
// next as the browser will, which drops tabs and newlines and reads a
// backslash as a slash, and follows only a result on this origin. It reads
// window, so it runs in an event handler, never during render.
export function safeNext(next: string | null): string {
  if (!next?.startsWith('/')) {
    return '/';
  }
  const origin = window.location.origin;
  try {
    const url = new URL(next, origin);
    return url.origin === origin ? url.pathname + url.search + url.hash : '/';
  } catch {
    return '/';
  }
}
