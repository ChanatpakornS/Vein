import { Suspense } from 'react';
import { Loading } from '../../../../src/components/Loading';
import { RulesScreen } from '../../../../src/screens/RulesScreen';

// The rules keep their track and unit in the query string, which a static
// export knows only in the browser, so they render inside a Suspense
// boundary.
export default function RulesPage() {
  return (
    <Suspense fallback={<Loading />}>
      <RulesScreen />
    </Suspense>
  );
}
