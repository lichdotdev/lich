package main

import (
	"context"
	"log"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SPI_GETCLIENTAREAANIMATION is Settings › Accessibility › Visual effects ›
// Animation effects (winuser.h).
const spiGetClientAreaAnimation = 0x1042

const animationPoll = 3 * time.Second

var systemParametersInfo = windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW")

// watchSystemMotion reads whether Windows' animation effects are off, polling:
// the setting's change is a window message, and Gio's window hands none on.
func watchSystemMotion(ctx context.Context, onChange func(reduce bool)) (reduce, reported bool) {
	reduce, err := readAnimationsOff()
	if err != nil {
		log.Printf("appearance: can't read the animation effects, animations stay on: %v", err)
		return false, false
	}
	go func() {
		tick := time.NewTicker(animationPoll)
		defer tick.Stop()
		for last := reduce; ; {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if now, err := readAnimationsOff(); err == nil && now != last {
					last = now
					onChange(now)
				}
			}
		}
	}()
	return reduce, true
}

func readAnimationsOff() (bool, error) {
	var on int32
	ok, _, err := systemParametersInfo.Call(spiGetClientAreaAnimation, 0, uintptr(unsafe.Pointer(&on)), 0)
	if ok == 0 {
		return false, err
	}
	return clientAreaAnimationReduces(on), nil
}
