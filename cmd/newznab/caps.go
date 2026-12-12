package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/mediaexchange-io/newznab"
)

func runCaps(ctx context.Context, args []string, stdout io.Writer) error {
	c := newCLI("caps", "")
	client, err := searchCLI(c, args)
	if err != nil {
		return err
	}
	caps, err := client.Caps(ctx)
	if err != nil {
		return err
	}
	return printCaps(stdout, caps)
}

// printCaps writes the indexer's capabilities: a summary of the server,
// then tables of the search functions, categories, genres, groups and tags.
// Empty sections are left out.
func printCaps(w io.Writer, caps *newznab.Caps) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	row := func(cells ...string) {
		for i, cell := range cells {
			cells[i] = printable(cell)
		}
		fmt.Fprintln(tw, strings.Join(cells, "\t"))
	}
	section := func(title string, header ...string) {
		tw.Flush()
		fmt.Fprintf(w, "\n%s:\n", title)
		row(header...)
	}

	s := caps.Server
	if s.Title != "" {
		row("Server:", strings.TrimSpace(s.Title+" "+s.Version))
	}
	if s.Strapline != "" {
		row("", s.Strapline)
	}
	if s.URL != "" {
		row("URL:", s.URL)
	}
	if s.Email != "" {
		row("Email:", s.Email)
	}
	if l := caps.Limits; l.Max > 0 || l.Default > 0 {
		row("Limits:", fmt.Sprintf("default %d, max %d", l.Default, l.Max))
	}
	if d := caps.Retention.Days; d > 0 {
		row("Retention:", fmt.Sprintf("%d days", d))
	}
	reg := caps.Registration
	row("Registration:", fmt.Sprintf("%s, %s",
		yesNo(reg.Available, "available", "not available"),
		yesNo(reg.Open, "open", "closed")))

	section("Search functions", "FUNCTION", "AVAILABLE", "PARAMETERS")
	for _, fn := range []struct {
		name string
		cap  newznab.SearchCapability
	}{
		{"search", caps.Searching.Search},
		{"tv-search", caps.Searching.TVSearch},
		{"movie-search", caps.Searching.MovieSearch},
		{"music-search", caps.Searching.Music()},
		{"book-search", caps.Searching.BookSearch},
	} {
		row(fn.name, yesNo(fn.cap.Available, "yes", "no"), strings.Join(fn.cap.SupportedParams, ","))
	}

	if len(caps.Categories) > 0 {
		section("Categories", "ID", "NAME")
		for _, cat := range caps.Categories {
			row(fmt.Sprint(cat.ID), cat.Name)
			for _, sub := range cat.Subcategories {
				row(fmt.Sprint(sub.ID), "  "+sub.Name)
			}
		}
	}
	if len(caps.Genres) > 0 {
		section("Genres", "ID", "CATEGORY", "NAME")
		for _, g := range caps.Genres {
			row(fmt.Sprint(g.ID), fmt.Sprint(g.CategoryID), g.Name)
		}
	}
	if len(caps.Groups) > 0 {
		section("Groups", "NAME", "LAST UPDATE", "DESCRIPTION")
		for _, g := range caps.Groups {
			updated := "-"
			if !g.LastUpdate.IsZero() {
				updated = g.LastUpdate.Local().Format("2006-01-02 15:04")
			}
			row(g.Name, updated, g.Description)
		}
	}
	if len(caps.Tags) > 0 {
		section("Tags", "NAME", "DESCRIPTION")
		for _, tag := range caps.Tags {
			row(tag.Name, tag.Description)
		}
	}
	return tw.Flush()
}

func yesNo(b bool, yes, no string) string {
	if b {
		return yes
	}
	return no
}
