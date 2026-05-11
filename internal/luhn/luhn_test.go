package luhn

import "testing"

func TestValid(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"", false},
		{"0", true},
		{"12345678903", true},
		{"9278923470", true},
		{"346436439", true},
		{"2377225624", true},
		{"12345678901", false},
		{"abc", false},
		{"123 456", false},
	}
	for _, c := range cases {
		if got := Valid(c.in); got != c.want {
			t.Errorf("Valid(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
