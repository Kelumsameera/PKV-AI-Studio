package captions

import (
	"slices"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	cues := []Cue{
		{0, 1_500_000, "ආයුබෝවන් ශ්‍රී ලංකාව\nsecond line"},
		{1_500_000, 3_723_004_000, "a < b & c"},
	}
	for _, format := range []string{SRT, VTT} {
		text, err := Write(cues, format)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Parse(text)
		if err != nil || !slices.Equal(got, cues) {
			t.Errorf("%s: got %+v, %v from\n%s", format, got, err, text)
		}
	}
}

func TestParsesRealWorldFiles(t *testing.T) {
	got, err := Parse("\ufeff1\r\n00:00:01,000 --> 00:00:02,500 X1:10\r\n<i>Hello</i> {\\an8}there\r\n\r\n\r\n2\r\n00:00:03,5 --> 00:00:04,000\r\n\r\n")
	if err != nil || len(got) != 1 || got[0] != (Cue{1_000_000, 2_500_000, "Hello there"}) {
		t.Errorf("srt: %+v %v", got, err)
	}
	got, err = Parse("WEBVTT\n\nNOTE skip\nthis\n\nintro\n01:02.000 --> 01:03.000 align:start\n<v Ann>Hi</v> <00:01:02.500><c>you</c> &amp; me\n")
	if err != nil || len(got) != 1 || got[0] != (Cue{62_000_000, 63_000_000, "Hi you & me"}) {
		t.Errorf("vtt: %+v %v", got, err)
	}
	for _, bad := range []string{"", "hello", "00:00:02,000 --> 00:00:01,000\nx", "\xff\xfe1"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := Write(nil, "ass"); err == nil || !strings.Contains(err.Error(), "srt") {
		t.Error("accepted an unknown format")
	}
}
