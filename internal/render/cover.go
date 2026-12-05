package render

import (
	"fmt"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Card size: X's large summary card.
const cardW, cardH = 1200, 675

// Cover draws the X card, sheet 0: the year's prompts, a line on everything else, and
// the plumbing chart in miniature. It is the image a share carries.
func Cover(st *scan.Stats, o Opts) string {
	s := newSheetSized("cover", o, cardW, cardH)
	const split = 640 // left column ends, chart begins
	s.text(margin, 120, 30, "display", 700, fmt.Sprintf("Builder wrapped %d", st.Year))
	s.text(margin-4, 300, 200, "display hero", 900, commaInt(st.Prompts))
	line := fmt.Sprintf("prompts, %s commits and %d new repos", commaInt(st.Commits), st.ReposStarted)
	if st.Exploded.DiskTotal > 0 {
		line = fmt.Sprintf("prompts, %s commits, %d new repos and one disk at %s GB.", commaInt(st.Commits), st.ReposStarted, gigabytes(st.Exploded.DiskFree))
	}
	if n := len(st.Machines); n > 1 {
		line = fmt.Sprintf("prompts and %s commits across %d machines, and %d new repos.", commaInt(st.Commits), n, st.ReposStarted)
	}
	s.wrap(margin, 352, 26, "body", 400, line+" "+coverStory(st), (split-margin-20)*19/(26*10))
	s.monthChart(st.Calendar(), split+40, cardW-margin, 110, cardH-frame-stripH-60, 22)
	return s.close(st, o, "builderwrapped.com")
}

// coverStory is the second sentence of the card: rebuilt if any month had to be.
func coverStory(st *scan.Stats) string {
	for _, m := range st.Calendar() {
		if m.Confidence == scan.Rebuilt {
			return fmt.Sprintf("My %d, rebuilt after the transcripts were deleted.", st.Year)
		}
	}
	return fmt.Sprintf("My %d, read off my own machine.", st.Year)
}
