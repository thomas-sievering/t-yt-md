---
name: t-yt-md
version: "1.0"
description: Use when user says "YouTube transcript", "video transcript", "get captions", "YouTube to markdown", "transcribe YouTube", "extract subtitles", or shares a YouTube URL asking for its text content.
user-invocable: true
argument-hint: "<youtube-url-or-id>"
allowed-tools: Read, Bash
---

# t-yt-md Skill

Extract YouTube video transcripts as markdown or JSON. Requires yt-dlp.

## Arguments

Parse `$ARGUMENTS` into:
- `video`: YouTube URL or 11-character video ID
- `options`: any extra flags (language, format)

If no arguments, ask user for the YouTube URL.

## Examples

- User says: "get the transcript for https://youtube.com/watch?v=abc123"
  - Run: `t-yt-md.exe get https://youtube.com/watch?v=abc123`
- User says: "YouTube transcript in Spanish for abc123"
  - Run: `t-yt-md.exe get --lang es abc123`
- User says: "what languages are available for this video"
  - Run: `t-yt-md.exe list $ARGUMENTS`
- User says: "just the raw text from this video"
  - Run: `t-yt-md.exe get --raw $ARGUMENTS`
- User says: "summarize this YouTube video" (with URL)
  - Run: `t-yt-md.exe get --raw <url>`, then summarize the output

## Recommended Flow

### 1) Get transcript (default: markdown with timestamps)

```bash
t-yt-md.exe get <url-or-id>
```

### 2) List available languages first if needed

```bash
t-yt-md.exe list <url-or-id>
```

### 3) Get in specific language

```bash
t-yt-md.exe get --lang es <url-or-id>
```

### 4) JSON output for further processing

```bash
t-yt-md.exe get --json <url-or-id>
```

## Error Handling

- yt-dlp not found: tell user to install from https://github.com/yt-dlp/yt-dlp
- No captions available: tell user the video has no transcripts
- Language not found: show available languages from `list` command
