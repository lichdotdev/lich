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
	portal := conn.Object(portalService, portalPath)
	read := func() (bool, bool) {
		return readPortalMotion(func(namespace, key string) (any, error) {
			var v dbus.Variant
			err := portal.Call(portalSettings+".ReadOne", 0, namespace, key).Store(&v)
			return v.Value(), err
		})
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

// readPortalMotion asks readOne for each of motionKeys, stopping at a portal
// that does not answer.
func readPortalMotion(readOne func(namespace, key string) (any, error)) (reduce, reported bool) {
	if portalSilent {
		return false, false
	}
	for _, k := range motionKeys {
		value, err := readOne(k.namespace, k.key)
		if portalDead(err) {
			break
		}
		if err != nil {
			continue
		}
		less, ok := portalMotion(k.namespace, k.key, value)
		reduce, reported = reduce || less, reported || ok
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
