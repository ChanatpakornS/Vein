'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useSession } from '@/lib/api/queries';
import { Notice } from '@/components/ui/Notice';

// LineBanner prompts a person without LINE linked to link it, since Vein
// can then tell them only in the app (AC-10). It shows only where LINE can
// be linked: a hospital with no LINE channel cannot take the person
// anywhere.
export function LineBanner() {
  const { t } = useTranslation();
  const session = useSession();
  if (!session.data || session.data.lineLinked || !session.data.lineAvailable) {
    return null;
  }
  return (
    <Notice>
      {t('notices.lineOnlyHere')}{' '}
      <Link href="/link-line" className="font-medium text-primary underline">
        {t('notices.linkLine')}
      </Link>
    </Notice>
  );
}
