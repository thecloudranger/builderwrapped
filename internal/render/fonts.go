package render

import (
	"embed"
	"encoding/base64"
	"fmt"
	"strings"
)

//go:embed fonts/*.woff2
var fontFS embed.FS

// latinFaces are the two fonts every sheet uses. A locale adds the fonts its script
// needs after them, so Latin text keeps the house fonts and other scripts fall through.
var latinFaces = []face{
	{"Big Shoulders Display", "BigShouldersDisplay-Bold.woff2", "700"},
	{"Big Shoulders Display", "BigShouldersDisplay-Black.woff2", "900"},
	{"Instrument Sans", "InstrumentSans-Regular.woff2", "400"},
	{"Instrument Sans", "InstrumentSans-SemiBold.woff2", "600"},
}

// FontFaceCSS returns @font-face rules with the fonts inlined, so the story and
// standalone SVGs render the same everywhere without a network.
func FontFaceCSS(lang string) string {
	var b strings.Builder
	for _, f := range append(append([]face(nil), latinFaces...), getLocale(lang).Fonts...) {
		data, err := fontFS.ReadFile("fonts/" + f.File)
		if err != nil {
			panic(err) // embedded at build time; missing means a broken build
		}
		fmt.Fprintf(&b, `@font-face{font-family:"%s";font-weight:%s;font-style:normal;font-display:block;src:url(data:font/woff2;base64,%s) format("woff2")}`,
			f.Family, f.Weight, base64.StdEncoding.EncodeToString(data))
		b.WriteByte('\n')
	}
	return b.String()
}

// familyCSS is the font stack for a class: the house font, then the locale's.
func familyCSS(house, extra, fallback string) string {
	if extra != "" {
		house += `,"` + extra + `"`
	}
	return house + "," + fallback
}
