'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { approvalsPath, noticeLink, openPath, useNotices, useReadNotices } from '../api/notices';
import { useOrg, useSession } from '../api/queries';
import { holds } from '../api/trades';
import { formatInstant, formatMonth, isMonth, isTimeZone } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';
import { LineBanner } from './LineBanner';

// Notices lists the person's in-app notices, the unread ones first and
// marked as such, each leading to what it is about: a published roster of one of
// their units (AC-14), the shift a trade notice is about, in its own
// words (AC-27 to AC-40, AC-54), or for an approver, the approvals queue
// where a trade waits for them (AC-33). Each link is described by its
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
  const titleId = useId();
  const list = notices.data?.notices ?? [];
  const unread = list.filter((n) => !n.read).map((n) => n.id);
  const older = Math.max((notices.data?.unread ?? 0) - unread.length, 0);
  const zone = org.data?.timeZone ?? '';
  // A refusal to mark notices is out of date once none of them is unread
  // any more, such as when they were read in another tab.
  const readFailed = read.isError && read.variables.some((id) => unread.includes(id));
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h2 id={titleId} className="font-semibold">
        {notices.data ? t('notices.title', { count: notices.data.unread }) : t('notices.heading')}
      </h2>
      <LineBanner />
      <ErrorMessage error={notices.error ?? (readFailed ? read.error : null)} />
      {notices.data?.notices.length === 0 && <p>{t('notices.none')}</p>}
      {list.length > 0 && (
        <ul className="flex flex-col gap-2">
          {list.map((n) => {
            const href = noticeLink(n, approver);
            const textId = `${titleId}-${n.id}`;
            // A digest that does not say how many shifts it names reads as
            // a notice, not as "0 new open shifts".
            const uncounted = n.kind === 'digest.daily' && typeof n.count !== 'number';
            return (
              <li key={n.id} className={n.read ? 'text-slate-600' : 'font-medium'}>
                {!n.read && <span className="sr-only">{t('notices.unread')} </span>}
                <span id={textId}>
                  {n.roster && isMonth(n.roster.month)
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
                {isTimeZone(zone) && (
                  <span className="block text-sm font-normal text-slate-600">
                    {formatInstant(n.createdAt, zone, lng)}
                  </span>
                )}
                {href && (
                  <Link
                    href={href}
                    aria-describedby={textId}
                    className="text-sm font-normal underline"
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
              </li>
            );
          })}
        </ul>
      )}
      {older > 0 && <p className="text-sm">{t('notices.older', { count: older })}</p>}
      {unread.length > 0 && (
        <button
          type="button"
          disabled={read.isPending}
          className="self-start underline"
          onClick={() => {
            read.mutate(unread);
          }}
        >
          {t('notices.markRead')}
        </button>
      )}
    </section>
  );
}
