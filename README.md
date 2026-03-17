# t-yt-md

[![CI](https://github.com/thomas-sievering/t-yt-md/actions/workflows/ci.yml/badge.svg)](https://github.com/thomas-sievering/t-yt-md/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/go-1.23%2B-00ADD8?logo=go)](https://go.dev/)
[![Release](https://img.shields.io/github/v/release/thomas-sievering/t-yt-md?display_name=tag)](https://github.com/thomas-sievering/t-yt-md/releases)
[![Platforms](https://img.shields.io/badge/platforms-windows%20%7C%20linux%20%7C%20macOS-6f42c1)](#install)

Go CLI that extracts YouTube transcripts as Markdown, plain text, or JSON. Requires [yt-dlp](https://github.com/yt-dlp/yt-dlp).

## Quick Start

```bash
# Get transcript as markdown
t-yt-md get https://www.youtube.com/watch?v=dQw4w9WgXcQ

# Get transcript in a specific language
t-yt-md get --lang es dQw4w9WgXcQ

# Plain text only (no header/timestamps)
t-yt-md get --raw dQw4w9WgXcQ

# JSON output
t-yt-md get --json dQw4w9WgXcQ

# List available caption languages
t-yt-md list dQw4w9WgXcQ
```

## Install

### Option A: Download Binary (recommended for users)

Use the GitHub Release asset for your OS and run `t-yt-md` directly.

### Option B: Build from source (dev)

```bash
go install github.com/thomas-sievering/t-yt-md@latest
```

Requires Go 1.23+ and [yt-dlp](https://github.com/yt-dlp/yt-dlp) on PATH.

## Commands

```
t-yt-md get <video>     Extract transcript as markdown (default) or JSON
    --lang LANG          preferred language (default: en)
    --json               output as JSON
    --no-timestamps      omit timestamps from markdown
    --raw                plain text only, no header/metadata
t-yt-md list <video>    List available caption tracks
    --json               output as JSON
t-yt-md version         Print version
t-yt-md help            Show help
```

Video can be a URL or 11-character video ID. Supports `youtube.com/watch`, `youtu.be`, `youtube.com/embed`, and `youtube.com/shorts` URLs.

## Environment Variables

| Variable | Effect |
|----------|--------|
| `T_YT_MD_JSON_PRETTY=1` | Pretty-print JSON output |
| `T_YT_MD_JSON_ENVELOPE=1` | Wrap output in `{"ok":true,"data":...}` envelope |

## Automated Releases

This repo includes `.github/workflows/release.yml`.

On tag push (`v*`), GitHub Actions will build versioned releases. On main push, prereleases are published automatically.

- Build binaries for Windows/Linux/macOS (amd64 + arm64)
- Package assets (`.zip` for Windows, `.tar.gz` for Linux/macOS)
- Publish them to the GitHub Release

Publish a release:

```bash
git tag v0.1.0
git push origin v0.1.0
```

## License

[MIT](LICENSE)
