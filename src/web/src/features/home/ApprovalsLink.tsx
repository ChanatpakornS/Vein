'use client';

import { useTranslation } from 'react-i18next';
import { useSession } from '@/lib/api/queries';
import { holds } from '@/lib/api/permissions';
import { useApprovals } from '@/lib/api/trades';
import { approvalsPath } from '@/lib/routes';
import { MenuLink } from '@/components/ui/MenuLink';

// ApprovalsLink leads an approver to their approvals queue, with how many
// wait once the queue's first page is in (AC-18, AC-33), counted over
// every page loaded, such as by the approvals screen sharing its cache,
// with a plus while another page follows (AC-72), or a note beside it that the count
// could not be loaded. It waits for the session to say whether the
// person approves; a person who approves nothing sees nothing, and asks the
// API nothing.
export function ApprovalsLink() {
  const { t } = useTranslation();
  const session = useSession();
  const approver = holds(session.data, 'trade.approve');
  const approvals = useApprovals(approver);
  const pages = approvals.data?.pages;
  if (!approver) {
    return null;
  }
  return (
    <div className="flex flex-col gap-1">
      <MenuLink href={approvalsPath}>
        {pages && pages.length > 0
          ? t(approvals.hasNextPage ? 'home.approvalsMore' : 'home.approvals', {
              count: pages.reduce((n, page) => n + page.approvals.length, 0),
            })
          : t('home.approvalsHeading')}
      </MenuLink>
      {approvals.isError && (
        <span role="alert" className="px-1 text-sm font-medium text-danger">
          {t('home.approvalsUnknown')}
        </span>
      )}
    </div>
  );
}
