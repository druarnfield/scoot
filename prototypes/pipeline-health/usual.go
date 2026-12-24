package main

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"sync"
)

// The question: what should "the usual" be? Each rule sees made-up daily row
// counts of several shapes. Each day a one-night fault is tried as well, and
// on some days a fault that lasts.

// accepted walks a history oldest first and keeps the values that count as
// usual. One outside the range of the latest `over` kept, by half again, is
// held aside; once `alike` such values resemble each other they are kept, so
// that a real change becomes the usual. alike 1 holds nothing aside.
func accepted(past []float64, over, alike int) []float64 {
	w := walk{over: over, alike: alike}
	for _, x := range past {
		w.add(x)
	}
	return latest(w.kept, over)
}

type walk struct {
	over, alike int
	kept, aside []float64
}

func (w *walk) add(x float64) {
	if len(w.kept) < usualNeeds || w.alike <= 1 || !outside(x, latest(w.kept, w.over)) {
		w.kept = append(w.kept, x)
		return
	}
	if like(x, w.aside) < w.alike-1 {
		w.aside = append(w.aside, x)
		return
	}
	var rest []float64
	for _, a := range w.aside {
		if near(a, x) {
			w.kept = append(w.kept, a)
		} else {
			rest = append(rest, a)
		}
	}
	w.aside, w.kept = rest, append(w.kept, x)
}

func (w *walk) odd() func(float64) bool {
	kept := latest(w.kept, w.over)
	return func(x float64) bool { return outside(x, kept) }
}

func latest(xs []float64, n int) []float64 { return xs[max(0, len(xs)-n):] }

func outside(x float64, kept []float64) bool {
	return x > slices.Max(kept)*slack || x < slices.Min(kept)/slack
}
func near(a, b float64) bool { return a <= b*slack && b <= a*slack }
func like(x float64, xs []float64) (n int) {
	for _, a := range xs {
		if near(a, x) {
			n++
		}
	}
	return n
}

func median(xs []float64) float64 {
	s := slices.Sorted(slices.Values(xs))
	return (s[(len(s)-1)/2] + s[len(s)/2]) / 2
}

// A rule is given the past and answers whether a value is odd.
var rules = []struct {
	name  string
	alike int // when not 0 the rule is a walk, and on is nil
	on    func(past []float64) func(float64) bool
}{
	{"half to double the median of 20", 0, func(past []float64) func(float64) bool {
		m := median(latest(past, 20))
		return func(x float64) bool { return x > 2*m || x < m/2 }
	}},
	{"median of 20 +/- 3 deviations", 0, func(past []float64) func(float64) bool {
		past = latest(past, 20)
		m, dev := median(past), []float64{}
		for _, p := range past {
			dev = append(dev, math.Abs(p-m))
		}
		d := 3 * 1.4826 * median(dev)
		return func(x float64) bool { return math.Abs(x-m) > d }
	}},
	{"outside the range of 35", 0, func(past []float64) func(float64) bool {
		lo, hi := slices.Min(latest(past, 35)), slices.Max(latest(past, 35))
		return func(x float64) bool { return x < lo || x > hi }
	}},
	{"the range of 35, by half again", 1, nil},
	{"the same, odd runs aside until 3 alike", 3, nil},
	{"the same, odd runs aside until 5 alike", 5, nil},
}

var shapes = []struct {
	name string
	rows func(day int, r *rand.Rand) float64
}{
	{"steady, 1% noise", func(_ int, r *rand.Rand) float64 { return 50000 * (1 + .01*r.NormFloat64()) }},
	{"grows 0.3% a day", func(d int, r *rand.Rand) float64 {
		return 50000 * math.Pow(1.003, float64(d)) * (1 + .01*r.NormFloat64())
	}},
	{"noisy", func(_ int, r *rand.Rand) float64 { return 50000 * math.Exp(.3*r.NormFloat64()) }},
	{"weekends a fifth", func(d int, r *rand.Rand) float64 {
		x := 50000 * math.Exp(.1*r.NormFloat64())
		if d%7 >= 5 {
			x /= 5
		}
		return x
	}},
	{"month end four times", func(d int, r *rand.Rand) float64 {
		x := 50000 * math.Exp(.1*r.NormFloat64())
		if d%30 == 29 {
			x *= 4
		}
		return x
	}},
	{"half the days none", func(_ int, r *rand.Rand) float64 {
		if r.Float64() < .5 {
			return 0
		}
		return 500 * math.Exp(.5*r.NormFloat64())
	}},
}

func usualTable() string {
	const days, warm, seeds, lasting = 405, 40, 20, 14
	faults := []float64{0, .25, .5, 2, 5}
	var b strings.Builder
	fmt.Fprintf(&b, "Made-up daily row counts: %d histories of each shape, a year each after %d days to learn from.\n", seeds, warm)
	b.WriteString("False alarms are odd days with no fault. The middle columns are the share of one-night faults\ncaught. The last two are for how many of 14 nights a lasting fault, or a lasting real doubling, is reported.\n")
	parts := make([]string, len(shapes)) // independent, so side by side
	var wg sync.WaitGroup
	for i, sh := range shapes {
		wg.Go(func() { parts[i] = shapeTable(sh.name, sh.rows, faults, days, warm, seeds, lasting) })
	}
	wg.Wait()
	b.WriteString(strings.Join(parts, ""))
	return b.String()
}

func shapeTable(name string, shape func(int, *rand.Rand) float64, faults []float64, days, warm, seeds, lasting int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s\n", name)
	{
		rows := [][]string{{"  RULE", "FALSE ALARMS A YEAR", "NO ROWS", "A QUARTER", "HALF", "DOUBLE", "5 TIMES", "NO ROWS LASTING", "DOUBLED LASTING"}}
		for _, ru := range rules {
			var n, falsely, tries float64
			caught, last := make([]float64, len(faults)), [2]float64{}
			for seed := range seeds {
				r := rand.New(rand.NewSource(int64(seed)))
				xs := make([]float64, days)
				for d := range xs {
					xs[d] = math.Round(shape(d, r))
				}
				w := walk{over: usualOver, alike: ru.alike}
				var at []walk // the walk as it stood before each day
				for _, x := range xs {
					at = append(at, walk{w.over, w.alike, slices.Clip(w.kept), slices.Clip(w.aside)})
					w.add(x)
				}
				for d := warm; d < days; d++ {
					var odd func(float64) bool
					if ru.on != nil {
						odd = ru.on(xs[:d])
					} else {
						odd = at[d].odd()
					}
					n++
					if odd(xs[d]) {
						falsely++
					}
					for i, f := range faults {
						if odd(math.Round(xs[d] * f)) {
							caught[i]++
						}
					}
				}
				for d := warm + 10; d+lasting < days; d += 50 {
					tries++
					for i, f := range []float64{0, 2} {
						past, w := slices.Clone(xs[:d]), at[d]
						for k := range lasting {
							x := math.Round(xs[d+k] * f)
							if ru.on != nil && ru.on(past)(x) || ru.on == nil && w.odd()(x) {
								last[i]++
							}
							w.add(x)
							past = append(past, x)
						}
					}
				}
			}
			row := []string{"  " + ru.name, fmt.Sprintf("%.1f", falsely/n*365)}
			for i := range faults {
				row = append(row, fmt.Sprintf("%.0f%%", caught[i]/n*100))
			}
			rows = append(rows, append(row, fmt.Sprintf("%.1f", last[0]/tries), fmt.Sprintf("%.1f", last[1]/tries)))
		}
		b.WriteString(strings.Join(columns(rows), ""))
	}
	return b.String()
}
