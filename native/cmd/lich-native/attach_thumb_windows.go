package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

// winThumbScript writes a file's picture: a PDF's first page drawn by
// Windows.Data.Pdf, since the shell pictures a PDF only with a reader that
// registers for it, and any other file's shell thumbnail. A generic icon is
// no picture. PowerShell has no await, hence AsTask by reflection.
const winThumbScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
[void][Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
[void][Windows.Storage.FileProperties.StorageItemThumbnail, Windows.Storage, ContentType = WindowsRuntime]
[void][Windows.Storage.Streams.InMemoryRandomAccessStream, Windows.Storage.Streams, ContentType = WindowsRuntime]
[void][Windows.Data.Pdf.PdfDocument, Windows.Data.Pdf, ContentType = WindowsRuntime]
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 }
$ofResult = $asTask | Where-Object { $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' } | Select-Object -First 1
$ofAction = $asTask | Where-Object { $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction' } | Select-Object -First 1
function Await($op, $type) { $ofResult.MakeGenericMethod($type).Invoke($null, @($op)).GetAwaiter().GetResult() }
$edge = [uint32]$env:LICH_THUMB_EDGE
$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($env:LICH_THUMB_FILE)) ([Windows.Storage.StorageFile])
if ($file.FileType -eq '.pdf') {
	$page = (Await ([Windows.Data.Pdf.PdfDocument]::LoadFromFileAsync($file)) ([Windows.Data.Pdf.PdfDocument])).GetPage(0)
	$options = New-Object Windows.Data.Pdf.PdfPageRenderOptions
	if ($page.Size.Width -gt $page.Size.Height) { $options.DestinationWidth = $edge } else { $options.DestinationHeight = $edge }
	$picture = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
	[void]$ofAction.Invoke($null, @($page.RenderToStreamAsync($picture, $options))).GetAwaiter().GetResult()
} else {
	$picture = Await ($file.GetThumbnailAsync([Windows.Storage.FileProperties.ThumbnailMode]::SingleItem, $edge)) ([Windows.Storage.FileProperties.StorageItemThumbnail])
	if ($null -eq $picture -or $picture.Type -ne [Windows.Storage.FileProperties.ThumbnailType]::Image) { exit 0 }
}
$from = [System.IO.WindowsRuntimeStreamExtensions]::AsStreamForRead($picture.GetInputStreamAt(0))
$to = [System.IO.File]::Create($env:LICH_THUMB_OUT)
$from.CopyTo($to)
$to.Close()`

// writeThumb has Windows write path's picture in dir, PowerShell's window
// hidden. The paths go in the environment, so none is read as script.
func writeThumb(ctx context.Context, path, dir string) error {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodePowerShell(winThumbScript))
	cmd.Env = append(os.Environ(),
		"LICH_THUMB_FILE="+filepath.FromSlash(path),
		"LICH_THUMB_OUT="+filepath.Join(dir, "thumb"),
		"LICH_THUMB_EDGE="+strconv.Itoa(thumbEdge),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd.Run()
}
