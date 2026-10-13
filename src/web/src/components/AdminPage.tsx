'use client';

import Link from 'next/link';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

// AdminPage is a setup screen: a way back to the checklist, its title and
// its content (AC-07).
export function AdminPage({ title, children }: { title: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <section className="flex flex-col gap-4">
      <Link href="/admin" className="self-start underline">
        {t('admin.back')}
      </Link>
      <h1 className="text-xl font-semibold">{title}</h1>
      {children}
    </section>
  );
}
