package main

import (
	"context"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestMotionChangeReadsOnlyTheMotionKeys(t *testing.T) {
	for _, k := range motionKeys {
		if !isMotionChange([]any{k.namespace, k.key, nil}) {
			t.Errorf("%s %s: not a motion change", k.namespace, k.key)
		}
	}
	if isMotionChange([]any{appearanceNS, colorSchemeKey, nil}) || isMotionChange(nil) {
		t.Error("another setting read as motion")
	}
}

// A key the desktop lacks is a live portal's answer; any other failure is a
// portal that stopped answering, and each further read would wait it out.
func TestPortalMotionReadStopsAtASilentPortal(t *testing.T) {
	notFound := dbus.Error{Name: "org.freedesktop.portal.Error.NotFound"}
	noReply := dbus.Error{Name: "org.freedesktop.DBus.Error.NoReply"}
	gnomeOff := map[string]any{"org.gnome.desktop.interface": false}
	cases := []struct {
		name             string
		silent           bool
		errs             []error
		calls            int
		reduce, reported bool
	}{
		{"a missing key goes on", false, []error{notFound, notFound, nil}, 3, true, true},
		{"none of the keys", false, []error{notFound, notFound, notFound}, 3, false, false},
		{"a dead portal stops", false, []error{noReply, nil, nil}, 1, false, false},
		{"it dies midway", false, []error{notFound, noReply, nil}, 2, false, false},
		{"a failure off the bus stops", false, []error{context.DeadlineExceeded, nil, nil}, 1, false, false},
		{"silent on light and dark, never asked", true, []error{nil, nil, nil}, 0, false, false},
	}
	for _, c := range cases {
		portalSilent = c.silent
		calls := 0
		reduce, reported := readPortalMotion(func(namespace, _ string) (any, error) {
			err := c.errs[calls]
			calls++
			return gnomeOff[namespace], err
		})
		if calls != c.calls || reduce != c.reduce || reported != c.reported {
			t.Errorf("%s: %d calls, %v, %v; want %d, %v, %v", c.name, calls, reduce, reported, c.calls, c.reduce, c.reported)
		}
	}
	portalSilent = false
}
