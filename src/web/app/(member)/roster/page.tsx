import { Suspense } from 'react';
import { Loading } from '@/components/ui/Loading';
import { RosterScreen } from '@/features/roster/RosterScreen';

// The roster keeps its unit and month in the query string, which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function RosterPage() {
  return (
    <Suspense fallback={<Loading />}>
      <RosterScreen />
    </Suspense>
  );
}
