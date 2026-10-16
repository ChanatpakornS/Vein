import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, beforeEach, vi } from 'vitest';
import { setLanguage } from '@/lib/i18n';
import { resetNavigation } from './navigation';

// Next's router exists only inside a Next app; tests use the stand-in.
vi.mock('next/navigation', async () => (await import('./navigation')).nextNavigation);

beforeEach(() => {
  setLanguage('th'); // every test starts in the default language
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  resetNavigation();
});
