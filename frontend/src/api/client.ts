import type {
  ApiResponse,
  ColumnRecord,
  CompareRequest,
  CompareResult,
  EngineStatus,
  Experiment,
  SimulationInput,
  SimulationResult,
  SimulationRunRecord,
} from '../types/gc';

export class ApiClientError extends Error {
  code: string;
  requestId: string;
  status: number;

  constructor(code: string, message: string, requestId: string, status: number) {
    super(message);
    this.name = 'ApiClientError';
    this.code = code;
    this.requestId = requestId;
    this.status = status;
  }
}

async function requestJson<T>(url: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(url, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  });

  const payload = (await resp.json()) as ApiResponse<T>;
  if (!resp.ok || !payload.ok || payload.data === undefined) {
    const code = payload.error?.code ?? `HTTP_${resp.status}`;
    const msg = payload.error?.message ?? `Request failed with status ${resp.status}`;
    throw new ApiClientError(code, msg, payload.request_id ?? '', resp.status);
  }
  return payload.data;
}

export async function getHealth(): Promise<{ status: string; app_version: string }> {
  return requestJson('/api/v1/health');
}

export async function getEngineStatus(): Promise<EngineStatus> {
  return requestJson('/api/v1/engine/status');
}

export async function listExperiments(): Promise<{ items: Experiment[]; count: number }> {
  return requestJson('/api/v1/experiments?limit=100&offset=0');
}

export async function getExperiment(id: string): Promise<Experiment> {
  return requestJson(`/api/v1/experiments/${encodeURIComponent(id)}`);
}

export async function createExperiment(payload: {
  name: string;
  description: string;
  model_id: string;
  model_version: string;
  params_snapshot: SimulationInput;
}): Promise<Experiment> {
  return requestJson('/api/v1/experiments', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function previewSimulation(input: SimulationInput): Promise<SimulationResult> {
  return requestJson('/api/v1/simulation/preview', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function runSimulation(
  experimentId: string,
  input?: SimulationInput,
): Promise<{ run: SimulationRunRecord; result: SimulationResult }> {
  return requestJson('/api/v1/simulation/run', {
    method: 'POST',
    body: JSON.stringify({
      experiment_id: experimentId,
      ...(input ? { input } : {}),
    }),
  });
}

export async function getSimulationRun(id: string): Promise<SimulationRunRecord> {
  return requestJson(`/api/v1/simulation/${encodeURIComponent(id)}`);
}

export async function listColumns(): Promise<{ items: ColumnRecord[]; count: number }> {
  return requestJson('/api/v1/columns');
}

export async function compareColumns(req: CompareRequest): Promise<CompareResult> {
  return requestJson('/api/v1/columns/compare', {
    method: 'POST',
    body: JSON.stringify(req),
  });
}
