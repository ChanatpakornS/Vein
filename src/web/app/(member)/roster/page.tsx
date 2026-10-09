import { Suspense } from 'react';
import { RosterScreen } from '../../../src/screens/RosterScreen';

// The roster keeps its unit and month in the query string, which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary.
export default function RosterPage() {
  return (
    <Suspense>
      <RosterScreen />
    </Suspense>
  );
}
