'use client';

import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Screen } from './ui/Screen';

// AdminPage is a setup screen: a way back to the checklist, its title and
// its content (AC-07).
export function AdminPage({ title, children }: { title: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Screen back={{ href: '/admin', label: t('admin.back') }} title={title}>
      {children}
    </Screen>
  );
}
