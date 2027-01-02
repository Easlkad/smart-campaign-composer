/** What the page lets a person do with an old version of its campaign. */
export interface Restoring {
  /** Why it has to wait, empty otherwise. Something on the page would be lost. */
  obstacle: string
  /** The campaign waits for an approval, which a restore ends. */
  requested: boolean
  /** The campaign was changed somewhere else, so only its newest state helps. */
  outdated: boolean
  /** Looks whether the page is up to date. Returns why not, or nothing. */
  prepare: () => Promise<string>
  run: (version: number) => Promise<RestoreResult>
  reload: () => void
}

export interface RestoreResult {
  /** Empty when it has worked. */
  error: string
  /** False when the old version is the same as the one of now. */
  changed: boolean
}
