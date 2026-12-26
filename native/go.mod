module github.com/lichdotdev/lich/native

go 1.27.0

require (
	gioui.org v0.10.3
	gioui.org/x v0.10.3
	github.com/coder/websocket v1.8.14
	github.com/creack/pty v1.1.24
	github.com/go-text/typesetting v0.3.5
	github.com/godbus/dbus/v5 v5.2.2
	github.com/lichdotdev/gio-driver v0.0.0-20261111143827-fb7064d51698
	github.com/lichdotdev/godemirror v0.17.0
	github.com/lichdotdev/lich v0.0.0
	github.com/lichdotdev/lich/extension v0.4.0
	github.com/neovim/go-client v1.2.1
	github.com/yuin/goldmark v1.4.13
	golang.org/x/exp/shiny v0.0.0-20261009195045-ca0d7ba23607
	golang.org/x/image v0.47.0
	golang.org/x/sys v0.49.0
)

require (
	gioui.org/shader v1.0.9 // indirect
	github.com/alecthomas/chroma/v2 v2.27.0 // indirect
	github.com/dlclark/regexp2/v2 v2.2.1 // indirect
	golang.org/x/exp v0.0.0-20250408133849-7e4ce0ab07d0 // indirect
	golang.org/x/net v0.55.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

// lichdotdev/gio, branch lich, carries what gioui.org lacks: app.DropEvent
// (external file drop), Window.Activate (raising the window on Wayland), word
// deletion with Ctrl off macOS, Wayland fixes for EGL vsync, clipboard reads (a
// read the clipboard refuses answered empty on X11 too), a high-resolution
// wheel's fractions of a notch scaled like whole notches and a notch on X11
// scrolling as far as on Wayland,
// pointer.Leave and the cursor (cursor-shape-v1), an undecorated window that
// moves, resizes and maximizes on Wayland and X11, app.TrafficLights (macOS's
// buttons on an undecorated window), the Editor's scroll offset (the
// textarea's scrollbar), text.WithOutsideCollection (the runes a shaper's
// faces lack, which loads the CJK faces when CJK text first comes up), and
// frames redrawn in part (an op diff into a framebuffer the renderer keeps,
// opted into with GIO_DAMAGE=on, which is also the only time a frame's
// operations are diffed), pointer.Event.WindowPosition (a widget's place in the
// window without watching motion), input.Source.Origin (where a widget sat in
// the last frame), a double click window of 400 ms, the flip model on
// Windows, app.PreferX11 with focus kept while a child X11 window holds the
// keyboard (the web view's page), and Vulkan before EGL on X11 (NVIDIA's EGL
// hangs under XWayland) with a present on a stale surface or a lost device
// dropping the frame rather than the window, Vulkan reusing released buffers
// and textures (NVIDIA makes every allocation a kernel call), a suboptimal
// swapchain's acquired image kept, with a bounded acquire (a resize under
// XWayland leaked one per resize until the window froze), paths cached by
// their content rather than their place in the frame's ops (a border drawn
// again unchanged was stroked and uploaded again every frame), and no Vulkan
// barrier between reads of a texture (one a draw, a tenth of the CPU in
// NVIDIA's driver), and input.KeepOp with Source.Queued (input and frame
// requests still reaching the widgets of a subtree a frame replays from a
// cache), and a surface refresh the window system is not ready for retried
// (the window stayed black after a resize under XWayland), and emoji
// sequences drawn whole with the color emoji face (a text face covering the
// first rune drew them monochrome) with the text's own space beside them, and,
// from upstream (gioui/gio@a0122173b0), a transfer that outlives its source (a
// dragged item taken off screen crashed the window), and detectable auto-repeat on X11 (a held key
// arrived as a release and a press for each repeat), and a path that comes back
// on screen kept in that cache (it was rebuilt every frame from then on), a
// peak frame's vertices given back, and no Vulkan bind of what is already bound
// (a descriptor set was written for every draw), and Vulkan presents and image
// transitions that wait for what they need, with the surface refreshed for
// every new frame size (a resize could lose the device on NVIDIA), and rounded
// clips stencilled at their corners alone, with fades drawn straight onto the
// window (each filled several times the window's area every frame). Every patch of ours lands on that branch.
replace gioui.org => github.com/lichdotdev/gio v0.0.0-20261226211218-d91963406f69

replace github.com/lichdotdev/lich => ../

replace github.com/lichdotdev/lich/extension => ../extension

// lichdotdev/gio-x, branch lich, is gioui.org/x with styledtext painting
// bitmap glyphs (the chat's markdown drew no color emoji) and laying out lines
// that mix fonts or have accents (words after an emoji were not drawn).
replace gioui.org/x => github.com/lichdotdev/gio-x v0.0.0-20261223192307-4a8a69d9007f
