import { Suspense } from 'react';
import { Loading } from '@/components/ui/Loading';
import { DecisionScreen } from '@/features/approvals/DecisionScreen';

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
