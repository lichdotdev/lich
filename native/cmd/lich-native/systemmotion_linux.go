package main

import (
	"context"
	"log"

	"github.com/godbus/dbus/v5"
)

// motionKeys are the portal's answers, the freedesktop one first and GNOME's
// for a desktop without it.
var motionKeys = [...]struct{ namespace, key string }{
	{"org.freedesktop.appearance", "reduced-motion"},
	{"org.gnome.desktop.a11y.interface", "reduced-motion"},
	{"org.gnome.desktop.interface", "enable-animations"},
}

// watchSystemMotion reads the desktop's animation settings from the settings
// portal. A desktop whose portal has none of them does not report.
func watchSystemMotion(ctx context.Context, onChange func(reduce bool)) (reduce, reported bool) {
	conn, err := dbus.SessionBus()
	if err != nil {
		log.Printf("appearance: no session bus, animations stay on: %v", err)
		return false, false
	}
	read := func() (reduce, reported bool) {
		portal := conn.Object(portalService, portalPath)
		for _, k := range motionKeys {
			var v dbus.Variant
			if portal.Call(portalSettings+".ReadOne", 0, k.namespace, k.key).Store(&v) != nil {
				continue
			}
			less, ok := portalMotion(k.namespace, k.key, v.Value())
			reduce, reported = reduce || less, reported || ok
		}
		return reduce, reported
	}
	reduce, reported = read()
	if reported {
		go followPortalMotion(ctx, conn, func() {
			if r, ok := read(); ok {
				onChange(r)
			}
		})
	}
	return reduce, reported
}

func followPortalMotion(ctx context.Context, conn *dbus.Conn, changed func()) {
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(portalSettings), dbus.WithMatchMember("SettingChanged")); err != nil {
		log.Printf("appearance: can't follow the animation setting: %v", err)
		return
	}
	signals := make(chan *dbus.Signal, portalSignalQueue)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	for {
		select {
		case <-ctx.Done():
			return
		case s := <-signals:
			if isMotionChange(s.Body) {
				changed()
			}
		}
	}
}

// isMotionChange reports whether a SettingChanged body (namespace, key, value)
// is of one of motionKeys.
func isMotionChange(body []any) bool {
	if len(body) != 3 {
		return false
	}
	for _, k := range motionKeys {
		if body[0] == k.namespace && body[1] == k.key {
			return true
		}
	}
	return false
}
