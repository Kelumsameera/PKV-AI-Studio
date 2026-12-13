// Package captions reads and writes SubRip (SRT) and WebVTT subtitles.
package captions

import (
	"cmp"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"pkv-ai-studio/internal/project"
)

type Cue struct {
	StartUS, EndUS int64
	Text           string
}

// Formats that Write accepts.
const (
	SRT = "srt"
	VTT = "vtt"
)

var (
	timing = regexp.MustCompile(`^\s*((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})\s*-->\s*((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})`)
	tags   = regexp.MustCompile(`</?[A-Za-z][^<>]*>|</?\d[\d:.]*>|\{\\[^}]*\}`)
)

// Parse reads either format. Styling tags are dropped, because captions take
// their style from the project.
func Parse(content string) ([]Cue, error) {
	if !utf8.ValidString(content) {
		return nil, fmt.Errorf("the subtitles are not UTF-8 text")
	}
	content = strings.TrimPrefix(content, "\ufeff")
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(content), "\n")
	var cues []Cue
	for i := 0; i < len(lines); i++ {
		m := timing.FindStringSubmatch(lines[i])
		if m == nil {
			continue // numbers, headers, notes and blank lines
		}
		start, end := parseTime(m[1]), parseTime(m[2])
		if end <= start {
			return nil, fmt.Errorf("line %d: the cue ends before it starts", i+1)
		}
		var text []string
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != ""; i++ {
			text = append(text, strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(lines[i], ""))))
		}
		if joined := strings.TrimSpace(strings.Join(text, "\n")); joined != "" {
			cues = append(cues, Cue{start, end, joined})
		}
	}
	if len(cues) == 0 {
		return nil, fmt.Errorf("no SRT or VTT cues were found")
	}
	slices.SortStableFunc(cues, func(a, b Cue) int { return cmp.Compare(a.StartUS, b.StartUS) })
	return cues, nil
}

func parseTime(s string) int64 {
	whole, fraction, _ := strings.Cut(strings.Replace(s, ",", ".", 1), ".")
	var seconds int64
	for _, part := range strings.Split(whole, ":") {
		n, _ := strconv.ParseInt(part, 10, 32)
		seconds = seconds*60 + n
	}
	ms, _ := strconv.ParseInt((fraction + "00")[:3], 10, 32)
	return seconds*1_000_000 + ms*1000
}

// FromProject collects the visible captions, in time order.
func FromProject(p project.Project) []Cue {
	var cues []Cue
	for _, t := range p.Timeline.Tracks {
		if t.Kind != project.TrackCaption || t.Hidden {
			continue
		}
		for _, c := range t.Clips {
			if c.Text != nil && strings.TrimSpace(c.Text.Content) != "" {
				cues = append(cues, Cue{c.StartUS, c.EndUS(), c.Text.Content})
			}
		}
	}
	slices.SortStableFunc(cues, func(a, b Cue) int { return cmp.Compare(a.StartUS, b.StartUS) })
	return cues
}

func Write(cues []Cue, format string) (string, error) {
	var b strings.Builder
	point := ","
	switch format {
	case SRT:
	case VTT:
		point = "."
		b.WriteString("WEBVTT\n\n")
	default:
		return "", fmt.Errorf("subtitle format must be srt or vtt")
	}
	stamp := func(us int64) string {
		ms := (us + 500) / 1000
		return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3_600_000, ms/60_000%60, ms/1000%60, point, ms%1000)
	}
	for i, c := range cues {
		// A blank line would end the cue early.
		var lines []string
		for _, l := range strings.Split(c.Text, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				lines = append(lines, l)
			}
		}
		text := strings.Join(lines, "\n")
		if format == VTT {
			text = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(c.StartUS), stamp(c.EndUS), text)
	}
	return b.String(), nil
}
