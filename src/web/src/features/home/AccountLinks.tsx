'use client';

import { useTranslation } from 'react-i18next';
import { useSession } from '@/lib/api/queries';
import { holds } from '@/lib/api/permissions';
import { MenuLink } from '@/components/ui/MenuLink';

// AccountLinks leads the person to their own settings, the daily digest
// and their data (AC-49, AC-61), and a person who holds audit.view
// anywhere to the audit log (AC-50). It adds links only, as rows of the
// dashboard's menu.
export function AccountLinks() {
  const { t } = useTranslation();
  const session = useSession();
  return (
    <>
      <MenuLink href="/account">{t('home.account')}</MenuLink>
      {holds(session.data, 'audit.view') && <MenuLink href="/audit">{t('home.audit')}</MenuLink>}
    </>
  );
}
