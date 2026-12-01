import { useEffect } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from 'react-router';
import { router } from '@/app/routes';
import { ErrorBoundary } from '@/components/error-boundary';
import { ThemeProvider, useTheme } from '@/components/theme-provider';
import { Toaster } from '@/components/ui/sonner';
import { applyReduceMotion, useSettingsStore } from '@/store/settings-store';

const queryClient = new QueryClient({
  defaultOptions: {
    // The engine is on localhost, so requests must run even when the machine is offline.
    queries: { networkMode: 'always', retry: 1 },
    mutations: { networkMode: 'always' },
  },
});

function ThemedToaster() {
  const { theme } = useTheme();
  return <Toaster theme={theme} position="bottom-right" />;
}

export default function App() {
  const reduceMotion = useSettingsStore((s) => s.reduceMotion);

  useEffect(() => {
    applyReduceMotion(reduceMotion);
  }, [reduceMotion]);

  return (
    <ThemeProvider>
      <ErrorBoundary>
        <QueryClientProvider client={queryClient}>
          <RouterProvider router={router} />
          <ThemedToaster />
        </QueryClientProvider>
      </ErrorBoundary>
    </ThemeProvider>
  );
}
