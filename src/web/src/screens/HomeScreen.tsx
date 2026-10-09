'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useTranslation } from 'react-i18next';
import { useOrg, useSession, useSignOut } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Notices } from '../components/Notices';

// HomeScreen welcomes the signed-in person to their hospital, leads them to
// their roster and shows their notices (AC-14), and leads a person who may manage the organisation
// to its setup (AC-07). SessionGate
// lets only a person who has set a password reach it. It shows loading only
// while the hospital is on its way; if the hospital cannot be loaded, Frame
// says why.
export function HomeScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const org = useOrg();
  const session = useSession();
  const signOut = useSignOut();
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">
        {t('home.hello', { name: session.data?.person.name ?? '' })}
      </h1>
      {org.isPending && <p>{t('app.loading')}</p>}
      {org.data && <p>{t('home.welcome', { org: org.data.name })}</p>}
      <Link href="/roster" className="self-start underline">
        {t('home.roster')}
      </Link>
      {session.data && <Notices />}
      {session.data?.grants.some((g) => g.permissions.includes('org.manage')) && (
        <Link href="/admin" className="self-start underline">
          {t('home.admin')}
        </Link>
      )}
      <ErrorMessage error={signOut.error} />
      <button
        type="button"
        disabled={signOut.isPending}
        className="self-start rounded border border-slate-400 px-4 py-2"
        onClick={() => {
          signOut.mutate(undefined, {
            onSuccess: () => {
              router.replace('/sign-in');
            },
          });
        }}
      >
        {t('home.signOut')}
      </button>
    </section>
  );
}
