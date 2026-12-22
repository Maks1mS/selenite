// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package i18n

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRussianCatalog(t *testing.T) {
	tr := New("ru_RU.UTF-8")

	require.Equal(t, "Показать сведения о машине", tr.Get("Show machine info"))
	require.Equal(t, "команда не найдена: nosuch", tr.Get("command not found: %s", "nosuch"))
	require.Equal(t, "ИСПОЛЬЗОВАНИЕ:", tr.Get("USAGE:"))

	require.True(t, tr.IsTranslated("Applies patches read from stdin to the machine config. "+
		"Each YAML document must be an RFC 7396 merge patch or an RFC 6902 JSON Patch."+
		" Documents are separated by '---' and applied in order."))
}

func TestUnknownLanguageFallsBackToSourceStrings(t *testing.T) {
	tr := New("de_DE.UTF-8")

	require.Equal(t, "Show machine info", tr.Get("Show machine info"))
	require.Equal(t, "command not found: nosuch", tr.Get("command not found: %s", "nosuch"))
}

func TestNewCachesTranslators(t *testing.T) {
	require.Same(t, New("ru_RU.UTF-8"), New("ru_RU"))
}

func TestLanguageFromEnviron(t *testing.T) {
	require.Equal(t, DefaultLanguage, LanguageFromEnviron(nil))
	require.Equal(t, "ru_RU", LanguageFromEnviron([]string{"LANG=ru_RU.UTF-8"}))
	require.Equal(t, "ru_RU", LanguageFromEnviron([]string{"LANG=de_DE.UTF-8", "LC_MESSAGES=ru_RU.UTF-8"}))
	require.Equal(t, "de_DE", LanguageFromEnviron([]string{
		"LC_ALL=de_DE.UTF-8", "LC_MESSAGES=ru_RU.UTF-8", "LANG=ru_RU.UTF-8",
	}))
	require.Equal(t, DefaultLanguage, LanguageFromEnviron([]string{"LC_ALL=C", "LANG=ru_RU.UTF-8"}))
	require.Equal(t, DefaultLanguage, LanguageFromEnviron([]string{"LANG=POSIX"}))
	require.Equal(t, DefaultLanguage, LanguageFromEnviron([]string{"LANG="}))
	require.Equal(t, "ru_RU", LanguageFromEnviron([]string{"LC_ALL=", "LANG=ru_RU.UTF-8"}))
}

func TestFromEnviron(t *testing.T) {
	tr := FromEnviron([]string{"LC_ALL=ru_RU.UTF-8"})

	require.Equal(t, "Показать сведения о машине", tr.Get("Show machine info"))
}
