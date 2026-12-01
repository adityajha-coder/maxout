import { useParams } from 'react-router';
import { TestWorkbench } from '@/features/workbench/TestWorkbench';

export default function RunPage() {
  const { id } = useParams();
  return <TestWorkbench routeRunId={id} />;
}
