import { Link } from 'react-router';
import { Button } from '@/components/ui/button';

export default function NotFoundPage() {
  return (
    <section className="flex flex-1 flex-col items-center justify-center gap-4 p-6">
      <p className="text-sm">Page not found</p>
      <Button asChild>
        <Link to="/">New Test</Link>
      </Button>
    </section>
  );
}
