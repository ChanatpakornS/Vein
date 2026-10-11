'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useTranslation } from 'react-i18next';
import { useOrg, useSession, useSignOut } from '../api/queries';
import { AccountLinks } from '../components/AccountLinks';
import { ApprovalsLink } from '../components/ApprovalsLink';
import { ErrorMessage } from '../components/ErrorMessage';
import { MyTrades } from '../components/MyTrades';
import { NextWeek } from '../components/NextWeek';
import { Notices } from '../components/Notices';
import { OpenSoon } from '../components/OpenSoon';

// HomeScreen is the person's dashboard (AC-18): it welcomes them to their
// hospital, lists their shifts of the next seven days, what needs their
// action, their trades and the soonest open shifts they can request, leads
// an approver to the approvals queue with how many wait, leads them to their
// calendar and roster, to their account (AC-49, AC-61) and, for whoever
// may read it, the audit log (AC-50), shows their notices (AC-14), and
// leads a person who may manage the organisation to its setup (AC-07).
// SessionGate lets only a person who has set a password reach it. It shows
// loading only while the hospital is on its way; if the hospital cannot be
// loaded, Frame says why.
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
      {session.data && <NextWeek />}
      {session.data && <MyTrades />}
      {session.data && <OpenSoon />}
      <ApprovalsLink />
      <Link href="/roster" className="self-start underline">
        {t('home.roster')}
      </Link>
      <AccountLinks />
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
