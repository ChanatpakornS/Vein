import { Suspense } from 'react';
import { LinkLineScreen } from '@/features/account/LinkLineScreen';

// LinkLineScreen reads ?result=, which a static export knows only in the
// browser, so it renders inside a Suspense boundary.
export default function LinkLinePage() {
  return (
    <Suspense>
      <LinkLineScreen />
    </Suspense>
  );
}
