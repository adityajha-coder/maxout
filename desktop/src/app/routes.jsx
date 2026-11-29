import { createBrowserRouter } from 'react-router';
import AppLayout from '@/app/layout/AppLayout';
import HistoryPage from '@/app/pages/HistoryPage';
import NewTestPage from '@/app/pages/NewTestPage';
import NotFoundPage from '@/app/pages/NotFoundPage';
import RunPage from '@/app/pages/RunPage';
import SettingsPage from '@/app/pages/SettingsPage';
import { ErrorFallback } from '@/components/error-boundary';

export const router = createBrowserRouter([
  {
    path: '/',
    element: <AppLayout />,
    errorElement: <ErrorFallback />,
    children: [
      {
        // Keeps the sidebar on screen when a single page crashes.
        errorElement: <ErrorFallback />,
        children: [
          { index: true, element: <NewTestPage />, handle: { title: 'New Test' } },
          { path: 'runs/:id', element: <RunPage />, handle: { title: 'Live Run' } },
          { path: 'history', element: <HistoryPage />, handle: { title: 'History' } },
          { path: 'settings', element: <SettingsPage />, handle: { title: 'Settings' } },
          { path: '*', element: <NotFoundPage />, handle: { title: 'Not Found' } },
        ],
      },
    ],
  },
]);
