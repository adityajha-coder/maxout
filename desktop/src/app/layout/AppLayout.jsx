import { useQuery } from '@tanstack/react-query';
import { Loader2Icon } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Outlet, useMatches } from 'react-router';
import AppSidebar from '@/app/layout/AppSidebar';
import {
  DEFAULT_SIDEBAR_WIDTH,
  MAX_SIDEBAR_WIDTH,
  MIN_SIDEBAR_WIDTH,
} from '@/app/layout/SidebarResizeHandle';
import { CommandPalette } from '@/components/command-palette';
import { PageTransition } from '@/components/page-transition';
import { Button } from '@/components/ui/button';
import { SidebarInset, SidebarProvider, SidebarTrigger } from '@/components/ui/sidebar';
import { Skeleton } from '@/components/ui/skeleton';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { toast } from 'sonner';
import { api } from '@/lib/api-client';
import { isTauri, resetEngineInfo } from '@/lib/engine';

const SIDEBAR_KEY = 'maxout.sidebar-open';
const SIDEBAR_WIDTH_KEY = 'maxout.sidebar-width';

function readSidebarOpen() {
  try {
    return localStorage.getItem(SIDEBAR_KEY) !== 'false';
  } catch {
    return true;
  }
}

function readSidebarWidth() {
  try {
    const raw = Number(localStorage.getItem(SIDEBAR_WIDTH_KEY));
    if (Number.isFinite(raw) && raw >= MIN_SIDEBAR_WIDTH && raw <= MAX_SIDEBAR_WIDTH) {
      return raw;
    }
    return DEFAULT_SIDEBAR_WIDTH;
  } catch {
    return DEFAULT_SIDEBAR_WIDTH;
  }
}

function usePageTitle() {
  const title = useMatches().at(-1)?.handle?.title ?? 'MaxOut';

  useEffect(() => {
    document.title = `${title} · MaxOut`;
  }, [title]);

  return title;
}

/**
 * Holds back the pages until the engine has answered `/health` once.
 * A later failed check does not unmount the current page.
 */
function EngineGate({ children }) {
  const { data, error, errorUpdateCount, isFetching, refetch } = useQuery({
    queryKey: ['health'],
    queryFn: ({ signal }) => api.getHealth({ signal }),
    retry: false,
  });

  if (data) return children;

  // `errorUpdateCount` keeps this view (and its spinner) up while a retry is in flight.
  if (errorUpdateCount > 0) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-4 p-6">
        <p role="status" className="text-sm">
          {error?.message ?? 'Connecting to engine'}
        </p>
        <Button onClick={() => refetch()} disabled={isFetching}>
          {isFetching && <Loader2Icon className="animate-spin" aria-hidden="true" />}
          Retry
        </Button>
      </div>
    );
  }

  return (
    <div
      className="mx-auto w-full max-w-[640px] space-y-4 px-6 py-10"
      aria-busy="true"
      aria-label="Connecting to engine"
    >
      <Skeleton className="h-10 w-full" />
      <Skeleton className="h-10 w-2/3" />
      <Skeleton className="h-32 w-full" />
    </div>
  );
}

export default function AppLayout() {
  const [open, setOpen] = useState(readSidebarOpen);
  const [sidebarWidth, setSidebarWidth] = useState(readSidebarWidth);
  const [isResizing, setIsResizing] = useState(false);
  const title = usePageTitle();

  useEffect(() => {
    if (!isTauri()) return;
    let unlisten;
    let active = true;

    import('@tauri-apps/api/event').then(({ listen }) =>
      listen('engine-crashed', () => {
        resetEngineInfo();
        toast.error('Engine stopped unexpectedly');
      }).then((fn) => {
        if (active) {
          unlisten = fn;
        } else {
          fn();
        }
      }),
    );

    return () => {
      active = false;
      unlisten?.();
    };
  }, []);

  useEffect(() => {
    if (!isTauri()) return;
    let unlisten;
    let active = true;

    import('@tauri-apps/api/event').then(({ listen }) =>
      listen('engine-crashed', () => {
        resetEngineInfo();
        toast.error('Engine stopped unexpectedly');
      }).then((fn) => {
        if (active) {
          unlisten = fn;
        } else {
          fn();
        }
      }),
    );

    return () => {
      active = false;
      unlisten?.();
    };
  }, []);

  useEffect(() => {
    try {
      localStorage.setItem(SIDEBAR_KEY, String(open));
    } catch {
      // Storage unavailable: the sidebar state is not remembered.
    }
  }, [open]);

  useEffect(() => {
    try {
      localStorage.setItem(SIDEBAR_WIDTH_KEY, String(sidebarWidth));
    } catch {
      // Storage unavailable: the sidebar width is not remembered.
    }
  }, [sidebarWidth]);

  return (
    <SidebarProvider
      open={open}
      onOpenChange={setOpen}
      data-resizing={isResizing ? 'true' : undefined}
      style={{ '--sidebar-width': `${sidebarWidth}px` }}
    >
      <AppSidebar
        width={sidebarWidth}
        onWidthChange={setSidebarWidth}
        isResizing={isResizing}
        onResizingChange={setIsResizing}
      />
      <CommandPalette />
      <SidebarInset className="min-w-0">
        <header className="flex h-14 shrink-0 items-center gap-2 border-b px-6">
          {/* Narrow windows hide the sidebar, so it needs a way back in. */}
          <Tooltip>
            <TooltipTrigger asChild>
              <SidebarTrigger className="-ml-2 md:hidden" />
            </TooltipTrigger>
            <TooltipContent side="right">Toggle sidebar</TooltipContent>
          </Tooltip>
          <h1 className="text-sm font-medium">{title}</h1>
        </header>
        <EngineGate>
          <PageTransition>
            <Outlet />
          </PageTransition>
        </EngineGate>
      </SidebarInset>
    </SidebarProvider>
  );
}
