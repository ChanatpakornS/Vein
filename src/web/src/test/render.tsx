import { render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { Frame } from '@/components/ui/Frame';
import { Providers } from '@/lib/Providers';
import { goTo } from './navigation';

// renderAt renders ui as the page at path, inside what app/layout.tsx gives
// every page, with a fresh query cache.
export function renderAt(ui: ReactElement, path = '/') {
  goTo(path);
  return render(
    <Providers>
      <Frame>{ui}</Frame>
    </Providers>,
  );
}
