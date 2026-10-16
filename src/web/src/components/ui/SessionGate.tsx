'use client';

import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useEffect, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useSession } from '@/lib/api/queries';
import { ErrorMessage } from './ErrorMessage';

// SessionGate shows children only to a signed-in person who has set a
// password: anyone else goes to sign in, which brings them back to this
// page and its query (such as LINE's ?result=) afterwards, and a person who
// signed in with a one-time code goes to set their password first (AC-09).
// It reads the query string, so a page under it renders inside a
// <Suspense> boundary (app/(member)/layout.tsx). A static export
// has no server to redirect, so the gate does it in the browser; the API,
// not the gate, decides what anyone may see.
export function SessionGate({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const router = useRouter();
  const session = useSession();
  const here = usePathname() + queryOf(useSearchParams());
  const to =
    session.data === null
      ? here === '/'
        ? '/sign-in'
        : `/sign-in?next=${encodeURIComponent(here)}`
      : session.data && !session.data.passwordSet
        ? '/set-password'
        : undefined;
  useEffect(() => {
    if (to) {
      router.replace(to);
    }
  }, [router, to]);
  // A failed refetch keeps the session it had; only with none is there
  // nothing to show but the error.
  if (session.data === undefined && session.isError) {
    return <ErrorMessage error={session.error} />;
  }
  if (!session.data?.passwordSet) {
    return <p>{t('app.loading')}</p>;
  }
  return children;
}

function queryOf(params: URLSearchParams): string {
  const query = params.toString();
  return query ? `?${query}` : '';
}
