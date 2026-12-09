//go:build windows

package library

// linksFolders is whether lich composes a folder of links to the person's
// own files: Windows grants symlinks only to some accounts, so a Crush bot
// there gets none of its servers rather than a folder missing crushrc.
const linksFolders = false
