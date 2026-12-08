import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

const executable = fileURLToPath(new URL('../../build/hw-music-dev.exe', import.meta.url))
const server = await createServer({ server: { host: '127.0.0.1' } })
try {
  await server.listen()
  server.printUrls()
  const desktop = spawn(executable, [], {
    env: { ...process.env, MYGO_DEV_URL: server.resolvedUrls.local[0] },
    stdio: 'inherit',
  })
  const stopDesktop = () => desktop.kill()
  process.once('SIGINT', stopDesktop)
  try {
    const [code] = await once(desktop, 'exit')
    process.exitCode = code ?? 1
  } finally {
    process.off('SIGINT', stopDesktop)
  }
} finally {
  await server.close()
}
