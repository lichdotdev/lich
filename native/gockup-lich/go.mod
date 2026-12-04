module github.com/lichdotdev/lich/native/gockup-lich

go 1.27.0

require (
	gioui.org v0.10.3
	github.com/lichdotdev/gockup v0.1.0
	github.com/lichdotdev/godemirror v0.16.0
	github.com/lichdotdev/lich/native v0.0.0
)

require (
	gioui.org/shader v1.0.9 // indirect
	gioui.org/x v0.10.3 // indirect
	git.wow.st/gmp/jni v0.0.0-20210610011705-34026c7e22d0 // indirect
	github.com/alecthomas/chroma/v2 v2.27.0 // indirect
	github.com/dlclark/regexp2/v2 v2.2.1 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/srwiley/oksvg v0.0.0-20261130192221-7226c6c68bde // indirect
	github.com/srwiley/rasterx v0.0.0-20261128054241-78f2104be592 // indirect
	github.com/yuin/goldmark v1.4.13 // indirect
	golang.org/x/exp v0.0.0-20250408133849-7e4ce0ab07d0 // indirect
	golang.org/x/exp/shiny v0.0.0-20261009195045-ca0d7ba23607 // indirect
	golang.org/x/image v0.47.0 // indirect
	golang.org/x/net v0.55.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)

replace gioui.org => github.com/lichdotdev/gio v0.0.0-20261127143756-265ddb097d37

replace github.com/lichdotdev/lich/native => ../

replace github.com/lichdotdev/lich => ../../

replace github.com/lichdotdev/lich/extension => ../../extension
