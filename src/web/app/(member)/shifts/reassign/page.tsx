import { Suspense } from 'react';
import { Loading } from '../../../../src/components/Loading';
import { ReassignScreen } from '../../../../src/screens/ReassignScreen';

// A reassignment names its shift in the query string (?id=…), which a
// static export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function ReassignPage() {
  return (
    <Suspense fallback={<Loading />}>
      <ReassignScreen />
    </Suspense>
  );
}
