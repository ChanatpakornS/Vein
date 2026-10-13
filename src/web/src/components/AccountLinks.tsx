'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useSession } from '../api/queries';
import { holds } from '../api/trades';

// AccountLinks leads the person to their own settings, the daily digest
// and their data (AC-49, AC-61), and a person who holds audit.view
// anywhere to the audit log (AC-50). It adds links only, in the
// dashboard's own style.
export function AccountLinks() {
  const { t } = useTranslation();
  const session = useSession();
  return (
    <>
      <Link href="/account" className="self-start underline">
        {t('home.account')}
      </Link>
      {holds(session.data, 'audit.view') && (
        <Link href="/audit" className="self-start underline">
          {t('home.audit')}
        </Link>
      )}
    </>
  );
}
