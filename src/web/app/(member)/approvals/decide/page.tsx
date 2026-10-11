import { Suspense } from 'react';
import { Loading } from '../../../../src/components/Loading';
import { DecisionScreen } from '../../../../src/screens/DecisionScreen';

// A decision names its listing in the query string (?listing=…), which a
// static export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function DecisionPage() {
  return (
    <Suspense fallback={<Loading />}>
      <DecisionScreen />
    </Suspense>
  );
}
