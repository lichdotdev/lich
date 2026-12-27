package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"math"
	"path/filepath"
	"strconv"
	"unicode"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The Appearance settings beyond the theme, as backend settings. Renaming a key
// would orphan what is already stored under it.
const (
	zoomKey             = "lich.appearance.zoom"
	browserZoomKey      = "lich.browser.zoom"
	terminalFontSizeKey = "lich.terminal.fontSize"
	terminalFontKey     = "lich.terminal.font"
	editorFontSizeKey   = "lich.editor.fontSize"
	editorFontKey       = "lich.editor.font"
	uiFontKey           = "lich.appearance.font"
	costBudgetKey       = "lich.footer.costBudget"
	closeActionKey      = "window.closeAction"
	copyOnSelectKey     = "lich.terminal.copyOnSelect"
	windowButtonsKey    = "window.buttons"
	reduceMotionKey     = "lich.appearance.reduceMotion"
	chatWidthKey        = "lich.chat.width"
	chatVerbsKey        = "lich.chat.verbs"
	backdropKey         = "lich.appearance.backdrop"
	grainStrengthKey    = "lich.appearance.backdrop.grainStrength"
	pictureKey          = "lich.appearance.backdrop.picture"
)

// Bounds and steps for the zoom and the font sizes.
const (
	zoomMin             = 0.5
	zoomMax             = 2
	zoomStep            = 0.1
	defaultZoom         = 1
	terminalFontSizeMin = 8
	terminalFontSizeMax = 32
	terminalFontStep    = 1
	defaultTerminalSize = 14
	editorFontSizeMin   = 8
	editorFontSizeMax   = 32
	defaultEditorSize   = 14
)

// The values the close action setting takes.
const (
	closeAsk        = "ask"
	closeBackground = "background"
	closeQuit       = "quit"
)

// The values the window buttons setting takes.
const (
	windowButtonsSystem = "system"
	windowButtonsShow   = "show"
	windowButtonsHide   = "hide"
)

// The values the reduce motion setting takes.
const (
	reduceMotionSystem = "system"
	reduceMotionOn     = "on"
	reduceMotionOff    = "off"
)

// The values the chat width setting takes.
const (
	chatWidthComfortable = "comfortable"
	chatWidthWide        = "wide"
	chatWidthFull        = "full"
)

// The values the backdrop setting takes.
const (
	backdropGrain   = "grain"
	backdropNone    = "none"
	backdropPicture = "picture"
)

// chatBoxWide is Wide's cap on the chat column, a third past Comfortable's
// chatBoxMax.
const chatBoxWide = unit.Dp(1280)

// appearancePrefs are the Appearance values the window applies.
type appearancePrefs struct {
	zoom        float64
	browserZoom float64
	fontSize    int
	// The fonts are "" for System: the system's monospace for the terminal and
	// the code views, and its sans for the interface.
	font           string
	editorFontSize int
	editorFont     string
	uiFont         string
	budget         float64 // 0 is no ceiling
	closeAction    string
	copyOnSelect   bool
	windowButtons  string
	reduceMotion   string
	chatWidth      string
	chatVerbs      string // "" is the interface language's
	backdrop       string
	grainStrength  float64
	picture        pictureLook
}

// clampZoom bounds a zoom and snaps it to one decimal.
func clampZoom(v float64) float64 {
	return math.Round(math.Min(zoomMax, math.Max(zoomMin, v))*10) / 10
}

func clampTerminalFontSize(v int) int { return min(terminalFontSizeMax, max(terminalFontSizeMin, v)) }

func clampEditorFontSize(v int) int { return min(editorFontSizeMax, max(editorFontSizeMin, v)) }

// systemOr is family, or the fontconfig alias for the system's when it is
// "".
func systemOr(family, alias string) string {
	if family == "" {
		return alias
	}
	return family
}

func (p appearancePrefs) terminalFamily() string { return systemOr(p.font, fonts.SystemMono) }

func (p appearancePrefs) codeFamily() string { return systemOr(p.editorFont, fonts.SystemMono) }

// clampCostBudget keeps a budget in cents, never negative, and none for what is
// not a number.
func clampCostBudget(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(math.Max(0, v)*100) / 100
}

// closeActionOf reads the stored close action: nothing stored, or a value from
// a newer lich, asks.
func closeActionOf(stored string) string {
	switch stored {
	case closeBackground, closeQuit:
		return stored
	}
	return closeAsk
}

// closeQuits reports whether closing quits: with no session running, or quit as
// the kept answer, it does; otherwise the user is asked.
func closeQuits(action string, live int) bool { return live == 0 || action == closeQuit }

// copyOnSelectOf reads the stored copy on select: it is on until stored off,
// including for a value that is not a boolean.
func copyOnSelectOf(stored string) bool {
	on, err := strconv.ParseBool(stored)
	return stored == "" || err != nil || on
}

// windowButtonsOf reads the stored window buttons setting: nothing stored, or
// a value from a newer lich, follows the system.
func windowButtonsOf(stored string) string {
	switch stored {
	case windowButtonsShow, windowButtonsHide:
		return stored
	}
	return windowButtonsSystem
}

// reduceMotionOf reads the stored choice: nothing stored, or a value from a
// newer lich, follows the system.
func reduceMotionOf(stored string) string {
	return oneOf(stored, reduceMotionSystem, reduceMotionOn, reduceMotionOff)
}

// reducesMotion is whether the window draws without motion under choice, with
// system what the OS asks for.
func reducesMotion(choice string, system bool) bool {
	return choice == reduceMotionOn || choice != reduceMotionOff && system
}

// chatWidthOf reads the stored chat width: nothing stored, or a value from a
// newer lich, is Comfortable.
func chatWidthOf(stored string) string {
	switch stored {
	case chatWidthWide, chatWidthFull:
		return stored
	}
	return chatWidthComfortable
}

// backdropOf reads the stored backdrop: nothing stored, or a value from a
// newer lich, is Grain.
func backdropOf(stored string) string {
	return oneOf(stored, backdropGrain, backdropNone, backdropPicture)
}

// chatBox is the widest the chat column grows under choice, 0 for no cap.
func chatBox(choice string) unit.Dp {
	switch choice {
	case chatWidthWide:
		return chatBoxWide
	case chatWidthFull:
		return 0
	}
	return chatBoxMax
}

// parseNumber parses raw; what does not parse is the fallback.
func parseNumber(raw string, fallback float64) float64 {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return v
}

// loadAppearancePrefs reads the stored values.
func loadAppearancePrefs(ctx context.Context, c *backend.Client) (appearancePrefs, error) {
	raw := map[string]string{}
	for _, key := range []string{zoomKey, browserZoomKey, terminalFontSizeKey, terminalFontKey, editorFontSizeKey, editorFontKey, uiFontKey, costBudgetKey, closeActionKey, copyOnSelectKey, windowButtonsKey, reduceMotionKey, chatWidthKey, chatVerbsKey, backdropKey, grainStrengthKey, pictureKey} {
		v, err := c.GetSetting(ctx, key, "")
		if err != nil {
			return appearancePrefs{}, err
		}
		raw[key] = v
	}
	p := appearancePrefs{
		zoom:           clampZoom(parseNumber(raw[zoomKey], defaultZoom)),
		browserZoom:    clampZoom(parseNumber(raw[browserZoomKey], defaultZoom)),
		fontSize:       clampTerminalFontSize(int(math.Round(parseNumber(raw[terminalFontSizeKey], defaultTerminalSize)))),
		font:           raw[terminalFontKey],
		editorFontSize: clampEditorFontSize(int(math.Round(parseNumber(raw[editorFontSizeKey], defaultEditorSize)))),
		editorFont:     raw[editorFontKey],
		uiFont:         raw[uiFontKey],
		budget:         clampCostBudget(parseNumber(raw[costBudgetKey], 0)),
		closeAction:    closeActionOf(raw[closeActionKey]),
		copyOnSelect:   copyOnSelectOf(raw[copyOnSelectKey]),
		windowButtons:  windowButtonsOf(raw[windowButtonsKey]),
		reduceMotion:   reduceMotionOf(raw[reduceMotionKey]),
		chatWidth:      chatWidthOf(raw[chatWidthKey]),
		chatVerbs:      raw[chatVerbsKey],
		backdrop:       backdropOf(raw[backdropKey]),
		grainStrength:  clampUnit(parseNumber(raw[grainStrengthKey], backdropOpacity)),
		picture:        pictureLookOf(raw[pictureKey]),
	}
	return p, nil
}

// loadAppearance reads the Appearance values and applies them before the
// first frame; Settings hands every later change to applyAppearance.
func (u *window) loadAppearance() error {
	p, err := loadAppearancePrefs(u.ctx, u.client)
	if err != nil {
		return err
	}
	u.settings.look.prefs, u.settings.look.apply, u.settings.look.bd.pictures = p, u.applyAppearance, &u.pictures
	u.applyAppearance(p)
	return nil
}

// fontFailure is the error toast for a font the window could not draw in.
func fontFailure(title string) ui.Toast {
	return ui.Toast{Variant: ui.ToastError, Title: title}
}

// applyAppearance puts p on screen: the interface and page zooms, the terminals'
// font, and the ceiling the cost readout colours against.
func (u *window) applyAppearance(p appearancePrefs) {
	u.reduceMotion = p.reduceMotion
	u.zoom, u.browserZoom, u.chatWidth, u.chatVerbs, u.backdropStyle = p.zoom, p.browserZoom, p.chatWidth, p.chatVerbs, p.backdrop
	u.grainStrength = float32(p.grainStrength)
	u.pictures.setLook(p.picture)
	if u.caption.Load().leftReserve > 0 {
		u.win.Option(app.TrafficLights(trafficLightsBar(p)))
	}
	if err := u.terms.setFont(p.terminalFamily(), unit.Sp(p.fontSize)); err != nil {
		u.toaster.Show(fontFailure(i18n.T("settings.appearancePrefs.terminalFontFailed", i18n.Args{"family": p.terminalFamily(), "error": backend.ErrorText(err)})))
	}
	if err := u.setCodeFont(p.codeFamily(), unit.Sp(p.editorFontSize)); err != nil {
		u.toaster.Show(fontFailure(i18n.T("settings.appearancePrefs.editorFontFailed", i18n.Args{"family": p.codeFamily(), "error": backend.ErrorText(err)})))
	}
	if err := u.setInterfaceFonts(interfaceFonts{sans: p.uiFont, mono: p.codeFamily()}); err != nil {
		u.toaster.Show(fontFailure(i18n.T("settings.appearancePrefs.uiFontFailed", i18n.Args{"family": systemOr(p.uiFont, fonts.SystemSans), "error": backend.ErrorText(err)})))
	}
	u.footer.setBudget(p.budget)
	u.terms.setCopyOnSelect(p.copyOnSelect)
	u.win.Invalidate()
}

// trafficLightsBar is the title bar macOS centers its traffic lights in; none
// hides them.
func trafficLightsBar(p appearancePrefs) unit.Dp {
	if p.windowButtons == windowButtonsHide {
		return 0
	}
	return topbarHeight * unit.Dp(p.zoom)
}

// setCodeFont redraws the stage editors and both review panels in family at
// size.
func (u *window) setCodeFont(family string, size unit.Sp) error {
	u.extension.setCodeFont(family, size)
	u.editors.setFont(family, size)
	if err := u.review.setFont(family, size); err != nil {
		return err
	}
	return u.pulls.setCodeFont(family, size)
}

// onestFamily is the bundled interface face, offered beside the installed
// families.
const onestFamily = "Onest"

// interfaceFonts are the interface's two faces as stored, its sans ("" for
// System) and its monospace, the code's family, the language its CJK faces
// are picked for, and whether the shaper holds them: from the start for a
// CJK language, and for any other once Han, kana or Hangul has come up on
// screen (noteOutsideFaces), since a CJK face is tens of megabytes; and
// whether NotoColorEmoji had been downloaded in this run (fetchEmojiFont).
type interfaceFonts struct {
	sans, mono string
	language   i18n.Locale
	han, emoji bool
}

// setInterfaceFonts builds the interface's shaper again when its sans or its
// monospace changed: System's sans for "", Onest from the binary, any other
// through fonts.Load, the code's family for the paths, file names and
// counts the interface sets in monospace, and hanFaces for the CJK the
// other two cannot draw, in the current interface language's own shapes.
func (u *window) setInterfaceFonts(want interfaceFonts) error {
	want.language = i18n.Current()
	want.han = u.cjkSeen.Load() || isCJKLanguage(want.language)
	want.emoji = u.emojiFetched.Load()
	if u.uiFonts != nil && *u.uiFonts == want {
		return nil
	}
	sans, sansTypeface, err := uiFaces(want.sans)
	if err != nil {
		return err
	}
	mono, err := gioterm.Faces(want.mono)
	if err != nil {
		return err
	}
	var han []font.FontFace
	if want.han {
		if han, err = hanFaces(want.language); err != nil {
			return err
		}
	}
	emoji, err := fonts.Emoji()
	if err != nil {
		return err
	}
	collection := append(append(append(append(gofont.Collection(), sans...), mono...), han...), emoji...)
	shaper := text.NewShaper(text.WithCollection(collection), text.WithOutsideCollection(u.noteOutsideFaces))
	u.th.Shaper, u.theme.Shaper = shaper, shaper
	u.theme.Sans, u.theme.Mono = sansTypeface, mono[0].Font.Typeface
	u.uiFonts = &want
	if want.han {
		u.cjkFaces.Store(nil)
	}
	return nil
}

// noteOutsideFaces hears of a rune the interface's faces lack, which the
// shaper meanwhile draws with a system font if one has it. The first Han,
// kana or Hangul has followLanguage build the shaper again with the CJK
// faces; it runs inside a layout, which a new shaper must not replace, so it
// only marks it and asks for a frame. The faces are parsed first, off the
// frame: read inside it they held the window for over 100 ms. cjkFaces keeps
// them until the shaper has them.
func (u *window) noteOutsideFaces(r rune) {
	if !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
		return
	}
	if !u.cjkAsked.CompareAndSwap(false, true) {
		return
	}
	language := i18n.Current()
	go func() {
		// setInterfaceFonts reads them again, shared while held here, and
		// tells the person of an error.
		faces, _ := hanFaces(language)
		u.cjkFaces.Store(&faces)
		u.cjkSeen.Store(true)
		u.win.Invalidate()
	}()
}

func isCJKLanguage(l i18n.Locale) bool {
	switch l {
	case i18n.ZhCN, i18n.JA, i18n.KO:
		return true
	}
	return false
}

// reloadInterfaceFonts builds the interface's shaper again from the same
// stored fonts, for a CJK font downloaded since.
func (u *window) reloadInterfaceFonts() error {
	want := *u.uiFonts
	u.uiFonts = nil
	return u.setInterfaceFonts(want)
}

// hanFaces are the faces the shaper falls back to for CJK: an installed one
// for the interface's language (Simplified Chinese's for a language that is
// not CJK), else the Noto Sans set lich downloaded for it, else none. A
// download that no longer hashes right counts as none, so choosing the
// language offers it again.
func hanFaces(language i18n.Locale) ([]font.FontFace, error) {
	installed, err := fonts.InstalledHan(string(language))
	if err != nil || len(installed) > 0 {
		return installed, err
	}
	dir, err := fonts.DownloadDir()
	if err != nil {
		return nil, err
	}
	family, files := fonts.NotoSansFor(string(language))
	downloaded, err := fonts.LoadDownloaded(files, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		log.Printf("fonts: downloaded %s unusable: %v", family, err)
		return nil, nil
	}
	return downloaded, nil
}

func uiFaces(stored string) ([]font.FontFace, font.Typeface, error) {
	if stored == onestFamily {
		faces, err := fonts.Faces()
		return faces, fonts.Sans, err
	}
	family := systemOr(stored, fonts.SystemSans)
	faces, err := fonts.Load(family)
	return faces, font.Typeface(family), err
}

// fetchEmojiFont downloads NotoColorEmoji when it is not in the font cache
// yet, so emoji look the same on every system; the system's own emoji font
// draws them meanwhile, and offline. A machine that already has the download
// draws with it from the first frame (fonts.EmojiFile), so the shaper is only
// built again when this run fetched it.
func (u *window) fetchEmojiFont() {
	dir, err := fonts.DownloadDir()
	if err != nil {
		log.Printf("fonts: emoji download: %v", err)
		return
	}
	if path, _ := fonts.EmojiFile(); path == filepath.Join(dir, fonts.NotoColorEmoji.Name) {
		return
	}
	if err := fonts.Fetch(u.ctx, []fonts.RemoteFile{fonts.NotoColorEmoji}, dir, func(int64, int64) {}); err != nil {
		log.Printf("fonts: emoji download: %v", err)
		return
	}
	u.emojiFetched.Store(true)
	u.win.Invalidate()
}
