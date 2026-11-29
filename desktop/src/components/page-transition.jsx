import { useLocation } from 'react-router';

/** Fades the page in (opacity + 4px translate) on every route change. */
export function PageTransition({ children }) {
  const { pathname } = useLocation();

  return (
    <div key={pathname} className="flex flex-1 animate-page-in flex-col">
      {children}
    </div>
  );
}
