import { Suspense } from 'react';
import { Loading } from '../../../../src/components/Loading';
import { VeinDetailScreen } from '../../../../src/screens/VeinDetailScreen';

// A shift's page names it in the query string (?id=…), which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function VeinDetailPage() {
  return (
    <Suspense fallback={<Loading />}>
      <VeinDetailScreen />
    </Suspense>
  );
}
