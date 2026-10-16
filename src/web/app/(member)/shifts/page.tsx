import { Suspense } from 'react';
import { Loading } from '@/components/ui/Loading';
import { VeinListScreen } from '@/features/shifts/VeinListScreen';

// The vein list keeps its day and tab in the query string, which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function VeinListPage() {
  return (
    <Suspense fallback={<Loading />}>
      <VeinListScreen />
    </Suspense>
  );
}
