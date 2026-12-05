package render

import (
	"embed"
	"encoding/base64"
	"fmt"
	"strings"
)

//go:embed fonts/*.woff2
var fontFS embed.FS

var faces = []struct {
	family, file string
	weight       int
}{
	{"Big Shoulders Display", "BigShouldersDisplay-Bold.woff2", 700},
	{"Big Shoulders Display", "BigShouldersDisplay-Black.woff2", 900},
	{"Instrument Sans", "InstrumentSans-Regular.woff2", 400},
	{"Instrument Sans", "InstrumentSans-SemiBold.woff2", 600},
}

// FontFaceCSS returns @font-face rules with the fonts inlined, so the story and
// standalone SVGs render the same everywhere without a network.
func FontFaceCSS() string {
	var b strings.Builder
	for _, f := range faces {
		data, err := fontFS.ReadFile("fonts/" + f.file)
		if err != nil {
			panic(err) // embedded at build time; missing means a broken build
		}
		fmt.Fprintf(&b, `@font-face{font-family:"%s";font-weight:%d;font-style:normal;font-display:block;src:url(data:font/woff2;base64,%s) format("woff2")}`,
			f.family, f.weight, base64.StdEncoding.EncodeToString(data))
		b.WriteByte('\n')
	}
	return b.String()
}
