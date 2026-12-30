package intake

import "testing"

func TestRangesChooseWhatWouldArrive(t *testing.T) {
	versions := []string{"0.2.1", "0.2.5", "0.3.0", "1.0.0", "1.4.2", "1.5.0", "1.6.0-beta.1", "2.0.0", "2.1.0"}
	for text, want := range map[string]string{
		"1": "1.5.0", "1.x": "1.5.0", "1.4": "1.4.2", "^1.0.0": "1.5.0", "~1.4.0": "1.4.2", "^0.2.1": "0.2.5", ">=1.0.0 <2": "1.5.0", ">= 1.0.0 < 2.0.0": "1.5.0",
		"=1.0.0": "1.0.0", ">=1.0.0": "2.0.0", "3": "", "1 || 2": "?", "^1.0.0-beta": "?", "hola": "?", "==1.0.0,<2": "?",
	} {
		got := "?"
		if inside := within(text, false); inside != nil {
			got = choose(versions, "2.0.0", inside) // The one marked as the latest goes first.
		}
		if got != want {
			t.Errorf("npm %q = %q, want %q", text, got, want)
		}
	}
	versions = []string{"1.0", "1.4.2", "1.4.10", "1.5", "2.0rc1", "2.0", "2.0.1.1"}
	for text, want := range map[string]string{
		">=1.4": "2.0.1.1", ">=1.4,<2": "1.5", "~=1.4.2": "1.4.10", "~=1.4": "1.5", "==1.4.*": "1.4.10", "!=2.0.1.1": "2.0", "<=1.5": "1.5", ">1.5,<2": "", "^1": "?", "1.4": "?", "===1.4": "?",
	} {
		got := "?"
		if inside := within(text, true); inside != nil {
			got = choose(versions, "", inside)
		}
		if got != want {
			t.Errorf("PyPI %q = %q, want %q", text, got, want)
		}
	}
	for _, test := range []struct {
		text, want string
		versions   []string
	}{
		{">=2.9", "2.9.0.post0", []string{"2.8.2", "2.9.0", "2.9.0.post0"}},
		{"==2.9.0", "2.9.0", []string{"2.8.2", "2.9.0", "2.9.0.post0"}},
		{">=2024", "2026.1", []string{"2004b", "2004d", "2005k", "2024.1", "2026.1"}},
		{">=1", "", []string{"1.0", "1.0-extra.local", "2.0k"}},
	} {
		if got := choose(test.versions, "", within(test.text, true)); got != test.want {
			t.Errorf("%s of %v = %q, want %q", test.text, test.versions, got, test.want)
		}
	}
}
