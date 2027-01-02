/** A failed request. The code comes from the api, see backend/internal/httpapi/errors.go. */
export class ApiError extends Error {
  readonly code: string
  /** More about some of the codes, such as why a brief was refused. */
  readonly details: unknown

  constructor(code: string, details?: unknown) {
    super(code)
    this.code = code
    this.details = details
  }
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  return readJSON<T>(await get(path, signal))
}

export async function postJSON<T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  return readJSON<T>(await post(path, body, signal))
}

export async function putJSON<T>(path: string, body: unknown): Promise<T> {
  return readJSON<T>(await send(path, { method: 'PUT', body: JSON.stringify(body) }))
}

export function get(path: string, signal?: AbortSignal): Promise<Response> {
  return send(path, { signal })
}

/** Named like this because delete is a word of the language. */
export async function deleteAt(path: string): Promise<void> {
  await send(path, { method: 'DELETE' })
}

/** Sends JSON and returns the response before its body has arrived. */
export function post(path: string, body: unknown, signal?: AbortSignal): Promise<Response> {
  return send(path, { method: 'POST', body: JSON.stringify(body), signal })
}

/** The requests about the session itself, which are also sent while the others are held. */
export const sessionPath = '/session'

let held = false
const resumed = new Set<() => void>()
let reportSignedOut = () => {}
let reportNotAllowed = () => {}

/** Calls the listener whenever the server answers that nobody is signed in. */
export function onSignedOut(listener: () => void) {
  reportSignedOut = listener
}

/** Calls the listener whenever the user may not do what was asked. */
export function onNotAllowed(listener: () => void) {
  reportNotAllowed = listener
}

/**
 * Refuses every request without sending it. What one person has left on the
 * page could otherwise be sent in the name of the next one.
 */
export function holdRequests() {
  held = true
}

export function releaseRequests() {
  if (held) {
    held = false
    resumed.forEach((listener) => listener())
  }
}

/**
 * Calls the listener when requests are sent again. Only for what follows the
 * server by itself: what a person has asked for is never repeated for them.
 * Returns a function that stops it.
 */
export function onRequestsResumed(listener: () => void): () => void {
  resumed.add(listener)
  return () => resumed.delete(listener)
}

async function send(path: string, options?: RequestInit): Promise<Response> {
  if (held && path !== sessionPath) {
    throw new ApiError('not_signed_in')
  }
  let response: Response
  try {
    response = await fetch(`/api${path}`, options)
  } catch {
    throw new ApiError('unreachable')
  }
  if (!response.ok) {
    const error = await readError(response)
    if (error.code === 'not_signed_in') {
      reportSignedOut()
    } else if (error.code === 'not_allowed') {
      reportNotAllowed()
    }
    throw error
  }
  return response
}

async function readJSON<T>(response: Response): Promise<T> {
  return (await response.json()) as T
}

async function readError(response: Response): Promise<ApiError> {
  try {
    const body = (await response.json()) as { code?: string; details?: unknown }
    return new ApiError(body.code ?? 'internal', body.details)
  } catch {
    // Nginx answers with an HTML page when the api is down.
    return new ApiError('unreachable')
  }
}
