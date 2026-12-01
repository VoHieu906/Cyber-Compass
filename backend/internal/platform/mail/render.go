package mail

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"

	"cybercompass/internal/platform/i18n"
)

//go:embed templates/*
var templateFS embed.FS

// Renderer builds a Message from an embedded template and the strings of a language.
type Renderer struct {
	tr   *i18n.Translator
	html *htmltemplate.Template
	text *texttemplate.Template
}

// NewRenderer parses the embedded templates.
func NewRenderer(tr *i18n.Translator) (*Renderer, error) {
	html, err := htmltemplate.New("").ParseFS(templateFS, "templates/*.html.tmpl")
	if err != nil {
		return nil, fmt.Errorf("mail: html templates: %w", err)
	}
	text, err := texttemplate.New("").ParseFS(templateFS, "templates/*.txt.tmpl")
	if err != nil {
		return nil, fmt.Errorf("mail: text templates: %w", err)
	}
	return &Renderer{tr: tr, html: html, text: text}, nil
}

// view is what a template sees: the strings (T), the layout strings and the caller's data.
type view struct {
	Locale string
	Data   map[string]any
	T      func(key string, params ...any) string
	// D words the string `mail.<name>.<suffix>` of the template being rendered with its data as
	// the placeholders (one template file serves many messages, see Render).
	D func(suffix string) string
}

// Render fills template `name` (password_reset, ...) in locale for the recipient. A name with a
// dot (`notification.milestone_course`) uses the template file before the dot and its own strings
// `mail.<name>.*`. The subject is the string `mail.<name>.subject`, worded with the data. Data
// values reach templates escaped in HTML and as they are in text.
func (r *Renderer) Render(name, locale, to string, data map[string]any) (Message, error) {
	v := view{Locale: locale, Data: data, T: func(key string, params ...any) string {
		p := map[string]any{}
		for i := 0; i+1 < len(params); i += 2 {
			p[fmt.Sprint(params[i])] = params[i+1]
		}
		return r.tr.T(locale, key, p)
	}, D: func(suffix string) string { return r.tr.T(locale, "mail."+name+"."+suffix, data) }}
	file, _, _ := strings.Cut(name, ".")
	var html, text bytes.Buffer
	if err := r.html.ExecuteTemplate(&html, file+".html.tmpl", v); err != nil {
		return Message{}, fmt.Errorf("mail: render %s html: %w", name, err)
	}
	if err := r.text.ExecuteTemplate(&text, file+".txt.tmpl", v); err != nil {
		return Message{}, fmt.Errorf("mail: render %s text: %w", name, err)
	}
	return Message{
		To:      to,
		Subject: strings.TrimSpace(r.tr.T(locale, "mail."+name+".subject", data)),
		Text:    text.String(),
		HTML:    html.String(),
	}, nil
}
