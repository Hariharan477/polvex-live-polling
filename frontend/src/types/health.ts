export type ServiceState = 'healthy' | 'degraded' | 'offline';

export interface HealthResponse {
  readonly status: string;
  readonly service: string;
  readonly environment: string;
  readonly timestamp: string;
  readonly version: string;
}

export interface HealthCheckResult {
  readonly state: ServiceState;
  readonly data: HealthResponse | null;
  readonly error: string | null;
  readonly checkedAt: string | null;
}
