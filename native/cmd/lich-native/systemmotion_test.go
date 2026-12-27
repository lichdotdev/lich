package main

import "testing"

func TestSystemMotionReadings(t *testing.T) {
	for out, want := range map[string]bool{"1\n": true, "0\n": false, "": false} {
		if got := reduceMotionOutput(out); got != want {
			t.Errorf("reduceMotionOutput(%q) = %v; want %v", out, got, want)
		}
	}
	for on, want := range map[int32]bool{0: true, 1: false} {
		if got := clientAreaAnimationReduces(on); got != want {
			t.Errorf("clientAreaAnimationReduces(%d) = %v; want %v", on, got, want)
		}
	}
}

func TestPortalMotion(t *testing.T) {
	const fd, a11y, gnome = "org.freedesktop.appearance", "org.gnome.desktop.a11y.interface", "org.gnome.desktop.interface"
	cases := []struct {
		namespace, key string
		value          any
		reduce, ok     bool
	}{
		{fd, "reduced-motion", uint32(1), true, true},
		{fd, "reduced-motion", uint32(0), false, true},
		{a11y, "reduced-motion", "reduce", true, true},
		{a11y, "reduced-motion", "no-preference", false, true},
		{gnome, "enable-animations", false, true, true},
		{gnome, "enable-animations", true, false, true},
		{gnome, "enable-animations", "no", false, false},
		{fd, "color-scheme", uint32(1), false, false},
	}
	for _, c := range cases {
		reduce, ok := portalMotion(c.namespace, c.key, c.value)
		if reduce != c.reduce || ok != c.ok {
			t.Errorf("portalMotion(%s, %s, %v) = %v, %v; want %v, %v", c.namespace, c.key, c.value, reduce, ok, c.reduce, c.ok)
		}
	}
}
