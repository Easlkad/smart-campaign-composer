const parameter = 'campaign'

/** Reads the campaign from the page address, so a reload can bring it back. */
export function readCampaignID(): string | null {
  return new URLSearchParams(window.location.search).get(parameter)
}

export function writeCampaignID(id: string | undefined) {
  const url = new URL(window.location.href)
  if (id === undefined) {
    url.searchParams.delete(parameter)
  } else {
    url.searchParams.set(parameter, id)
  }
  window.history.replaceState(null, '', url)
}
