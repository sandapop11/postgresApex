package meta

// Theme is an app's look: colors, header, navigation layout and footer
// (app.yaml "theme:"). Every field is optional; the zero Theme is the default look.
type Theme struct {
	PrimaryColor string      `json:"primary_color,omitempty" yaml:"primary_color,omitempty"`
	ColorScheme  string      `json:"color_scheme,omitempty" yaml:"color_scheme,omitempty"` // light | dark | auto
	Radius       string      `json:"radius,omitempty" yaml:"radius,omitempty"`             // xs | sm | md | lg | xl
	FontFamily   string      `json:"font_family,omitempty" yaml:"font_family,omitempty"`
	Header       ThemeHeader `json:"header" yaml:"header,omitempty"`
	Nav          ThemeNav    `json:"nav" yaml:"nav,omitempty"`
	Footer       ThemeFooter `json:"footer" yaml:"footer,omitempty"`
}

type ThemeHeader struct {
	Logo       string `json:"logo,omitempty" yaml:"logo,omitempty"` // file token or https:// URL
	HideName   bool   `json:"hide_name,omitempty" yaml:"hide_name,omitempty"`
	Background string `json:"background,omitempty" yaml:"background,omitempty"`
	Color      string `json:"color,omitempty" yaml:"color,omitempty"`
}

type ThemeNav struct {
	Layout     string `json:"layout,omitempty" yaml:"layout,omitempty"` // side | top | none
	Width      int    `json:"width,omitempty" yaml:"width,omitempty"`   // side layout, px
	Background string `json:"background,omitempty" yaml:"background,omitempty"`
	Color      string `json:"color,omitempty" yaml:"color,omitempty"`
	ShowIcons  bool   `json:"show_icons,omitempty" yaml:"show_icons,omitempty"`
}

type ThemeFooter struct {
	Text       string `json:"text,omitempty" yaml:"text,omitempty"` // empty = no footer; {year} = current year
	Background string `json:"background,omitempty" yaml:"background,omitempty"`
	Color      string `json:"color,omitempty" yaml:"color,omitempty"`
}

// IsZero reports the default look (lets yaml omitempty drop an empty block).
func (t Theme) IsZero() bool       { return t == Theme{} }
func (h ThemeHeader) IsZero() bool { return h == ThemeHeader{} }
func (n ThemeNav) IsZero() bool    { return n == ThemeNav{} }
func (f ThemeFooter) IsZero() bool { return f == ThemeFooter{} }
