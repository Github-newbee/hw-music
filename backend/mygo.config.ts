import pkg from '../frontend/package.json' with { type: 'json' }

const publicKey = process.env.MYGO_UPDATER_PUBLIC_KEY?.trim()

export default {
  name: 'HW Music',
  slug: 'hw-music',
  identifier: 'io.github.github-newbee.hw-music',
  publisher: 'Github-newbee',
  version: pkg.version,
  main: './cmd/hw-music',
  icon: '../.github/assets/app-icon.png',
  out: '../build',
  // The desktop protocol already serves the Vite bundle embedded by internal/webassets.
  ...(publicKey && {
    updates: {
      github: process.env.GITHUB_REPOSITORY || 'Github-newbee/hw-music',
      publicKey,
      changelog: '../CHANGELOG.md',
    },
  }),
}
