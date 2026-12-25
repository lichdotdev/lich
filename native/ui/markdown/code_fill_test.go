package markdown

import (
	"encoding/json"
	"testing"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/themes"
)

// wantCodeContrast is WCAG's least for text of the size code is set in.
const wantCodeContrast = 4.5

func TestEveryColorOfTheLightThemeReadsOnCodesGround(t *testing.T) {
	var light struct {
		Syntax map[string]json.RawMessage `json:"syntax"`
	}
	if err := json.Unmarshal(themes.Light, &light); err != nil {
		t.Fatal(err)
	}
	th := &ui.Theme{Palette: ui.Light}
	fill := codeFill(th)
	check := func(name, css string) {
		c, err := ui.ParseColor(css)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := ui.Contrast(c, fill); got < wantCodeContrast {
			t.Errorf("%s %s is %.2f:1 on %v", name, css, got, fill)
		}
	}
	colored := 0
	for tag, raw := range light.Syntax {
		var css string
		if json.Unmarshal(raw, &css) != nil {
			var style struct{ Color string }
			if err := json.Unmarshal(raw, &style); err != nil {
				t.Fatalf("%s: %v", tag, err)
			}
			css = style.Color
		}
		if css != "" {
			colored++
			check(tag, css)
		}
	}
	if colored == 0 {
		t.Fatal("the theme colors no syntax")
	}
	for name, c := range map[string]float64{
		"text":  ui.Contrast(th.Foreground, fill),
		"prose": ui.Contrast(markdownProseColor(th), fill),
	} {
		if c < wantCodeContrast {
			t.Errorf("%s is %.2f:1", name, c)
		}
	}
}

// A dark theme's ground is the mix it always was.
func TestADarkThemesCodeGroundKeepsItsMix(t *testing.T) {
	th := &ui.Theme{Palette: ui.Dark}
	if got, want := codeFill(th), ui.MixOKLab(th.Background, th.Foreground, 0.1); got != want {
		t.Errorf("dark ground %v, want %v", got, want)
	}
}
