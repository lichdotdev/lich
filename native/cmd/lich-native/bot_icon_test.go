package main

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/native/ui/icons"
)

func TestALichBotWearsTheFlameAndASubagentTheRobot(t *testing.T) {
	robot := icons.Lucide("bot").SVGPaths()
	if slices.Equal(icBot.SVGPaths(), robot) {
		t.Error("a lich bot still wears the robot")
	}
	if !slices.Equal(icBot.SVGPaths(), icons.BotMark().SVGPaths()) {
		t.Error("a lich bot does not wear the flame")
	}
	if !slices.Equal(icToolAgent.SVGPaths(), robot) {
		t.Error("the agent tool lost the robot")
	}
}
