'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { noticeLink, openPath, useNotices, useReadNotices } from './api';
import { useOrg, useSession } from '@/lib/api/queries';
import { holds } from '@/lib/api/permissions';
import { approvalsPath } from '@/lib/routes';
import {
  formatDate,
  formatInstant,
  formatMonth,
  isDate,
  isMonth,
  isTimeZone,
} from '@/lib/i18n/format';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { LineBanner } from './LineBanner';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';

// Notices lists the person's in-app notices, the unread ones first and
// marked as such, each leading to what it is about: a published roster of one of
// their units (AC-14), the shift a trade notice is about, in its own
// words (AC-27 to AC-40, AC-54), or for an approver, the approvals queue
// where a trade waits for them (AC-33). A listing that a Roster Manager's
// change or removal of its shift cancelled says the roster changed, and
// names the shift's date and shift type as they were (AC-64), since a
// removed shift is gone. Each link is described by its
// notice's words, so a screen reader can tell them apart. A person without LINE linked is prompted to link it
// (AC-10); LINE carries the same notices (AC-47). A reminder before a cutoff
// leads to its shift; a daily digest says how many new open shifts it names
// and leads to Open for me (AC-49).
//
// The API lists at most 50 notices, unread first, and counts every unread
// one. "Mark all as read" marks the unread ones shown; the list then
// reloads, and shows the unread ones it had no room for, so every notice is
// within reach.
export function Notices() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const org = useOrg();
  const notices = useNotices();
  const read = useReadNotices();
  const approver = holds(useSession().data, 'trade.approve');
  const textIds = useId();
  const list = notices.data?.notices ?? [];
  const unread = list.filter((n) => !n.read).map((n) => n.id);
  const older = Math.max((notices.data?.unread ?? 0) - unread.length, 0);
  const zone = org.data?.timeZone ?? '';
  // A refusal to mark notices is out of date once none of them is unread
  // any more, such as when they were read in another tab.
  const readFailed = read.isError && read.variables.some((id) => unread.includes(id));
  return (
    <Card
      title={
        notices.data ? t('notices.title', { count: notices.data.unread }) : t('notices.heading')
      }
      action={
        unread.length > 0 && (
          <Button
            variant="ghost"
            size="tight"
            disabled={read.isPending}
            className="-mx-2 -my-2"
            onClick={() => {
              read.mutate(unread);
            }}
          >
            {t('notices.markRead')}
          </Button>
        )
      }
    >
      <LineBanner />
      <ErrorMessage error={notices.error ?? (readFailed ? read.error : null)} />
      {notices.data?.notices.length === 0 && (
        <p className="text-muted-foreground">{t('notices.none')}</p>
      )}
      {list.length > 0 && (
        <ul className="flex flex-col divide-y divide-border">
          {list.map((n) => {
            const href = noticeLink(n, approver);
            const textId = `${textIds}-${n.id}`;
            // A digest that does not say how many shifts it names reads as
            // a notice, not as "0 new open shifts".
            const uncounted = n.kind === 'digest.daily' && typeof n.count !== 'number';
            return (
              <li
                key={n.id}
                className={`flex gap-3 py-3 first:pt-0 last:pb-0 ${n.read ? 'text-muted-foreground' : ''}`}
              >
                <span
                  aria-hidden="true"
                  className={`mt-2.5 size-2 shrink-0 rounded-full ${n.read ? '' : 'bg-primary'}`}
                />
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span className={n.read ? '' : 'font-medium'}>
                    {!n.read && <span className="sr-only">{t('notices.unread')} </span>}
                    <span id={textId}>
                      {n.rosterChange && isDate(n.rosterChange.date)
                        ? t('notices.rosterChanged', {
                            label: n.rosterChange.label,
                            code: n.rosterChange.code,
                            date: formatDate(n.rosterChange.date, lng),
                            unit: n.rosterChange.unitName,
                          })
                        : n.roster && isMonth(n.roster.month)
                          ? t('notices.rosterPublished', {
                              unit: n.roster.unitName,
                              month: formatMonth(n.roster.month, lng),
                            })
                          : n.kind !== 'roster.published' && !uncounted
                            ? // A kind newer than this app reads as one it cannot show yet.
                              t(`notices.kinds.${n.kind}`, {
                                defaultValue: t('notices.other'),
                                count: n.count ?? 0,
                              })
                            : t('notices.other')}
                    </span>
                  </span>
                  {isTimeZone(zone) && (
                    <span className="text-sm text-muted-foreground tabular-nums">
                      {formatInstant(n.createdAt, zone, lng)}
                    </span>
                  )}
                  {href && (
                    <Link
                      href={href}
                      aria-describedby={textId}
                      className="self-start text-sm font-medium text-primary underline"
                    >
                      {href === approvalsPath
                        ? t('notices.openApprovals')
                        : href === openPath
                          ? t('notices.openOpen')
                          : n.shiftId
                            ? t('notices.openShift')
                            : t('notices.open')}
                    </Link>
                  )}
                </span>
              </li>
            );
          })}
        </ul>
      )}
      {older > 0 && (
        <p className="text-sm text-muted-foreground">{t('notices.older', { count: older })}</p>
      )}
    </Card>
  );
}
