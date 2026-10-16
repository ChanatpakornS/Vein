'use client';

import { QueryClientProvider } from '@tanstack/react-query';
import { useEffect, useState, type ReactNode } from 'react';
import { newQueryClient } from '@/lib/api/queries';
import { applyStoredLanguage } from '@/lib/i18n';

// Providers gives every screen the query cache and, once the page is in the
// browser, the language this browser chose.
export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(newQueryClient);
  useEffect(() => {
    applyStoredLanguage();
  }, []);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}
