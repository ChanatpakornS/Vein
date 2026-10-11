'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { approvalsPath } from '../api/notices';
import { useSession } from '../api/queries';
import { holds, useApprovals } from '../api/trades';

// ApprovalsLink leads an approver to their approvals queue, with how many
// wait once the queue is in (AC-18, AC-33), or a note beside it that the
// count could not be loaded. It waits for the session to say whether the
// person approves; a person who approves nothing sees nothing, and asks the
// API nothing.
export function ApprovalsLink() {
  const { t } = useTranslation();
  const session = useSession();
  const approver = holds(session.data, 'trade.approve');
  const approvals = useApprovals(approver);
  if (!approver) {
    return null;
  }
  return (
    <p className="flex flex-col items-start gap-1">
      <Link href={approvalsPath} className="underline">
        {approvals.data
          ? t('home.approvals', { count: approvals.data.approvals.length })
          : t('home.approvalsHeading')}
      </Link>
      {approvals.isError && (
        <span role="alert" className="text-sm text-red-700">
          {t('home.approvalsUnknown')}
        </span>
      )}
    </p>
  );
}
