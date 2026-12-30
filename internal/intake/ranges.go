package intake

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A project often asks for a range of versions. The review must read the one
// that would arrive, so what is not understood has no answer.

var (
	numbers    = regexp.MustCompile(`^v?([0-9]{1,9}(?:\.[0-9]{1,9}){0,4})(?:[.-]?post([0-9]{1,8}))?$`)
	beginning  = regexp.MustCompile(`^v?[0-9]{1,9}(?:\.[0-9]{1,9}){0,4}`)
	comparator = regexp.MustCompile(`^(\^|~=|~|>=|<=|==|!=|>|<|=)?\s*v?([0-9]{1,9}(?:\.[0-9]{1,9}){0,4})((?:\.[x*]){1,2})?$`)
	afterSign  = regexp.MustCompile(`([\^~<>=!])\s+`)
	trial      = regexp.MustCompile(`(?i)[0-9][._-]?(?:a|b|c|rc|alpha|beta|pre|preview|dev)[._-]?[0-9]*`)
)

func numeric(version string) []int {
	m := numbers.FindStringSubmatch(version)
	if m == nil {
		return nil
	}
	var parts []int
	for _, part := range strings.Split(m[1], ".") {
		number, _ := strconv.Atoi(part)
		parts = append(parts, number)
	}
	if m[2] != "" { // A repair of the same version, after all its numbers.
		number, _ := strconv.Atoi(m[2])
		parts = append(append(parts, make([]int, 5-len(parts))...), number+1)
	}
	return parts
}

// compare treats what is missing as zero: 1.2 is 1.2.0.
func compare(a, b []int) int {
	for i := range max(len(a), len(b)) {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x - y
		}
	}
	return 0
}

// within returns the test of a range, or nil when it is not understood.
func within(text string, python bool) func([]int) bool {
	var tests []func([]int) bool
	text = afterSign.ReplaceAllString(strings.TrimSpace(text), "$1")
	parts := strings.Fields(text)
	if python {
		parts = strings.Split(strings.ReplaceAll(text, " ", ""), ",")
	}
	for _, part := range parts {
		m := comparator.FindStringSubmatch(part)
		if m == nil {
			return nil
		}
		sign, limit, wild := m[1], numeric(m[2]), m[3] != ""
		same := func(count int) func([]int) bool { // The first numbers are the same.
			return func(v []int) bool {
				for i := range count {
					x := 0
					if i < len(v) {
						x = v[i]
					}
					if i < len(limit) && x != limit[i] {
						return false
					}
				}
				return true
			}
		}
		atLeast := func(v []int) bool { return compare(v, limit) >= 0 }
		and := func(a, b func([]int) bool) func([]int) bool { return func(v []int) bool { return a(v) && b(v) } }
		others := []string{"~=", "==", "!="} // The signs of the other one.
		if python {
			others = []string{"^", "~", "=", ""}
		}
		if slices.Contains(others, sign) || wild && sign != "" && sign != "==" && sign != "!=" && sign != "=" {
			return nil
		}
		switch sign {
		case "", "=":
			if len(limit) >= 3 {
				tests = append(tests, func(v []int) bool { return compare(v, limit) == 0 })
			} else {
				tests = append(tests, same(len(limit)))
			}
		case "==", "!=":
			test := func(v []int) bool { return compare(v, limit) == 0 }
			if wild {
				test = same(len(limit))
			}
			if sign == "!=" {
				equal := test
				test = func(v []int) bool { return !equal(v) }
			}
			tests = append(tests, test)
		case "^":
			count := 1
			for count < len(limit) && limit[count-1] == 0 {
				count++
			}
			tests = append(tests, and(atLeast, same(count)))
		case "~":
			tests = append(tests, and(atLeast, same(min(2, len(limit)))))
		case "~=":
			if len(limit) < 2 {
				return nil
			}
			tests = append(tests, and(atLeast, same(len(limit)-1)))
		case ">=":
			tests = append(tests, atLeast)
		case "<":
			tests = append(tests, func(v []int) bool { return compare(v, limit) < 0 })
		case ">", "<=":
			if !python && len(limit) < 3 {
				return nil // npm reads these in its own way.
			}
			more := sign == ">"
			tests = append(tests, func(v []int) bool { return compare(v, limit) > 0 == more })
		}
	}
	if len(tests) == 0 {
		return nil
	}
	return func(v []int) bool {
		return !slices.ContainsFunc(tests, func(test func([]int) bool) bool { return !test(v) })
	}
}

// choose returns the version that a range would bring: preferred when it is
// inside, as npm does, and otherwise the highest one.
func choose(versions []string, preferred string, inside func([]int) bool) string {
	best, found := []int(nil), ""
	var strange [][]int // What old versions with letters start with.
	for _, version := range versions {
		parts := numeric(version)
		if parts == nil {
			if trial.MatchString(version) || strings.ContainsAny(version, "-") {
				continue
			}
			strange = append(strange, numeric(beginning.FindString(version)))
			continue
		}
		if !inside(parts) {
			continue
		}
		if version == preferred {
			return version
		}
		if best == nil || compare(parts, best) > 0 {
			best, found = parts, version
		}
	}
	if slices.ContainsFunc(strange, func(parts []int) bool { return parts == nil || best == nil || compare(parts, best) >= 0 }) {
		return "" // It could be the one that arrives.
	}
	return found
}
