/** A failed request. The code comes from the api, see backend/internal/httpapi/errors.go. */
export class ApiError extends Error {
  readonly code: string

  constructor(code: string) {
    super(code)
    this.code = code
  }
}

export async function getJSON<T>(path: string): Promise<T> {
  return readJSON<T>(await send(path))
}

export async function postJSON<T>(path: string, body: unknown): Promise<T> {
  return readJSON<T>(await send(path, { method: 'POST', body: JSON.stringify(body) }))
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
