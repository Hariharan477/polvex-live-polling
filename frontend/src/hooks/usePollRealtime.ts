import { useCallback, useEffect, useRef, useState } from 'react';
import { buildPollWebSocketUrl } from '@/services/pollService';
import type {
  PollRealtimeEvent,
  RealtimeConnectionStatus,
} from '@/types/poll';

const INITIAL_RECONNECT_DELAY_MS = 1000;
const MAX_RECONNECT_DELAY_MS = 16000;
const FALLBACK_THRESHOLD_ATTEMPTS = 3;

export interface UsePollRealtimeOptions {
  readonly shareId: string;
  readonly enabled: boolean;
  readonly onEvent: (event: PollRealtimeEvent) => void;
  readonly onFallbackSync?: () => Promise<void>;
}

export interface UsePollRealtimeState {
  readonly status: RealtimeConnectionStatus;
  readonly reconnectAttempt: number;
  readonly lastEventAt: string | null;
  readonly reconnectNow: () => void;
}

function isPollRealtimeEvent(value: unknown): value is PollRealtimeEvent {
  if (!value || typeof value !== 'object') {
    return false;
  }
  const obj = value as Record<string, unknown>;
  return (
    (obj.type === 'results_snapshot' || obj.type === 'vote_update') &&
    typeof obj.pollId === 'string' &&
    typeof obj.shareId === 'string' &&
    typeof obj.question === 'string' &&
    (obj.status === 'open' || obj.status === 'closed') &&
    typeof obj.isExpired === 'boolean' &&
    typeof obj.totalVotes === 'number' &&
    Array.isArray(obj.options) &&
    typeof obj.timestamp === 'string'
  );
}

function computeBackoffDelay(attempt: number): number {
  const exp = Math.min(
    MAX_RECONNECT_DELAY_MS,
    INITIAL_RECONNECT_DELAY_MS * Math.pow(2, Math.max(0, attempt - 1)),
  );
  // Add small deterministic-bounded jitter so reconnecting viewers spread out smoothly.
  const jitter = Math.floor(Math.random() * 350);
  return Math.min(MAX_RECONNECT_DELAY_MS, exp + jitter);
}

export function usePollRealtime({
  shareId,
  enabled,
  onEvent,
  onFallbackSync,
}: UsePollRealtimeOptions): UsePollRealtimeState {
  const [status, setStatus] = useState<RealtimeConnectionStatus>('connecting');
  const [reconnectAttempt, setReconnectAttempt] = useState(0);
  const [lastEventAt, setLastEventAt] = useState<string | null>(null);
  const [manualTrigger, setManualTrigger] = useState(0);

  const onEventRef = useRef(onEvent);
  const onFallbackSyncRef = useRef(onFallbackSync);

  useEffect(() => {
    onEventRef.current = onEvent;
  }, [onEvent]);

  useEffect(() => {
    onFallbackSyncRef.current = onFallbackSync;
  }, [onFallbackSync]);

  const reconnectNow = useCallback(() => {
    setReconnectAttempt(0);
    setStatus('connecting');
    setManualTrigger((n) => n + 1);
  }, []);

  useEffect(() => {
    if (!enabled || !shareId || typeof WebSocket === 'undefined') {
      if (typeof WebSocket === 'undefined') {
        setStatus('fallback');
      }
      return;
    }

    let disposed = false;
    let activeSocket: WebSocket | null = null;
    let retryTimer: number | null = null;
    let attemptCount = 0;
    let syncedFallbackOnce = false;

    const clearTimer = () => {
      if (retryTimer !== null) {
        window.clearTimeout(retryTimer);
        retryTimer = null;
      }
    };

    const connect = () => {
      if (disposed) {
        return;
      }

      clearTimer();
      setStatus(attemptCount === 0 ? 'connecting' : 'reconnecting');

      let ws: WebSocket;
      try {
        ws = new WebSocket(buildPollWebSocketUrl(shareId));
      } catch {
        scheduleReconnect();
        return;
      }

      activeSocket = ws;

      ws.onopen = () => {
        if (disposed || activeSocket !== ws) {
          ws.close(1000, 'Stale connection');
          return;
        }
        setStatus('live');
      };

      ws.onmessage = (message: MessageEvent<unknown>) => {
        if (disposed || activeSocket !== ws || typeof message.data !== 'string') {
          return;
        }

        try {
          const parsed: unknown = JSON.parse(message.data);
          if (!isPollRealtimeEvent(parsed) || parsed.shareId !== shareId) {
            return;
          }
          attemptCount = 0;
          syncedFallbackOnce = false;
          setReconnectAttempt(0);
          setStatus('live');
          setLastEventAt(parsed.timestamp);
          onEventRef.current(parsed);
        } catch {
          // Ignore malformed frames safely.
        }
      };

      ws.onerror = () => {
        // Close handler handles cleanup and exponential backoff transitions cleanly.
      };

      ws.onclose = () => {
        if (activeSocket === ws) {
          activeSocket = null;
        }
        if (disposed) {
          return;
        }
        scheduleReconnect();
      };
    };

    const scheduleReconnect = () => {
      if (disposed) {
        return;
      }

      attemptCount += 1;
      setReconnectAttempt(attemptCount);

      if (attemptCount >= FALLBACK_THRESHOLD_ATTEMPTS) {
        setStatus('fallback');
        if (!syncedFallbackOnce && onFallbackSyncRef.current) {
          syncedFallbackOnce = true;
          void onFallbackSyncRef.current();
        }
      } else {
        setStatus('reconnecting');
      }

      const delay = computeBackoffDelay(attemptCount);
      clearTimer();
      retryTimer = window.setTimeout(() => {
        connect();
      }, delay);
    };

    connect();

    return () => {
      disposed = true;
      clearTimer();
      if (
        activeSocket &&
        (activeSocket.readyState === WebSocket.OPEN ||
          activeSocket.readyState === WebSocket.CONNECTING)
      ) {
        activeSocket.close(1000, 'Leaving shared poll view');
      }
      activeSocket = null;
    };
  }, [shareId, enabled, manualTrigger]);

  return {
    status,
    reconnectAttempt,
    lastEventAt,
    reconnectNow,
  };
}
