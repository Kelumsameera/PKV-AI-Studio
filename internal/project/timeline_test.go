package project

import (
	"strings"
	"testing"
)

func TestDecodeTimeline(t *testing.T) {
	const project = `{"schemaVersion":1,"name":"Example"`
	const clip = `{"id":"clip","assetId":"asset","startUs":0,"sourceStartUs":10,"durationUs":20}`
	tests := []struct {
		name string
		json string
		want string
	}{
		{"legacy project", project + "}", ""},
		{"valid timeline", project + `,"timeline":{"tracks":[{"id":"video","clips":[` + clip + `]}]}}`, ""},
		{"duplicate clip", project + `,"timeline":{"tracks":[{"id":"video","clips":[` + clip + "," + clip + `]}]}}`, "duplicate clip ID"},
		{"unsafe endpoint", project + `,"timeline":{"tracks":[{"id":"video","clips":[` + strings.Replace(clip, `"startUs":0`, `"startUs":9007199254740991`, 1) + `]}]}}`, "invalid time interval"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Decode(strings.NewReader(tc.json))
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}
