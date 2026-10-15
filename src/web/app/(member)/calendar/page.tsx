import { Suspense } from 'react';
import { Loading } from '@/components/ui/Loading';
import { CalendarScreen } from '@/features/shifts/CalendarScreen';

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
