import { useCallback, useEffect, useState } from 'react';
import { ApiError } from '@/services/apiClient';
import { fetchBackendHealth } from '@/services/healthService';
import type { HealthCheckResult } from '@/types/health';

export interface UseBackendHealthReturn extends HealthCheckResult {
  readonly isLoading: boolean;
  readonly refresh: () => void;
}

function toErrorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    return err.message;
  }
  if (err instanceof DOMException && err.name === 'AbortError') {
    return 'Health check timed out';
  }
  if (err instanceof Error) {
    return err.message;
  }
  return 'Unable to reach backend API';
}

export function useBackendHealth(): UseBackendHealthReturn {
  const [result, setResult] = useState<HealthCheckResult>({
    state: 'offline',
    data: null,
    error: null,
    checkedAt: null,
  });
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [triggerCount, setTriggerCount] = useState<number>(0);

  const refresh = useCallback(() => {
    setTriggerCount((prev) => prev + 1);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    let isActive = true;

    async function runCheck(): Promise<void> {
      setIsLoading(true);
      try {
        const data = await fetchBackendHealth(controller.signal);
        if (!isActive) {
          return;
        }
        setResult({
          state: data.status === 'ok' ? 'healthy' : 'degraded',
          data,
          error: null,
          checkedAt: new Date().toLocaleTimeString(),
        });
      } catch (err: unknown) {
        if (!isActive) {
          return;
        }
        setResult({
          state: 'offline',
          data: null,
          error: toErrorMessage(err),
          checkedAt: new Date().toLocaleTimeString(),
        });
      } finally {
        if (isActive) {
          setIsLoading(false);
        }
      }
    }

    void runCheck();

    return () => {
      isActive = false;
      controller.abort();
    };
  }, [triggerCount]);

  return {
    ...result,
    isLoading,
    refresh,
  };
}
