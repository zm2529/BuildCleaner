# buildcleaner npm package

This package is a thin wrapper around the native `buildcleaner` binary.

- `npm install -g buildcleaner`
- `buildcleaner`

The postinstall hook downloads the correct prebuilt archive for the current platform.

## Environment overrides

- `BUILDCLEANER_RELEASE_BASE_URL`: override the release download base URL
- `BUILDCLEANER_TARBALL_URL`: use an explicit tarball URL
