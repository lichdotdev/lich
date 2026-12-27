package main

import "testing"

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
