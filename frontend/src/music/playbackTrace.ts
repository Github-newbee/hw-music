export type PlaybackObserver = { rejected(): void; stop(): void }
type PlaybackTrace = { id: string; attempt: number; cached: boolean; preview: boolean }

export function milliseconds(seconds: number) {
  return Number.isFinite(seconds) && seconds > 0 ? Math.round(seconds * 1000) : 0
}

export function observePlayback(
  audio: HTMLAudioElement,
  trace: PlaybackTrace,
  report: (params: URLSearchParams) => void,
): PlaybackObserver {
  const started = performance.now()
  const controller = new AbortController()
  let played = false
  function record(event: string) {
    if (event === 'playing') played = true
    const params = new URLSearchParams({
      id: trace.id,
      attempt: String(trace.attempt),
      event,
      elapsedMs: String(Math.round(performance.now() - started)),
      positionMs: String(milliseconds(audio.currentTime)),
      durationMs: String(milliseconds(audio.duration)),
      code: String(audio.error?.code ?? 0),
      ready: String(audio.readyState),
      network: String(audio.networkState),
    })
    if (played) params.set('played', '1')
    if (trace.cached) params.set('cached', '1')
    if (trace.preview) params.set('preview', '1')
    report(params)
  }
  for (const event of [
    'loadedmetadata',
    'playing',
    'pause',
    'waiting',
    'stalled',
    'ended',
    'error',
  ])
    audio.addEventListener(event, () => record(event), { signal: controller.signal })
  return {
    rejected: () => record('rejected'),
    stop: () => controller.abort(),
  }
}
