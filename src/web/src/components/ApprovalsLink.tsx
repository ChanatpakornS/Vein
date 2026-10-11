'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useSession } from '../api/queries';
import { holds, useApprovals } from '../api/trades';

// ApprovalsLink leads an approver to their approvals queue, with how many
// wait once the queue is in (AC-18, AC-33). It waits for the session to
// say whether the person approves; a person who approves nothing sees
// nothing, and asks the API nothing.
export function ApprovalsLink() {
  const { t } = useTranslation();
  const session = useSession();
  const approver = holds(session.data, 'trade.approve');
  const approvals = useApprovals(approver);
  if (!approver) {
    return null;
  }
  return (
    <Link href="/approvals" className="self-start underline">
      {approvals.data
        ? t('home.approvals', { count: approvals.data.approvals.length })
        : t('home.approvalsHeading')}
    </Link>
  );
}
