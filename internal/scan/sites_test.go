package scan

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSitesMeasureBreaksAndRankByMonths(t *testing.T) {
	facts := []SiteFact{
		{Root: "a", Name: "busy", Days: []string{"2026-10-01", "2026-10-02", "2026-10-03", "2026-10-04"}},
		{Root: "b", Name: "comeback", Days: []string{"2026-01-10", "2026-03-01", "2026-03-02"}},
		{Root: "b", Days: []string{"2026-07-01", "2025-12-31"}}, // the same repo from another machine, and last year
	}
	ss := sites(facts, 2026)
	if len(ss) != 2 || ss[0].Name != "comeback" {
		t.Fatalf("want the repo worked in three months first, got %+v", ss)
	}
	c := ss[0]
	if c.Days != 4 || c.Lull != 121 || c.LullFrom != "2026-03-02" || c.LullTo != "2026-07-01" || c.Comebacks != 2 || c.MonthsActive() != 3 {
		t.Errorf("comeback = %+v; want 4 days, a 121-day break from Mar 2 to Jul 1, 2 comebacks, 3 months", c)
	}
	if ss[1].Lull != 1 || ss[1].Comebacks != 0 {
		t.Errorf("busy = %+v; want no comebacks", ss[1])
	}
}

func TestRepoNamesAreNeverSaved(t *testing.T) {
	st := &Stats{Year: 2026, Ledger: &Ledger{Sites: []SiteFact{{Root: "a", Name: "client-secret-project", Days: []string{"2026-05-01"}}}}}
	st.derive()
	data, _ := json.Marshal(st)
	if strings.Contains(string(data), "client-secret-project") {
		t.Fatal("a repo name was written to the year's file")
	}
	if len(st.Sites) != 1 || st.Sites[0].Name != "client-secret-project" {
		t.Errorf("the name should still reach the sheets drawn here: %+v", st.Sites)
	}
}
