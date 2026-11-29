import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { toast } from 'sonner';
import { api } from '@/lib/api-client';
import { snapshotSchema, stepEventSchema, streamErrorSchema, summarySchema } from '@/lib/schemas';
import { connectRunSse } from '@/lib/sse';
import { useRunStreamStore } from '@/store/run-stream-store';

const TOAST_RECONNECT_ID = 'sse-reconnect';

function parseEvent(eventName, rawData) {
  let json;
  try {
    json = JSON.parse(rawData);
  } catch {
    return null;
  }

  switch (eventName) {
    case 'snapshot':
      return snapshotSchema.safeParse(json);
    case 'step':
      return stepEventSchema.safeParse(json);
    case 'done':
      return summarySchema.safeParse(json);
    case 'error':
      return streamErrorSchema.safeParse(json);
    default:
      return null;
  }
}

/**
 * Fetches run details and attaches a resilient SSE stream while the run is active.
 * @param {string | undefined} id
 */
export function useRunStream(id) {
  const queryClient = useQueryClient();

  const runQuery = useQuery({
    queryKey: ['run', id],
    queryFn: ({ signal }) => api.getRun(id, { signal }),
    enabled: Boolean(id),
    retry: (count, error) => error?.status !== 404 && count < 1,
  });

  const runData = runQuery.data;

  useEffect(() => {
    if (id) {
      useRunStreamStore.getState().initRun(id, 'pending');
    }
  }, [id]);

  useEffect(() => {
    if (!id || !runData) return;

    const store = useRunStreamStore.getState();
    store.initRun(id, runData.status);

    if (runData.summary) {
      store.finishRun(runData.summary);
      return;
    }
    if (runData.status === 'failed') {
      store.failRun(runData.error ?? 'Run failed');
      return;
    }
    if (runData.status !== 'pending' && runData.status !== 'running') {
      return;
    }

    const controller = new AbortController();
    let disconnectedToastShown = false;

    connectRunSse({
      openStream: ({ signal }) => api.openRunStream(id, { signal }),
      signal: controller.signal,
      onOpen: () => {
        useRunStreamStore.getState().setConnectionState('live');
        if (disconnectedToastShown) {
          toast.dismiss(TOAST_RECONNECT_ID);
          disconnectedToastShown = false;
        }
      },
      onDisconnect: () => {
        useRunStreamStore.getState().setConnectionState('reconnecting');
        if (!disconnectedToastShown) {
          disconnectedToastShown = true;
          toast.warning('Connection lost, retrying…', { id: TOAST_RECONNECT_ID });
        }
      },
      onEvent: ({ event, data }) => {
        const parsed = parseEvent(event, data);
        if (!parsed || !parsed.success) return;

        const state = useRunStreamStore.getState();
        switch (event) {
          case 'snapshot':
            state.pushSnapshot(parsed.data);
            break;
          case 'step':
            state.setStep(parsed.data);
            break;
          case 'done':
            toast.dismiss(TOAST_RECONNECT_ID);
            state.finishRun(parsed.data);
            queryClient.invalidateQueries({ queryKey: ['run', id] });
            queryClient.invalidateQueries({ queryKey: ['runs'] });
            break;
          case 'error':
            toast.dismiss(TOAST_RECONNECT_ID);
            state.failRun(parsed.data.message);
            toast.error(parsed.data.message);
            queryClient.invalidateQueries({ queryKey: ['run', id] });
            break;
        }
      },
    });

    return () => {
      controller.abort();
      toast.dismiss(TOAST_RECONNECT_ID);
    };
  }, [id, runData, queryClient]);

  const stopMutation = useMutation({
    mutationFn: () => api.stopOrDeleteRun(id),
    onMutate: () => {
      useRunStreamStore.getState().setStopping();
    },
    onSuccess: () => {
      const state = useRunStreamStore.getState();
      if (!state.summary && state.status !== 'completed') {
        state.setStopped();
      }
      queryClient.invalidateQueries({ queryKey: ['run', id] });
      queryClient.invalidateQueries({ queryKey: ['runs'] });
    },
    onError: (error) => {
      toast.error(error?.message ?? 'Failed to stop run');
    },
  });

  return {
    runQuery,
    stopMutation,
  };
}
