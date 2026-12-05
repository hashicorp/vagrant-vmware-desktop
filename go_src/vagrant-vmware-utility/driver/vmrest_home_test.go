// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package driver

import (
	"os/user"
	"testing"
)

func TestIsWindowsSystemUser(t *testing.T) {
	cases := []struct {
		u      *user.User
		expect bool
	}{
		{&user.User{Uid: "S-1-5-18", Username: `NT AUTHORITY\SYSTEM`, Name: ""}, true},
		{&user.User{Uid: "S-1-5-18"}, true},
		{&user.User{Username: `NT AUTHORITY\SYSTEM`}, true},
		{&user.User{Name: "SYSTEM"}, true},
		{&user.User{Uid: "S-1-5-21-1-2-3-1001", Username: `HOST\vagrant`, Name: "vagrant"}, false},
		{nil, false},
	}
	for i, c := range cases {
		if r := isWindowsSystemUser(c.u); r != c.expect {
			t.Errorf("case %d: isWindowsSystemUser(%+v) = %v, expected %v", i, c.u, r, c.expect)
		}
	}
}

func TestSystem32PathPattern(t *testing.T) {
	cases := map[string]string{
		`C:\WINDOWS\system32\config\systemprofile`: `C:\WINDOWS\SysWOW64\config\systemprofile`,
		`C:\Windows\System32\config\systemprofile`: `C:\Windows\SysWOW64\config\systemprofile`,
		`C:\Users\vagrant`:                         `C:\Users\vagrant`,
		`C:\notsystem32x\foo`:                      `C:\notsystem32x\foo`,
	}
	for in, expect := range cases {
		if r := system32PathPattern.ReplaceAllString(in, `${1}SysWOW64${2}`); r != expect {
			t.Errorf("replace(%q) = %q, expected %q", in, r, expect)
		}
	}
}
