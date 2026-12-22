// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package i18n

import (
	"embed"
	"strings"
	"sync"

	"github.com/leonelquinteros/gotext"
)

// Translator is an alias of gotext.Locale so that xgotext recognizes tr.Get
// calls when extracting translatable strings.
type Translator = gotext.Locale

const (
	Domain = "selenite"

	DefaultLanguage = "en"
)

//go:embed po
var poFS embed.FS

var (
	registryMu sync.Mutex
	registry   = map[string]*Translator{}
)

func New(lang string) *Translator {
	lang = gotext.SimplifiedLocale(lang)

	registryMu.Lock()
	defer registryMu.Unlock()

	if tr, ok := registry[lang]; ok {
		return tr
	}
	tr := gotext.NewLocaleFSWithPath(lang, poFS, "po")
	tr.AddDomain(Domain)
	tr.SetDomain(Domain)
	registry[lang] = tr
	return tr
}

func FromEnviron(environ []string) *Translator {
	return New(LanguageFromEnviron(environ))
}

func LanguageFromEnviron(environ []string) string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		lang := environValue(environ, key)
		if lang == "" {
			continue
		}
		lang = gotext.SimplifiedLocale(lang)
		if lang == "C" || lang == "POSIX" {
			return DefaultLanguage
		}
		return lang
	}
	return DefaultLanguage
}

func environValue(environ []string, key string) string {
	for _, entry := range environ {
		name, value, ok := strings.Cut(entry, "=")
		if ok && name == key {
			return value
		}
	}
	return ""
}
