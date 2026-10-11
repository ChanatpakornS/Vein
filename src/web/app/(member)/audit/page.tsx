import { Suspense } from 'react';
import { Loading } from '../../../src/components/Loading';
import { AuditScreen } from '../../../src/screens/AuditScreen';

// The audit log keeps its filter in the query string, which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function AuditPage() {
  return (
    <Suspense fallback={<Loading />}>
      <AuditScreen />
    </Suspense>
  );
}
