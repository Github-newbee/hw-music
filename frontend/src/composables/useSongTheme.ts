import { readonly, shallowRef, watch, type Ref } from 'vue'

type Swatch = { hue: number; saturation: number }
const neutral: Swatch = { hue: 212, saturation: 9 }

function sampleCover(image: HTMLImageElement): Swatch | undefined {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 48
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.drawImage(image, 0, 0, canvas.width, canvas.height)
  const { data } = ctx.getImageData(0, 0, canvas.width, canvas.height)
  const votes = new Uint32Array(24)
  const counts = new Uint16Array(24)
  for (let i = 0; i < data.length; i += 4) {
    const r = data[i]
    const g = data[i + 1]
    const b = data[i + 2]
    const hi = Math.max(r, g, b)
    const chroma = hi - Math.min(r, g, b)
    // Ignore transparent edges, near-grays and JPEG noise in the lunar surface.
    if (data[i + 3] < 128 || chroma < 16) continue
    const hue = hi === r ? (g - b) / chroma : hi === g ? 2 + (b - r) / chroma : 4 + (r - g) / chroma
    const bin = (Math.round(hue * 4) + 24) % 24
    votes[bin] += chroma
    counts[bin]++
  }
  let best = -1
  for (let bin = 0; bin < votes.length; bin++)
    if (counts[bin] >= 3 && (best === -1 || votes[bin] > votes[best])) best = bin
  if (best === -1) return neutral
  return { hue: best * 15, saturation: 22 + Math.round(votes[best] / counts[best] / 12) }
}

function songSeed(id: string) {
  let hash = 2166136261
  for (let i = 0; i < id.length; i++) hash = Math.imul(hash ^ id.charCodeAt(i), 16777619)
  return hash >>> 0
}

// Below 50% HSL lightness, each sRGB channel scales linearly with lightness.
function topLuminance(hue: number, saturation: number, lightness: number) {
  function channel(offset: number) {
    const k = (offset + hue / 30) % 12
    const srgb =
      (lightness / 100) * (1 - (saturation / 100) * Math.max(-1, Math.min(k - 3, 9 - k, 1)))
    return ((srgb + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(0) + 0.7152 * channel(8) + 0.0722 * channel(4)
}

function palette(seed: number, swatch?: Swatch) {
  const hue = swatch ? (swatch.hue + (seed % 9) - 4 + 360) % 360 : seed % 360
  let saturation = swatch?.saturation ?? 26
  const base = 24 + ((seed >>> 8) % 31) / 10
  let top = base + 15
  // Yellow and green look brighter: soften those colors rather than flattening the gradient.
  while (topLuminance(hue, saturation * 0.8, top) > 0.15) {
    if (top > base + 13) top -= 0.5
    else saturation--
  }
  return {
    base: `hsl(${hue} ${saturation}% ${base}%)`,
    top: `hsl(${hue} ${(saturation * 0.8).toFixed(1)}% ${top.toFixed(1)}%)`,
  }
}

export function useSongTheme(track: Readonly<Ref<{ id: string; cover: string }>>) {
  const theme = shallowRef(palette(0, neutral))
  let lastCover = ''
  let lastSwatch: Swatch | undefined
  watch(
    [() => track.value.id, () => track.value.cover],
    ([id, cover], _, onCleanup) => {
      const seed = songSeed(id)
      if (!cover || cover === lastCover) {
        theme.value = palette(seed, cover ? lastSwatch : undefined)
        return
      }
      // Keep the settled theme while sampling, without touching the displayed image.
      const image = new Image()
      image.crossOrigin = 'anonymous'
      image.onerror = () => {
        theme.value = palette(seed)
      }
      image.onload = () => {
        let swatch: Swatch | undefined
        try {
          swatch = sampleCover(image)
        } catch (e) {
          if (!(e instanceof DOMException && e.name === 'SecurityError')) throw e
        }
        if (swatch) {
          lastCover = cover
          lastSwatch = swatch
        }
        theme.value = palette(seed, swatch)
      }
      onCleanup(() => {
        image.onload = image.onerror = null
        image.removeAttribute('src')
      })
      image.src = cover
    },
    { immediate: true },
  )
  return readonly(theme)
}
