package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/extension"
	exti18n "github.com/lichdotdev/lich/extension/i18n"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// catalogPlatforms are the builds a listing can carry, in the order the
// detail lists them. The names are the systems' own, left untranslated like a
// provider's.
var catalogPlatforms = []struct{ key, name string }{
	{"linux_amd64", "Linux x64"},
	{"linux_arm64", "Linux ARM"},
	{"darwin_arm64", "macOS Apple Silicon"},
	{"darwin_amd64", "macOS Intel"},
	{"windows_amd64", "Windows x64"},
	{"windows_arm64", "Windows ARM"},
}

// platformName is a build key's name, the key itself for one not listed.
func platformName(key string) string {
	for _, p := range catalogPlatforms {
		if p.key == key {
			return p.name
		}
	}
	return key
}

// systemName is the operating system of a build key, the card's Not for.
func systemName(key string) string {
	os, _, _ := strings.Cut(key, "_")
	switch os {
	case "linux":
		return "Linux"
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	}
	return os
}

// catalogText is a translation the catalog carries, by language tag, in the
// interface language, then English, then the entry's own.
func catalogText[T any](byTag map[string]T, pick func(T) string, own string) string {
	tags := slices.Collect(maps.Keys(byTag))
	for _, want := range []string{string(i18n.Current()), exti18n.Source} {
		if tag := exti18n.Match(want, tags); tag != "" {
			if text := pick(byTag[tag]); text != "" {
				return text
			}
		}
	}
	return own
}

func entryName(e extension.CatalogEntry) string {
	return catalogText(e.Translations, func(t extension.CatalogText) string { return t.Name }, e.Name)
}

func entryDescription(e extension.CatalogEntry) string {
	return catalogText(e.Translations, func(t extension.CatalogText) string { return t.Description }, e.Description)
}

func entryMatches(e extension.CatalogEntry, query string) bool {
	for _, field := range []string{entryName(e), entryDescription(e), e.Publisher, e.ID} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

// byRelease orders listings by their release, the newest first, then by name.
func byRelease(a, b extension.CatalogEntry) int {
	return cmp.Or(strings.Compare(b.Released, a.Released), strings.Compare(strings.ToLower(entryName(a)), strings.ToLower(entryName(b))))
}

// releasedDate is an entry's release day, as the history graph writes one.
func releasedDate(released string) string {
	t, err := time.Parse(time.RFC3339, released)
	if err != nil {
		return released
	}
	return t.Local().Format("Jan 2, 2006")
}

// installedAs is the installed extension with the entry's id.
func installedAs(list []backend.Extension, id string) (backend.Extension, bool) {
	i := slices.IndexFunc(list, func(x backend.Extension) bool { return x.ID == id })
	if i < 0 {
		return backend.Extension{}, false
	}
	return list[i], true
}
