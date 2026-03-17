package main

import (
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var version = "dev"

var watchBaseURL = "https://www.youtube.com/watch"

const defaultHTTPTimeout = 30 * time.Second

var httpClient = &http.Client{Timeout: defaultHTTPTimeout}

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// ytDlpCmd can be overridden for testing.
var ytDlpCmd = "yt-dlp"

func main() {
	if err := run(os.Args[1:]); err != nil {
		printJSONError(err)
		os.Exit(1)
	}
}

func run(argv []string) error {
	if len(argv) == 0 || argv[0] == "help" {
		printUsage()
		return nil
	}

	cmd := argv[0]
	args := argv[1:]

	switch cmd {
	case "version":
		return printJSON(map[string]any{"version": version})
	case "get":
		return runGet(args)
	case "list":
		return runList(args)
	default:
		return fmt.Errorf("unknown command %q — run 't-yt-md help' for usage", cmd)
	}
}

// --- JSON helpers ---

func writeJSON(v any) error {
	pretty := strings.TrimSpace(os.Getenv("T_YT_MD_JSON_PRETTY")) == "1"
	var (
		b   []byte
		err error
	)
	if pretty {
		b, err = json.MarshalIndent(v, "", "  ")
	} else {
		b, err = json.Marshal(v)
	}
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

func printJSON(v any) error {
	envelope := strings.TrimSpace(os.Getenv("T_YT_MD_JSON_ENVELOPE")) == "1"
	if envelope {
		return writeJSON(map[string]any{"ok": true, "data": v})
	}
	return writeJSON(v)
}

func printJSONError(err error) {
	_ = writeJSON(map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":    "FATAL",
			"message": err.Error(),
		},
	})
}

// --- Usage ---

func printUsage() {
	fmt.Println(`t-yt-md — YouTube transcript to Markdown

Requires yt-dlp (https://github.com/yt-dlp/yt-dlp).

Commands:
  get <video>     Extract transcript as markdown (default) or JSON
      --lang LANG     preferred language (default: en)
      --json          output as JSON
      --no-timestamps omit timestamps from markdown
      --raw           plain text only, no header/metadata
  list <video>    List available caption tracks
      --json          output as JSON
  version         Print version
  help            Show this help

Video can be a URL or 11-character video ID.

Env vars:
  T_YT_MD_JSON_PRETTY=1    Pretty-print JSON output
  T_YT_MD_JSON_ENVELOPE=1  Wrap JSON in {ok, data} envelope`)
}

// --- Video ID extraction ---

var videoIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{11}$`)

func extractVideoID(input string) (string, error) {
	input = strings.TrimSpace(input)
	if videoIDRe.MatchString(input) {
		return input, nil
	}

	u, err := url.Parse(input)
	if err != nil {
		return "", fmt.Errorf("invalid video URL or ID: %s", input)
	}

	host := strings.ToLower(u.Hostname())

	// youtube.com/watch?v=ID
	if strings.Contains(host, "youtube.com") || strings.Contains(host, "youtube-nocookie.com") {
		if v := u.Query().Get("v"); videoIDRe.MatchString(v) {
			return v, nil
		}
		// youtube.com/embed/ID or youtube.com/shorts/ID
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && (parts[0] == "embed" || parts[0] == "shorts" || parts[0] == "v") {
			if videoIDRe.MatchString(parts[1]) {
				return parts[1], nil
			}
		}
	}

	// youtu.be/ID
	if host == "youtu.be" {
		id := strings.Trim(u.Path, "/")
		if videoIDRe.MatchString(id) {
			return id, nil
		}
	}

	return "", fmt.Errorf("could not extract video ID from: %s", input)
}

// --- Video metadata (scraped from watch page) ---

type captionTrack struct {
	BaseURL      string           `json:"baseUrl"`
	LanguageCode string           `json:"languageCode"`
	Kind         string           `json:"kind"`
	Name         captionTrackName `json:"name"`
}

type captionTrackName struct {
	SimpleText string `json:"simpleText"`
}

type playerResponse struct {
	Captions struct {
		PlayerCaptionsTracklistRenderer struct {
			CaptionTracks []captionTrack `json:"captionTracks"`
		} `json:"playerCaptionsTracklistRenderer"`
	} `json:"captions"`
	VideoDetails struct {
		Title            string `json:"title"`
		Author           string `json:"author"`
		LengthSeconds    string `json:"lengthSeconds"`
		VideoID          string `json:"videoId"`
		ShortDescription string `json:"shortDescription"`
		ChannelID        string `json:"channelId"`
	} `json:"videoDetails"`
}

var playerResponseRe = regexp.MustCompile(`ytInitialPlayerResponse\s*=\s*\{`)

func fetchPlayerResponse(videoID string) (*playerResponse, error) {
	watchURL := watchBaseURL + "?v=" + videoID
	req, err := http.NewRequest("GET", watchURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("watch page request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("watch page returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return extractPlayerResponse(string(body))
}

func extractPlayerResponse(pageHTML string) (*playerResponse, error) {
	loc := playerResponseRe.FindStringIndex(pageHTML)
	if loc == nil {
		return nil, fmt.Errorf("could not find player response in page (video may be unavailable or region-locked)")
	}

	start := loc[1] - 1 // back up to the '{'
	depth := 0
	end := start
	for i := start; i < len(pageHTML); i++ {
		switch pageHTML[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i + 1
				goto done
			}
		}
	}
done:
	if end <= start {
		return nil, fmt.Errorf("malformed player response JSON")
	}

	var result playerResponse
	if err := json.Unmarshal([]byte(pageHTML[start:end]), &result); err != nil {
		return nil, fmt.Errorf("player response parse error: %w", err)
	}

	return &result, nil
}

// --- yt-dlp transcript fetching ---

func findYtDlp() (string, error) {
	// Check override
	if ytDlpCmd != "yt-dlp" {
		return ytDlpCmd, nil
	}

	// Check PATH
	if p, err := exec.LookPath("yt-dlp"); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath("yt-dlp.exe"); err == nil {
		return p, nil
	}

	// Check common locations
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".local", "bin", "yt-dlp"),
		filepath.Join(home, ".local", "bin", "yt-dlp.exe"),
		"/usr/local/bin/yt-dlp",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}

	return "", fmt.Errorf("yt-dlp not found — install from https://github.com/yt-dlp/yt-dlp")
}

func fetchTranscriptYtDlp(videoID, lang string) ([]TranscriptSegment, error) {
	ytdlp, err := findYtDlp()
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "t-yt-md-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	outTemplate := filepath.Join(tmpDir, "sub")

	cmd := exec.Command(ytdlp,
		"--skip-download",
		"--write-auto-sub",
		"--write-sub",
		"--sub-lang", lang,
		"--sub-format", "srv1",
		"-o", outTemplate,
		"https://www.youtube.com/watch?v="+videoID,
	)
	cmd.Stderr = io.Discard

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("yt-dlp failed: %w", err)
	}

	// Find the subtitle file
	pattern := filepath.Join(tmpDir, "sub.*.srv1")
	matches, _ := filepath.Glob(pattern)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no subtitles found for language %q", lang)
	}

	data, err := os.ReadFile(matches[0])
	if err != nil {
		return nil, err
	}

	return parseTranscriptXML(data)
}

// listSubtitleLangs uses yt-dlp --list-subs to get available languages.
func listSubtitleLangs(videoID string) ([]captionTrack, error) {
	ytdlp, err := findYtDlp()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(ytdlp,
		"--skip-download",
		"--list-subs",
		"--print", "%(automatic_captions)j",
		"https://www.youtube.com/watch?v="+videoID,
	)
	cmd.Stderr = io.Discard

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("yt-dlp list-subs failed: %w", err)
	}

	// Parse the JSON output — it's a map of lang -> [{ext, url, name}]
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return nil, nil
	}

	// Use the last line (yt-dlp prints other stuff before the JSON)
	jsonLine := lines[len(lines)-1]

	var autoCaptions map[string][]struct {
		Ext  string `json:"ext"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(jsonLine), &autoCaptions); err != nil {
		return nil, nil // Fall back to page-scraped tracks
	}

	var tracks []captionTrack
	seen := make(map[string]bool)
	for langCode, formats := range autoCaptions {
		if seen[langCode] {
			continue
		}
		seen[langCode] = true
		name := langCode
		if len(formats) > 0 && formats[0].Name != "" {
			name = formats[0].Name
		}
		tracks = append(tracks, captionTrack{
			LanguageCode: langCode,
			Kind:         "asr",
			Name:         captionTrackName{SimpleText: name},
		})
	}

	return tracks, nil
}

// --- Caption track selection ---

func selectTrack(tracks []captionTrack, lang string) (*captionTrack, error) {
	if len(tracks) == 0 {
		return nil, fmt.Errorf("no caption tracks available for this video")
	}

	// Exact match
	var exactMatches []captionTrack
	for _, t := range tracks {
		if strings.EqualFold(t.LanguageCode, lang) {
			exactMatches = append(exactMatches, t)
		}
	}
	if len(exactMatches) > 0 {
		for _, t := range exactMatches {
			if t.Kind != "asr" {
				return &t, nil
			}
		}
		return &exactMatches[0], nil
	}

	// Prefix match
	var prefixMatches []captionTrack
	for _, t := range tracks {
		if strings.HasPrefix(strings.ToLower(t.LanguageCode), strings.ToLower(lang)) {
			prefixMatches = append(prefixMatches, t)
		}
	}
	if len(prefixMatches) > 0 {
		for _, t := range prefixMatches {
			if t.Kind != "asr" {
				return &t, nil
			}
		}
		return &prefixMatches[0], nil
	}

	var langs []string
	for _, t := range tracks {
		label := t.LanguageCode
		if t.Name.SimpleText != "" {
			label += " (" + t.Name.SimpleText + ")"
		}
		if t.Kind == "asr" {
			label += " [auto]"
		}
		langs = append(langs, label)
	}

	return nil, fmt.Errorf("language %q not found; available: %s", lang, strings.Join(langs, ", "))
}

// --- Transcript XML parsing ---

type transcriptXML struct {
	XMLName xml.Name      `xml:"transcript"`
	Texts   []textElement `xml:"text"`
}

type textElement struct {
	Start    string `xml:"start,attr"`
	Dur      string `xml:"dur,attr"`
	InnerXML string `xml:",innerxml"`
}

type TranscriptSegment struct {
	StartMs    int64  `json:"start_ms"`
	EndMs      int64  `json:"end_ms"`
	DurationMs int64  `json:"duration_ms"`
	Text       string `json:"text"`
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

func parseTranscriptXML(data []byte) ([]TranscriptSegment, error) {
	var tx transcriptXML
	if err := xml.Unmarshal(data, &tx); err != nil {
		return nil, fmt.Errorf("transcript XML parse error: %w", err)
	}

	segments := make([]TranscriptSegment, 0, len(tx.Texts))
	for _, t := range tx.Texts {
		startSec, err := strconv.ParseFloat(t.Start, 64)
		if err != nil {
			continue
		}
		durSec, _ := strconv.ParseFloat(t.Dur, 64)

		startMs := int64(startSec * 1000)
		durMs := int64(durSec * 1000)

		text := html.UnescapeString(t.InnerXML)
		text = html.UnescapeString(text) // handle double-encoded entities
		text = htmlTagRe.ReplaceAllString(text, "")
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}

		segments = append(segments, TranscriptSegment{
			StartMs:    startMs,
			EndMs:      startMs + durMs,
			DurationMs: durMs,
			Text:       text,
		})
	}

	return segments, nil
}

// --- Formatting ---

func formatTimestamp(ms int64) string {
	totalSec := ms / 1000
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

type videoDetails struct {
	Title   string
	Author  string
	VideoID string
}

func formatMarkdown(details videoDetails, track *captionTrack, segments []TranscriptSegment, timestamps bool) string {
	var sb strings.Builder

	sb.WriteString("# " + details.Title + "\n\n")
	sb.WriteString("**Channel:** " + details.Author + "\n")
	sb.WriteString("**URL:** https://www.youtube.com/watch?v=" + details.VideoID + "\n")

	langLabel := track.LanguageCode
	if track.Name.SimpleText != "" {
		langLabel = track.Name.SimpleText
	}
	if track.Kind == "asr" && !strings.Contains(langLabel, "auto-generated") {
		langLabel += " (auto-generated)"
	}
	sb.WriteString("**Language:** " + langLabel + "\n")

	sb.WriteString("\n---\n\n## Transcript\n\n")

	for _, seg := range segments {
		if timestamps {
			sb.WriteString("[" + formatTimestamp(seg.StartMs) + "] ")
		}
		sb.WriteString(seg.Text + "\n\n")
	}

	return sb.String()
}

func formatRaw(segments []TranscriptSegment) string {
	var sb strings.Builder
	for _, seg := range segments {
		sb.WriteString(seg.Text + "\n")
	}
	return sb.String()
}

// --- get command ---

func runGet(argv []string) error {
	fs := flag.NewFlagSet("t-yt-md get", flag.ContinueOnError)
	lang := fs.String("lang", "en", "preferred language")
	jsonOut := fs.Bool("json", false, "output as JSON")
	noTimestamps := fs.Bool("no-timestamps", false, "omit timestamps")
	raw := fs.Bool("raw", false, "plain text only")

	if err := fs.Parse(argv); err != nil {
		return err
	}

	if fs.NArg() == 0 {
		return fmt.Errorf("usage: t-yt-md get [flags] <video-url-or-id>")
	}

	videoID, err := extractVideoID(fs.Arg(0))
	if err != nil {
		return err
	}

	// Fetch metadata from watch page
	player, err := fetchPlayerResponse(videoID)
	if err != nil {
		return err
	}

	// Fetch transcript via yt-dlp (handles YouTube's PO token requirement)
	segments, err := fetchTranscriptYtDlp(videoID, *lang)
	if err != nil {
		return err
	}

	// Build track info from page-scraped data
	tracks := player.Captions.PlayerCaptionsTracklistRenderer.CaptionTracks
	track, _ := selectTrack(tracks, *lang)
	if track == nil {
		// Fallback if page didn't have track info
		track = &captionTrack{
			LanguageCode: *lang,
			Kind:         "asr",
			Name:         captionTrackName{SimpleText: *lang},
		}
	}

	if *jsonOut {
		langLabel := track.LanguageCode
		if track.Name.SimpleText != "" {
			langLabel = track.Name.SimpleText
		}

		var fullText strings.Builder
		for i, seg := range segments {
			if i > 0 {
				fullText.WriteString(" ")
			}
			fullText.WriteString(seg.Text)
		}

		return printJSON(map[string]any{
			"video_id":       videoID,
			"title":          player.VideoDetails.Title,
			"author":         player.VideoDetails.Author,
			"url":            "https://www.youtube.com/watch?v=" + videoID,
			"language":       track.LanguageCode,
			"language_name":  langLabel,
			"auto_generated": track.Kind == "asr",
			"segments":       segments,
			"full_text":      fullText.String(),
		})
	}

	details := videoDetails{
		Title:   player.VideoDetails.Title,
		Author:  player.VideoDetails.Author,
		VideoID: videoID,
	}

	if *raw {
		fmt.Print(formatRaw(segments))
	} else {
		fmt.Print(formatMarkdown(details, track, segments, !*noTimestamps))
	}

	return nil
}

// --- list command ---

func runList(argv []string) error {
	fs := flag.NewFlagSet("t-yt-md list", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "output as JSON")

	if err := fs.Parse(argv); err != nil {
		return err
	}

	if fs.NArg() == 0 {
		return fmt.Errorf("usage: t-yt-md list [flags] <video-url-or-id>")
	}

	videoID, err := extractVideoID(fs.Arg(0))
	if err != nil {
		return err
	}

	// Get metadata from watch page
	player, err := fetchPlayerResponse(videoID)
	if err != nil {
		return err
	}

	// Use page-scraped tracks (these still work for listing)
	tracks := player.Captions.PlayerCaptionsTracklistRenderer.CaptionTracks

	if len(tracks) == 0 {
		if *jsonOut {
			return printJSON(map[string]any{
				"video_id": videoID,
				"title":    player.VideoDetails.Title,
				"tracks":   []any{},
			})
		}
		fmt.Printf("No captions available for: %s\n", player.VideoDetails.Title)
		return nil
	}

	if *jsonOut {
		type trackInfo struct {
			Language      string `json:"language"`
			LanguageName  string `json:"language_name"`
			AutoGenerated bool   `json:"auto_generated"`
		}
		items := make([]trackInfo, len(tracks))
		for i, t := range tracks {
			items[i] = trackInfo{
				Language:      t.LanguageCode,
				LanguageName:  t.Name.SimpleText,
				AutoGenerated: t.Kind == "asr",
			}
		}
		return printJSON(map[string]any{
			"video_id": videoID,
			"title":    player.VideoDetails.Title,
			"tracks":   items,
		})
	}

	fmt.Printf("Captions for: %s\n\n", player.VideoDetails.Title)
	for _, t := range tracks {
		label := t.LanguageCode
		if t.Name.SimpleText != "" {
			label += " — " + t.Name.SimpleText
		}
		if t.Kind == "asr" {
			label += " [auto-generated]"
		}
		fmt.Println("  " + label)
	}

	return nil
}
