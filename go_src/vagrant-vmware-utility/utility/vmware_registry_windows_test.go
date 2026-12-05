// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package utility

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b   string
		expect int
	}{
		{"26.0.1.25688693", "25.0.1.25219725", 1},
		{"25.0.1.25219725", "26.0.1.25688693", -1},
		{"17.6.3", "17.6.3", 0},
		{"17.6.3", "17.6.3.0", 0},
		{"17.10.0", "17.9.9", 1},
		{"", "1.0", -1},
	}
	for _, c := range cases {
		if r := compareVersions(c.a, c.b); r != c.expect {
			t.Errorf("compareVersions(%q, %q) = %d, expected %d", c.a, c.b, r, c.expect)
		}
	}
}
