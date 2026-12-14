package yamlio

import (
	"fmt"
	"regexp"

	"apx/internal/meta"
	"apx/internal/staticfile"
)

var hexColorRE = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// mantineColors are the palette names the web client knows; primary_color may name one.
var mantineColors = map[string]bool{
	"dark": true, "gray": true, "red": true, "pink": true, "grape": true, "violet": true, "indigo": true,
	"blue": true, "cyan": true, "teal": true, "green": true, "lime": true, "yellow": true, "orange": true,
}

// ThemeNavWidth bounds the side menu width (px).
const (
	ThemeNavWidthMin = 160
	ThemeNavWidthMax = 400
)

func oneOf(field, v string, allowed ...string) error {
	if v == "" {
		return nil
	}
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	return fmt.Errorf("%s %q must be one of %v", field, v, allowed)
}

func hexColor(field, v string) error {
	if v == "" || hexColorRE.MatchString(v) {
		return nil
	}
	return fmt.Errorf("%s %q must be a hex color like #1c7ed6", field, v)
}

// validateTheme rejects theme values the web client cannot apply.
func validateTheme(t meta.Theme) error {
	if t.PrimaryColor != "" && !hexColorRE.MatchString(t.PrimaryColor) && !mantineColors[t.PrimaryColor] {
		return fmt.Errorf("primary_color %q must be a hex color like #1c7ed6 or a color name (blue, teal, ...)", t.PrimaryColor)
	}
	if err := oneOf("color_scheme", t.ColorScheme, "light", "dark", "auto"); err != nil {
		return err
	}
	if err := oneOf("radius", t.Radius, "xs", "sm", "md", "lg", "xl"); err != nil {
		return err
	}
	if err := oneOf("nav.layout", t.Nav.Layout, "side", "top", "none"); err != nil {
		return err
	}
	if t.Nav.Width != 0 && (t.Nav.Width < ThemeNavWidthMin || t.Nav.Width > ThemeNavWidthMax) {
		return fmt.Errorf("nav.width %d must be %d-%d", t.Nav.Width, ThemeNavWidthMin, ThemeNavWidthMax)
	}
	if len(t.FontFamily) > 200 {
		return fmt.Errorf("font_family is longer than 200 characters")
	}
	if len(t.Footer.Text) > 500 {
		return fmt.Errorf("footer.text is longer than 500 characters")
	}
	for _, c := range []struct{ field, v string }{
		{"header.background", t.Header.Background}, {"header.color", t.Header.Color},
		{"nav.background", t.Nav.Background}, {"nav.color", t.Nav.Color},
		{"footer.background", t.Footer.Background}, {"footer.color", t.Footer.Color},
	} {
		if err := hexColor(c.field, c.v); err != nil {
			return err
		}
	}
	if t.Header.Logo != "" {
		if _, err := staticfile.ParseRef(t.Header.Logo); err != nil {
			return fmt.Errorf("header.logo: %w", err)
		}
	}
	return nil
}
