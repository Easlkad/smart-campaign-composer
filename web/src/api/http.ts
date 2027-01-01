/** A failed request. The code comes from the api, see backend/internal/httpapi/errors.go. */
export class ApiError extends Error {
  readonly code: string

  constructor(code: string) {
    super(code)
    this.code = code
  }
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  return readJSON<T>(await send(path, { signal }))
}

export async function postJSON<T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  return readJSON<T>(await post(path, body, signal))
}

export async function putJSON<T>(path: string, body: unknown): Promise<T> {
  return readJSON<T>(await send(path, { method: 'PUT', body: JSON.stringify(body) }))
}

/** Sends JSON and returns the response before its body has arrived. */
export function post(path: string, body: unknown, signal?: AbortSignal): Promise<Response> {
  return send(path, { method: 'POST', body: JSON.stringify(body), signal })
}

async function send(path: string, options?: RequestInit): Promise<Response> {
  let response: Response
  try {
    response = await fetch(`/api${path}`, options)
  } catch {
    throw new ApiError('unreachable')
  }
  if (!response.ok) {
    throw new ApiError(await readErrorCode(response))
  }
  return response
}

async function readJSON<T>(response: Response): Promise<T> {
  return (await response.json()) as T
}

async function readErrorCode(response: Response): Promise<string> {
  try {
    const body = (await response.json()) as { code?: string }
    return body.code ?? 'internal'
  } catch {
    // Nginx answers with an HTML page when the api is down.
    return 'unreachable'
  }
}
