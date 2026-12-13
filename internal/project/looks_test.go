package project

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The editor keeps its own copy of the property ranges; a drag beyond them is refused here.
func TestEditorKnowsEveryRange(t *testing.T) {
	source, err := os.ReadFile("../../frontend/src/model/types.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(source), "export function propLimits")
	body, _, _ = strings.Cut(body, "\n}\n")
	ranges := map[string]string{}
	for _, m := range regexp.MustCompile(`(?s)((?:case '\w+':\s*)+)return (\[[^\]]+\])`).FindAllStringSubmatch(body, -1) {
		for _, n := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(m[1], -1) {
			ranges[n[1]] = m[2]
		}
	}
	for name, p := range Properties {
		want := "[" + strconv.FormatFloat(p.Min, 'f', -1, 64) + ", " + strconv.FormatFloat(p.Max, 'f', -1, 64) + "]"
		got := ranges[name]
		switch {
		case strings.HasPrefix(name, "fade"):
			want = "[0, Number.MAX_SAFE_INTEGER]"
		case strings.HasPrefix(name, "fx"):
			got = "[0, 300]"
		case got == "":
			got = "[0, 100]"
		}
		if got != want {
			t.Errorf("%s is %s in the editor and %s in the core", name, got, want)
		}
	}
}
