package main

import "strings"

// Where the OS says whether it wants less motion. Each watchSystemMotion
// answers what it says now, whether it says anything at all, and hands every
// later change to onChange.

// The freedesktop appearance portal's reduced-motion value that asks for it.
const portalReduceMotion = 1

// reduceMotionOutput maps the output of `defaults read
// com.apple.universalaccess reduceMotion` to whether it asks for less motion.
func reduceMotionOutput(out string) bool { return strings.TrimSpace(out) == "1" }

// clientAreaAnimationReduces maps Windows' SPI_GETCLIENTAREAANIMATION BOOL: 0
// is the animation effects turned off.
func clientAreaAnimationReduces(on int32) bool { return on == 0 }

// portalMotion is one settings key read off the portal: whether value asks for
// less motion, and whether it is an answer at all.
func portalMotion(namespace, key string, value any) (reduce, ok bool) {
	switch {
	case namespace == "org.freedesktop.appearance" && key == "reduced-motion":
		v, ok := value.(uint32)
		return v == portalReduceMotion, ok
	case namespace == "org.gnome.desktop.a11y.interface" && key == "reduced-motion":
		v, ok := value.(string)
		return v == "reduce", ok
	case namespace == "org.gnome.desktop.interface" && key == "enable-animations":
		v, ok := value.(bool)
		return ok && !v, ok
	}
	return false, false
}
