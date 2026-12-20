package daily

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func ptr[T any](v T) *T { return &v }
func regular() Answers {
	return Answers{ptr(7.5), ptr(0), []string{}, ptr(false), ptr(60), []uint64{9}}
}
func TestDecisions(t *testing.T) {
	for _, tc := range []struct {
		name          string
		change        func(*Answers, *Baseline, *Window)
		state, action string
	}{
		{"no data", func(a *Answers, p *Baseline, w *Window) { *a = Answers{}; *p = Baseline{}; *w = Window{} }, "insufficient", "complete_info"},
		{"normal", func(*Answers, *Baseline, *Window) {}, "as_planned", "follow_original"},
		{"fatigue", func(a *Answers, _ *Baseline, _ *Window) { a.Fatigue = ptr(2) }, "adjust", "review_options"},
		{"sore", func(a *Answers, _ *Baseline, _ *Window) { a.Soreness = []string{"肩"} }, "adjust", "review_options"},
		{"short", func(a *Answers, _ *Baseline, _ *Window) { a.Minutes = ptr(10) }, "adjust", "review_options"},
		{"missing equipment", func(a *Answers, _ *Baseline, _ *Window) { a.Equipment = []uint64{} }, "adjust", "review_options"},
		{"unknown equipment", func(a *Answers, _ *Baseline, _ *Window) { a.Equipment = nil }, "insufficient", "complete_info"},
		{"discomfort", func(a *Answers, p *Baseline, _ *Window) {
			a.Discomfort = ptr(true)
			a.Fatigue = ptr(3)
			p.InjuryStatus = "unconfirmed"
		}, "pause", "confirm_limits"},
		{"restriction", func(a *Answers, p *Baseline, _ *Window) { p.Active = 1; a.Minutes = ptr(0) }, "pause", "confirm_limits"},
		{"unknown", func(a *Answers, p *Baseline, _ *Window) { p.InjuryStatus = "unconfirmed"; a.Fatigue = ptr(3) }, "insufficient", "complete_info"},
		{"no workout", func(_ *Answers, _ *Baseline, w *Window) { *w = Window{} }, "insufficient", "complete_info"},
		{"degraded", func(_ *Answers, _ *Baseline, w *Window) { w.Pose.Degraded = 1 }, "as_planned", "follow_original"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := regular()
			p := Baseline{InjuryStatus: "none", Minutes: 45, Equipment: []uint64{9}, Adopted: true}
			w := Window{}
			w.Training.Available = true
			w.Training.Sessions = 1
			w.Training.Effective = 4
			tc.change(&a, &p, &w)
			d := decide(a, p, w)
			require.Equal(t, tc.state, d.State)
			require.Equal(t, []string{"review", tc.action}, d.Allowed)
			require.NotEmpty(t, d.Reasons)
		})
	}
}
func TestComparableCoverage(t *testing.T) {
	a := Nutrition{CompleteDays: 7, KcalMin: ptr(8000), KcalMax: ptr(9000)}
	b := Nutrition{CompleteDays: 7, KcalMin: ptr(10000), KcalMax: ptr(12000)}
	require.Equal(t, "higher", compare(b, a))
	require.Equal(t, "lower", compare(a, b))
	require.Equal(t, "overlap", compare(a, a))
	a.CompleteDays = 6
	require.Equal(t, "insufficient", compare(b, a))
	for _, v := range []Answers{{SleepHours: ptr(-0.5)}, {SleepHours: ptr(24.5)}, {SleepHours: ptr(7.1)}, {Fatigue: ptr(4)}, {Minutes: ptr(601)}, {Equipment: []uint64{1, 1}}, {Soreness: []string{"肩", "肩"}}, {Soreness: []string{"无效"}}} {
		require.False(t, v.valid())
	}
	require.True(t, Answers{SleepHours: ptr(0.0), Minutes: ptr(0), Fatigue: ptr(0)}.valid())
}
