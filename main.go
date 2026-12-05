// builderwrapped: your year as an AI builder, rebuilt from what's on your machine.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println("builderwrapped", version)
		return
	}
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "scan" {
		args = args[1:]
	}
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print stats as JSON")
	year := fs.Int("year", time.Now().Year(), "year to count")
	home := fs.String("home", "", "home folder to scan (default: yours)")
	roots := fs.String("roots", "", "extra comma-separated folders that hold git repos")
	fs.Parse(args)

	h := *home
	if h == "" {
		h, _ = os.UserHomeDir()
	}
	o := scan.Options{Home: h, Year: *year}
	if *roots != "" {
		o.Roots = strings.Split(*roots, ",")
	}
	st, err := scan.Run(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "builderwrapped:", err)
		os.Exit(1)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(st)
		return
	}
	printSummary(st)
}

func printSummary(st *scan.Stats) {
	fmt.Printf("Builder wrapped %d\n\n", st.Year)
	fmt.Println("Sources")
	for _, s := range st.Sources {
		if !s.Found {
			fmt.Printf("  %-24s not found\n", s.Name)
			continue
		}
		fmt.Printf("  %-24s %6d  %s → %s\n", s.Name, s.Items, s.From, s.To)
	}
	fmt.Println("\nMonth     prompts  commits  repos  launches")
	for _, m := range st.Months {
		if m.Confidence == "empty" {
			continue
		}
		var l []string
		for k, v := range m.Launches {
			l = append(l, fmt.Sprintf("%s %d", k, v))
		}
		fmt.Printf("  %s %7d  %7d  %5d  %s\n", m.Month, m.Prompts, m.Commits, m.ReposStarted, strings.Join(l, ", "))
	}
	fmt.Printf("\n%d prompts, %d commits, %d repos started (%d still active in the last 30 days)\n", st.Prompts, st.Commits, st.ReposStarted, st.ReposAlive)
	fmt.Printf("%d active days, longest streak %d days, busiest day %s (%d prompts)\n", st.ActiveDays, st.LongestStreak, st.BusiestDay, st.BusiestDayN)
	if st.Harness != "" {
		fmt.Printf("Harness of the year: %s\n", st.Harness)
	}
}
