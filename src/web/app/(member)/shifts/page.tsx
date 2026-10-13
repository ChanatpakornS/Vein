import { Suspense } from 'react';
import { Loading } from '../../../src/components/Loading';
import { VeinListScreen } from '../../../src/screens/VeinListScreen';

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
