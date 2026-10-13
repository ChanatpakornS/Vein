import { Suspense } from 'react';
import { Loading } from '../../../src/components/Loading';
import { CalendarScreen } from '../../../src/screens/CalendarScreen';

// The calendar keeps its month in the query string, which a static export
// knows only in the browser, so it renders inside a Suspense boundary,
// which says it is loading until then.
export default function CalendarPage() {
  return (
    <Suspense fallback={<Loading />}>
      <CalendarScreen />
    </Suspense>
  );
}
