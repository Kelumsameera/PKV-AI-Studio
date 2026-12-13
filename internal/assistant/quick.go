package assistant

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

// QuickModel names plans that were made by fixed rules, not by a model.
const QuickModel = "Quick Edit (rules, no AI)"

var speedWords = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:x|times)\b`)

type target struct {
	track *project.Track
	clip  *project.Clip
}

// quickPlan understands short requests such as "add a whip transition to all
// clips" or "make the selected clip 2x and add vignette" without a model.
func (s *Service) quickPlan(ctx context.Context, name string, p project.Project, env edit.Env, ask Ask) (*Plan, error) {
	began := time.Now()
	words := " " + strings.Join(strings.Fields(strings.ToLower(strings.NewReplacer(",", " ", ".", " ", "-", " ").Replace(ask.Prompt))), " ") + " "
	targets, err := quickTargets(p, ask.Selection, words)
	if err != nil {
		return nil, err
	}
	plan := &Plan{Project: name, Revision: p.Revision, Provider: ModeQuick, Model: QuickModel, Prompt: ask.Prompt, Mode: ModeQuick, Unavailable: []string{}}
	moving := func(t target) bool {
		a := p.Asset(t.clip.AssetID)
		return a != nil && (a.Kind == project.KindVideo || a.Kind == project.KindAudio)
	}
	timing := map[string]bool{"clip.speed": true, "clip.ramp": true, "clip.reverse": true}
	add := func(label, op string, each func(target) map[string]any) {
		var ops []edit.Operation
		for _, t := range targets {
			if timing[op] && !moving(t) {
				plan.Unavailable = append(plan.Unavailable, fmt.Sprintf("%s: clip %s is a still picture, so it has no speed.", label, t.clip.ID))
				continue
			}
			if params := each(t); params != nil {
				data, _ := json.Marshal(params)
				ops = append(ops, edit.Operation{Op: op, Params: data})
			}
		}
		if len(ops) > 0 {
			plan.Steps = append(plan.Steps, Step{Label: label, Operations: ops})
		}
	}
	// A matched phrase is taken out, so "flash in" is not also read as "flash".
	take := func(id, name string) bool {
		for _, phrase := range []string{strings.ReplaceAll(id, "-", " "), strings.ToLower(strings.ReplaceAll(name, "-", " "))} {
			if strings.Contains(words, " "+phrase+" ") {
				words = strings.Replace(words, " "+phrase+" ", " | ", 1)
				return true
			}
		}
		return false
	}
	transitionAsked := strings.Contains(words, " transition")
	used := map[string]bool{}
	for _, l := range byLength(presetChoices()) {
		if take(l.ID, l.Name) {
			add("Look: "+l.Name, "look.apply", func(t target) map[string]any { return map[string]any{"clipId": t.clip.ID, "look": l.ID} })
		}
	}
	for _, c := range byLength(project.Transitions) {
		if !used["t"] && (transitionAsked || !isEffectOrLook(c.ID)) && take(c.ID, c.Name) {
			used["t"] = true
			add(c.Name+" transitions", "transition.add", func(t target) map[string]any {
				if !follows(t) {
					return nil
				}
				return map[string]any{"clipId": t.clip.ID, "type": c.ID, "durationUs": min(int64(600_000), t.clip.DurationUS/2)}
			})
		}
	}
	for _, e := range byLength(project.Effects) {
		if take(e.ID, e.Name) {
			add("Effect: "+e.Name, "effect.apply", func(t target) map[string]any { return map[string]any{"clipId": t.clip.ID, "effect": e.ID} })
		}
	}
	for _, r := range project.Ramps {
		if (strings.Contains(words, " ramp") || len(r.ID) > 6) && take(r.ID, r.Name) {
			add(r.Name+" speed ramp", "clip.ramp", func(t target) map[string]any { return map[string]any{"clipId": t.clip.ID, "preset": r.ID} })
			used["speed"] = true
			break
		}
	}
	if !used["speed"] {
		num, den := int64(0), int64(1)
		if m := speedWords.FindStringSubmatch(words); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			num, den = int64(math.Round(v*100)), 100
		} else if strings.Contains(words, " slow motion ") || strings.Contains(words, " half speed ") {
			num, den = 1, 2
		} else if strings.Contains(words, " double speed ") {
			num = 2
		}
		if num > 0 {
			g := gcd(num, den)
			add(fmt.Sprintf("Speed %gx", float64(num)/float64(den)), "clip.speed", func(t target) map[string]any {
				return map[string]any{"clipId": t.clip.ID, "speed": map[string]int64{"num": num / g, "den": den / g}, "ripple": true}
			})
		}
	}
	if strings.Contains(words, " reverse ") || strings.Contains(words, " backwards ") {
		add("Play backwards", "clip.reverse", func(t target) map[string]any { return map[string]any{"clipId": t.clip.ID} })
	}
	if len(plan.Steps) == 0 {
		return nil, invalid("Quick Edit understands looks, effects, transitions, speed (such as 2x or slow motion), speed ramps and reverse, for the selected clips, the first or last clip, or all clips. Use AI Smart Edit for anything else")
	}
	if strings.Contains(words, " remove ") || strings.Contains(words, " delete ") || strings.Contains(words, " without ") {
		plan.Unavailable = append(plan.Unavailable, "Quick Edit only adds. Removing needs AI Smart Edit or the inspector.")
	}
	plan.Summary = fmt.Sprintf("%d %s on %d %s, made by fixed rules without AI.", len(plan.Steps), plural(len(plan.Steps), "change", "changes"), len(targets), plural(len(targets), "clip", "clips"))
	next, _, err := edit.Apply(ctx, p, env, plan.operations())
	if err == nil {
		err = next.Validate()
	}
	if err != nil {
		return nil, err
	}
	plan.ElapsedMS = time.Since(began).Milliseconds()
	s.remember(plan)
	return plan, nil
}

func quickTargets(p project.Project, selection []string, words string) ([]target, error) {
	var all []target
	if p.Timeline != nil {
		for i := range p.Timeline.Tracks {
			t := &p.Timeline.Tracks[i]
			if t.Kind != project.TrackVideo || t.Locked {
				continue
			}
			for j := range t.Clips {
				all = append(all, target{t, &t.Clips[j]})
			}
		}
	}
	slices.SortStableFunc(all, func(a, b target) int { return cmp.Compare(a.clip.StartUS, b.clip.StartUS) })
	switch {
	case len(all) == 0:
		return nil, invalid("there are no video clips to change")
	case strings.Contains(words, " all ") || strings.Contains(words, " every ") || strings.Contains(words, " each ") || strings.Contains(words, " everything "):
		return all, nil
	case strings.Contains(words, " first "):
		return all[:1], nil
	case strings.Contains(words, " last "):
		return all[len(all)-1:], nil
	}
	var picked []target
	for _, t := range all {
		if slices.Contains(selection, t.clip.ID) {
			picked = append(picked, t)
		}
	}
	if len(picked) == 0 {
		return nil, invalid("select the clips to change, or say all clips, the first clip or the last clip")
	}
	return picked, nil
}

// follows reports whether another clip ends where this one starts, which a transition needs.
func follows(t target) bool {
	return slices.ContainsFunc(t.track.Clips, func(c project.Clip) bool { return c.StartUS+c.DurationUS == t.clip.StartUS && c.ID != t.clip.ID })
}

func isEffectOrLook(id string) bool {
	return slices.ContainsFunc(project.Effects, func(c project.Choice) bool { return c.ID == id }) ||
		slices.ContainsFunc(project.Presets, func(p project.Preset) bool { return p.ID == id })
}

func presetChoices() []project.Choice {
	out := make([]project.Choice, len(project.Presets))
	for i, p := range project.Presets {
		out[i] = p.Choice
	}
	return out
}

// byLength tries "flash out" before "flash".
func byLength(list []project.Choice) []project.Choice {
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b project.Choice) int { return cmp.Compare(len(b.Name), len(a.Name)) })
	return out
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
