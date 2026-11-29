import { useId } from 'react';
import { cn } from '@/lib/utils';

const SCRATCHES = [
  'M 16.0 -0.5 L 7.8 3.8 L 7.1 3.6 L -1 7.8 L 7.0 4.6 L 7.7 4.8 L 16.0 0.4 Z',
  'M 39.5 -0.5 L 20.5 6.8 L 19.6 6.5 L -1 14.5 L 19.4 7.7 L 20.3 8.0 L 39.5 0.5 Z',
  'M 62.0 2.0 L 41.2 9.8 L 40.3 9.5 L 15.0 18.5 L 40.1 10.7 L 41.0 11.0 L 62.0 3.1 Z',
  'M 62.0 9.4 L 49.5 13.4 L 48.7 13.2 L 33.0 18.5 L 48.6 14.2 L 49.4 14.4 L 62.0 10.4 Z',
  'M 85.0 -0.5 L 75.5 4.3 L 74.8 4.1 L 64.5 9.6 L 74.7 5.2 L 75.4 5.4 L 85.0 0.5 Z',
  'M 103.5 1.8 L 87.5 9.2 L 86.7 9.0 L 66.0 18.5 L 86.6 10.1 L 87.4 10.3 L 103.5 2.8 Z',
  'M 121.0 2.6 L 105.0 10.0 L 104.2 9.8 L 84.5 18.5 L 104.1 10.9 L 104.9 11.1 L 121.0 3.6 Z',
  'M 121.0 10.2 L 111.8 14.3 L 111.1 14.1 L 97.5 18.5 L 111.0 15.1 L 111.7 15.3 L 121.0 11.1 Z',
].join(' ');

const LETTERS = [
  'M 0 18 L 0 0 L 4.2 0 L 10 9 L 15.8 0 L 20 0 L 20 18 L 16 18 L 16 6.5 L 10 15.5 L 4 6.5 L 4 18 Z',
  'M 29.2 0 L 33.8 0 L 40.5 18 L 36.4 18 L 35.1 14.5 L 27.9 14.5 L 26.6 18 L 22.5 18 Z M 31.5 4.2 L 29.0 11.2 L 34.0 11.2 Z',
  'M 42.5 0 L 47.0 0 L 51.5 6.2 L 56.0 0 L 60.5 0 L 54.1 9 L 60.5 18 L 56.0 18 L 51.5 11.8 L 47.0 18 L 42.5 18 L 48.9 9 Z',
  'M 72 0 L 78 0 A 5 5 0 0 1 83 5 L 83 13 A 5 5 0 0 1 78 18 L 72 18 A 5 5 0 0 1 67 13 L 67 5 A 5 5 0 0 1 72 0 Z M 72.8 3.6 L 77.2 3.6 A 2 2 0 0 1 79.2 5.6 L 79.2 12.4 A 2 2 0 0 1 77.2 14.4 L 72.8 14.4 A 2 2 0 0 1 70.8 12.4 L 70.8 5.6 A 2 2 0 0 1 72.8 3.6 Z',
  'M 85.5 0 L 89.3 0 L 89.3 12.4 A 2 2 0 0 0 91.3 14.4 L 95.7 14.4 A 2 2 0 0 0 97.7 12.4 L 97.7 0 L 101.5 0 L 101.5 13 A 5 5 0 0 1 96.5 18 L 90.5 18 A 5 5 0 0 1 85.5 13 Z',
  'M 103.5 0 L 119.5 0 L 119.5 3.6 L 113.4 3.6 L 113.4 18 L 109.6 18 L 109.6 3.6 L 103.5 3.6 Z',
].join(' ');

/** Red scratched `MAX OUT` sidebar wordmark. */
export function BrandLogo({ className }) {
  const maskId = useId();

  return (
    <svg
      role="img"
      aria-label="MaxOut"
      viewBox="0 0 120 18"
      fill="currentColor"
      className={cn(
        'mx-2 h-5 w-auto shrink-0 select-none text-red-600 dark:text-red-500',
        className,
      )}
    >
      <defs>
        <mask id={maskId}>
          <rect width="120" height="18" fill="white" />
          <path d={SCRATCHES} fill="black" />
        </mask>
      </defs>
      <path d={LETTERS} fillRule="evenodd" mask={`url(#${maskId})`} />
    </svg>
  );
}
