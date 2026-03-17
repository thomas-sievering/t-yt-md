package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractVideoID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"bare ID", "dQw4w9WgXcQ", "dQw4w9WgXcQ", false},
		{"watch URL", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ", false},
		{"short URL", "https://youtu.be/dQw4w9WgXcQ", "dQw4w9WgXcQ", false},
		{"embed URL", "https://www.youtube.com/embed/dQw4w9WgXcQ", "dQw4w9WgXcQ", false},
		{"shorts URL", "https://www.youtube.com/shorts/dQw4w9WgXcQ", "dQw4w9WgXcQ", false},
		{"mobile URL", "https://m.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ", false},
		{"with extra params", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=30", "dQw4w9WgXcQ", false},
		{"with whitespace", "  dQw4w9WgXcQ  ", "dQw4w9WgXcQ", false},
		{"too short", "abc", "", true},
		{"empty", "", "", true},
		{"bad URL", "https://example.com/video", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := extractVideoID(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSelectTrack(t *testing.T) {
	t.Parallel()

	tracks := []captionTrack{
		{LanguageCode: "en", Kind: "asr", Name: captionTrackName{SimpleText: "English"}},
		{LanguageCode: "en", Kind: "", Name: captionTrackName{SimpleText: "English"}},
		{LanguageCode: "es", Kind: "asr", Name: captionTrackName{SimpleText: "Spanish"}},
		{LanguageCode: "en-US", Kind: "", Name: captionTrackName{SimpleText: "English (US)"}},
	}

	tests := []struct {
		name     string
		lang     string
		wantLang string
		wantKind string
		wantErr  bool
	}{
		{"exact manual preferred", "en", "en", "", false},
		{"exact match es", "es", "es", "asr", false},
		{"prefix match", "en-US", "en-US", "", false},
		{"not found", "fr", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := selectTrack(tracks, tt.lang)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.LanguageCode != tt.wantLang {
				t.Errorf("lang: got %q, want %q", got.LanguageCode, tt.wantLang)
			}
			if got.Kind != tt.wantKind {
				t.Errorf("kind: got %q, want %q", got.Kind, tt.wantKind)
			}
		})
	}

	t.Run("empty tracks", func(t *testing.T) {
		t.Parallel()
		_, err := selectTrack(nil, "en")
		if err == nil {
			t.Error("expected error for empty tracks")
		}
	})
}

func TestParseTranscriptXML(t *testing.T) {
	t.Parallel()

	xmlData := `<?xml version="1.0" encoding="utf-8"?>
<transcript>
  <text start="0.5" dur="3.2">Hello &amp; welcome</text>
  <text start="3.7" dur="2.1">This is a <font color="#CCCCCC">test</font></text>
  <text start="5.8" dur="1.0">   </text>
  <text start="6.8" dur="2.5">It&#39;s working</text>
</transcript>`

	segments, err := parseTranscriptXML([]byte(xmlData))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(segments) != 3 {
		t.Fatalf("got %d segments, want 3", len(segments))
	}

	if segments[0].Text != "Hello & welcome" {
		t.Errorf("seg[0] text: got %q, want %q", segments[0].Text, "Hello & welcome")
	}
	if segments[0].StartMs != 500 {
		t.Errorf("seg[0] start: got %d, want 500", segments[0].StartMs)
	}
	if segments[0].DurationMs != 3200 {
		t.Errorf("seg[0] duration: got %d, want 3200", segments[0].DurationMs)
	}

	if segments[1].Text != "This is a test" {
		t.Errorf("seg[1] text: got %q, want %q", segments[1].Text, "This is a test")
	}

	if segments[2].Text != "It's working" {
		t.Errorf("seg[2] text: got %q, want %q", segments[2].Text, "It's working")
	}
}

func TestFormatTimestamp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		ms   int64
		want string
	}{
		{0, "00:00"},
		{500, "00:00"},
		{1000, "00:01"},
		{61000, "01:01"},
		{3661000, "1:01:01"},
		{36000000, "10:00:00"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()
			got := formatTimestamp(tt.ms)
			if got != tt.want {
				t.Errorf("formatTimestamp(%d) = %q, want %q", tt.ms, got, tt.want)
			}
		})
	}
}

func TestExtractPlayerResponse(t *testing.T) {
	t.Parallel()

	playerJSON := map[string]any{
		"videoDetails": map[string]any{
			"title":   "Test Video",
			"author":  "Test Channel",
			"videoId": "test1234567",
		},
		"captions": map[string]any{
			"playerCaptionsTracklistRenderer": map[string]any{
				"captionTracks": []map[string]any{
					{
						"baseUrl":      "https://example.com/transcript",
						"languageCode": "en",
						"kind":         "asr",
						"name":         map[string]string{"simpleText": "English"},
					},
				},
			},
		},
	}
	b, _ := json.Marshal(playerJSON)

	pageHTML := fmt.Sprintf(`<html><head></head><body><script>var ytInitialPlayerResponse = %s;</script></body></html>`, string(b))

	result, err := extractPlayerResponse(pageHTML)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.VideoDetails.Title != "Test Video" {
		t.Errorf("title: got %q, want %q", result.VideoDetails.Title, "Test Video")
	}
	if result.VideoDetails.Author != "Test Channel" {
		t.Errorf("author: got %q, want %q", result.VideoDetails.Author, "Test Channel")
	}

	tracks := result.Captions.PlayerCaptionsTracklistRenderer.CaptionTracks
	if len(tracks) != 1 {
		t.Fatalf("tracks: got %d, want 1", len(tracks))
	}
	if tracks[0].LanguageCode != "en" {
		t.Errorf("track lang: got %q, want %q", tracks[0].LanguageCode, "en")
	}
}

func TestExtractPlayerResponseMissing(t *testing.T) {
	t.Parallel()

	_, err := extractPlayerResponse("<html><body>no player here</body></html>")
	if err == nil {
		t.Error("expected error for missing player response")
	}
}

func TestFormatMarkdown(t *testing.T) {
	t.Parallel()

	segments := []TranscriptSegment{
		{StartMs: 0, EndMs: 3000, DurationMs: 3000, Text: "Hello world"},
		{StartMs: 3000, EndMs: 5500, DurationMs: 2500, Text: "Welcome to the video"},
	}

	details := videoDetails{
		Title:   "Test Video",
		Author:  "Test Channel",
		VideoID: "dQw4w9WgXcQ",
	}

	track := &captionTrack{
		LanguageCode: "en",
		Kind:         "asr",
		Name:         captionTrackName{SimpleText: "English"},
	}

	md := formatMarkdown(details, track, segments, true)

	if !strings.Contains(md, "# Test Video") {
		t.Error("markdown missing title")
	}
	if !strings.Contains(md, "**Channel:** Test Channel") {
		t.Error("markdown missing channel")
	}
	if !strings.Contains(md, "[00:00] Hello world") {
		t.Error("markdown missing first segment with timestamp")
	}
	if !strings.Contains(md, "[00:03] Welcome to the video") {
		t.Error("markdown missing second segment with timestamp")
	}
	if !strings.Contains(md, "(auto-generated)") {
		t.Error("markdown missing auto-generated label")
	}
}

func TestFormatMarkdownNoTimestamps(t *testing.T) {
	t.Parallel()

	segments := []TranscriptSegment{
		{StartMs: 0, Text: "Hello"},
		{StartMs: 5000, Text: "World"},
	}
	details := videoDetails{Title: "T", Author: "A", VideoID: "x"}
	track := &captionTrack{LanguageCode: "en", Name: captionTrackName{SimpleText: "English"}}

	md := formatMarkdown(details, track, segments, false)
	if strings.Contains(md, "[00:00]") {
		t.Error("should not contain timestamps")
	}
	if !strings.Contains(md, "Hello\n") {
		t.Error("missing text")
	}
}

func TestFormatRaw(t *testing.T) {
	t.Parallel()

	segments := []TranscriptSegment{
		{Text: "Line one"},
		{Text: "Line two"},
	}

	raw := formatRaw(segments)
	if raw != "Line one\nLine two\n" {
		t.Errorf("unexpected raw output: %q", raw)
	}
}

func TestFetchPlayerResponseMock(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/watch", func(w http.ResponseWriter, r *http.Request) {
		playerJSON := fmt.Sprintf(`{
			"videoDetails": {
				"title": "Mock Video",
				"author": "Mock Channel",
				"videoId": "%s"
			},
			"captions": {
				"playerCaptionsTracklistRenderer": {
					"captionTracks": [{
						"baseUrl": "https://example.com/tt",
						"languageCode": "en",
						"kind": "asr",
						"name": {"simpleText": "English"}
					}]
				}
			}
		}`, r.URL.Query().Get("v"))

		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><script>var ytInitialPlayerResponse = %s;</script></html>`, playerJSON)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	origURL := watchBaseURL
	watchBaseURL = srv.URL + "/watch"
	defer func() { watchBaseURL = origURL }()

	player, err := fetchPlayerResponse("test1234567")
	if err != nil {
		t.Fatalf("fetchPlayerResponse: %v", err)
	}

	if player.VideoDetails.Title != "Mock Video" {
		t.Errorf("title: got %q, want %q", player.VideoDetails.Title, "Mock Video")
	}

	tracks := player.Captions.PlayerCaptionsTracklistRenderer.CaptionTracks
	if len(tracks) != 1 {
		t.Fatalf("tracks: got %d, want 1", len(tracks))
	}
	if tracks[0].LanguageCode != "en" {
		t.Errorf("track lang: got %q", tracks[0].LanguageCode)
	}
}
