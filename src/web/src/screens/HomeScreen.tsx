'use client';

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
import { Button } from '../components/ui/Button';
import { MenuLink } from '../components/ui/MenuLink';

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
  const admin = session.data?.grants.some((g) => g.permissions.includes('org.manage'));
  return (
    <div className="flex flex-col gap-5">
      <header className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold">
          {t('home.hello', { name: session.data?.person.name ?? '' })}
        </h1>
        {org.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
        {org.data && (
          <p className="text-muted-foreground">{t('home.welcome', { org: org.data.name })}</p>
        )}
      </header>
      {session.data && <NextWeek />}
      {session.data && <MyTrades />}
      {session.data && <OpenSoon />}
      <nav aria-label={t('home.places')} className="flex flex-col gap-2">
        <ApprovalsLink />
        <MenuLink href="/roster">{t('home.roster')}</MenuLink>
        <AccountLinks />
        {admin && <MenuLink href="/admin">{t('home.admin')}</MenuLink>}
      </nav>
      {session.data && <Notices />}
      <ErrorMessage error={signOut.error} />
      <Button
        variant="outline"
        disabled={signOut.isPending}
        className="self-start"
        onClick={() => {
          signOut.mutate(undefined, {
            onSuccess: () => {
              router.replace('/sign-in');
            },
          });
        }}
      >
        {t('home.signOut')}
      </Button>
    </div>
  );
}
