'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { noticeLink, useNotices, useReadNotices } from '../api/notices';
import { useOrg } from '../api/queries';
import { formatInstant, formatMonth, isMonth, isTimeZone } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';
import { LineBanner } from './LineBanner';
import { Button } from './ui/Button';
import { Card } from './ui/Card';

// Notices lists the person's in-app notices, the unread ones first and
// marked as such, each leading to what it is about: a published roster of one of
// their units (AC-14). A person without LINE linked is prompted to link it
// (AC-10); LINE delivery is Plan 9's.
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
            disabled={read.isPending}
            className="-mx-2 -my-2 px-2"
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
            const href = noticeLink(n);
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
                    {n.roster && isMonth(n.roster.month)
                      ? t('notices.rosterPublished', {
                          unit: n.roster.unitName,
                          month: formatMonth(n.roster.month, lng),
                        })
                      : t('notices.other')}
                  </span>
                  {isTimeZone(zone) && (
                    <span className="text-sm text-muted-foreground tabular-nums">
                      {formatInstant(n.createdAt, zone, lng)}
                    </span>
                  )}
                  {href && (
                    <Link
                      href={href}
                      className="self-start text-sm font-medium text-primary underline"
                    >
                      {t('notices.open')}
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
