import { Suspense } from 'react';
import { SignInScreen } from '@/features/auth/SignInScreen';

// SignInScreen reads ?next=, which a static export knows only in the
// browser, so it renders inside a Suspense boundary.
export default function SignInPage() {
  return (
    <Suspense>
      <SignInScreen />
    </Suspense>
  );
}
