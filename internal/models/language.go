package models

import "strings"

// Language is a language a company can work in: Swarble's screens are in
// it, for everyone in the company, and its agents write in it. A company
// picks one at setup, and an admin changes it in Settings → Company.
//
// A language is listed here once Swarble's screens have their words in it
// (the web UI's catalog, web/src/i18n, and the server's, internal/i18n): see
// "Languages" in CONTRIBUTING.md.
type Language struct {
	Code   string `json:"code"`   // its code (BCP 47), such as en or pt-BR
	Name   string `json:"name"`   // its name in English, as agents are told it: "Turkish"
	Native string `json:"native"` // its name in itself, as the picker shows it: "Türkçe"
}

// Languages are the languages a company can pick, in the order the picker
// lists them.
var Languages = []Language{
	{Code: "en", Name: "English", Native: "English"},
}

// DefaultLanguage is a company's language until it picks one: that of
// every company set up before there was a choice.
const DefaultLanguage = "en"

// LanguageOf returns the language whose code is code, in any case, and
// whether there is one.
func LanguageOf(code string) (Language, bool) {
	for _, l := range Languages {
		if strings.EqualFold(l.Code, strings.TrimSpace(code)) {
			return l, true
		}
	}
	return Language{}, false
}

// CompanyLanguage returns the language of a company whose setting is code:
// the default one if it has none, or one Swarble no longer has.
func CompanyLanguage(code string) Language {
	if l, ok := LanguageOf(code); ok {
		return l
	}
	l, _ := LanguageOf(DefaultLanguage)
	return l
}
