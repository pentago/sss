// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package googlereader

import "testing"

func TestParseItemID(t *testing.T) {
	valid := map[string]int64{
		"12345":                           12345,
		"000000000000048c":                0x48c,
		ItemIDPrefix + "00000000148b9369": 0x148b9369,
		ItemIDPrefix + "2f2":              0x2f2,
	}
	for in, want := range valid {
		if got, err := parseItemID(in); err != nil || got != want {
			t.Errorf("parseItemID(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0", "-5", "+5", "12x", " 12", ItemIDPrefix + "2f2zz", ItemIDPrefix + "0", ItemIDPrefix + "-1", "ffffffffffffffff"} {
		if got, err := parseItemID(in); err == nil {
			t.Errorf("parseItemID(%q) = %d, want error", in, got)
		}
	}
}

func TestCheckAndSimplifyTags(t *testing.T) {
	read, unread := Stream{Type: ReadStream}, Stream{Type: KeptUnreadStream}
	ok := []struct{ add, remove []Stream }{
		{[]Stream{read}, []Stream{unread}},
		{[]Stream{unread}, []Stream{read}},
		{[]Stream{read, read}, nil},
	}
	for _, c := range ok {
		if _, err := checkAndSimplifyTags(c.add, c.remove); err != nil {
			t.Errorf("%v: unexpected error %v", c, err)
		}
	}
	bad := []struct{ add, remove []Stream }{
		{[]Stream{read, unread}, nil},
		{[]Stream{unread, read}, nil},
		{[]Stream{read}, []Stream{read}},
		{[]Stream{unread}, []Stream{unread}},
	}
	for _, c := range bad {
		if _, err := checkAndSimplifyTags(c.add, c.remove); err == nil {
			t.Errorf("%v: expected error", c)
		}
	}
}
