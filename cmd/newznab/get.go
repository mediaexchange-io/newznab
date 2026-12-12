package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

func runGet(ctx context.Context, args []string, stdout io.Writer) error {
	c := newCLI("get", " [ID]")
	var id, title string
	c.fs.StringVar(&id, "id", "", "release `ID`, as shown by the search commands")
	c.fs.StringVar(&title, "title", "", "`title` to name the file after (default: the title in the NZB)")
	if err := c.parse(args); err != nil {
		return err
	}
	switch {
	case c.fs.NArg() > 1:
		return fmt.Errorf("unexpected argument %q", c.fs.Arg(1))
	case c.fs.NArg() == 1 && id != "":
		return errors.New("give the release ID either with -id or as an argument, not both")
	case c.fs.NArg() == 1:
		id = c.fs.Arg(0)
	}
	client, err := c.client()
	if err != nil {
		return err
	}

	// Read the whole NZB first: its title may name the file, and nothing is
	// written to disk if the download fails.
	var buf bytes.Buffer
	info, err := client.Get(ctx, id, &buf)
	if err != nil {
		return err
	}
	if title == "" {
		title = nzbTitle(buf.Bytes())
	}
	if title == "" && info.Filename != "" {
		title = strings.TrimSuffix(info.Filename, ".nzb")
	}
	if title == "" {
		title = id
	}
	name := safeFilename(title) + ".nzb"

	// O_EXCL: never overwrite a file that is already there.
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		os.Remove(name)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return err
	}
	_, err = fmt.Fprintf(stdout, "Saved %s (%s)\n", name, humanSize(info.Size))
	return err
}

// nzbTitle returns the title recorded in an NZB's <head>: its "title" meta
// element, or failing that its "name". It returns "" if there is neither.
func nzbTitle(nzb []byte) string {
	var doc struct {
		Meta []struct {
			Type  string `xml:"type,attr"`
			Value string `xml:",chardata"`
		} `xml:"head>meta"`
	}
	d := xml.NewDecoder(bytes.NewReader(nzb))
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := d.Decode(&doc); err != nil {
		return ""
	}
	for _, want := range []string{"title", "name"} {
		for _, m := range doc.Meta {
			if strings.EqualFold(m.Type, want) {
				if v := strings.TrimSpace(m.Value); v != "" {
					return v
				}
			}
		}
	}
	return ""
}

// safeFilename turns a release title into a name that is safe to use as a
// file in the current directory: no path separators, no characters that
// Windows forbids, no control characters, no leading dots, and no Windows
// reserved device name such as CON or NUL.
func safeFilename(title string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, title)
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	name = strings.TrimRight(name, ". ")
	const maxLen = 200 // leaves room for ".nzb" within common 255-byte limits
	for len(name) > maxLen {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name == "" {
		return "release"
	}
	// Windows treats a reserved device name as the device, with or without an
	// extension and in any letter case: "nul.nzb" is the null device. Windows
	// also ignores trailing spaces before the extension, so "CON .x" counts.
	stem, rest, _ := strings.Cut(name, ".")
	if windowsReserved[strings.ToUpper(strings.TrimRight(stem, " "))] {
		name = stem + "_"
		if rest != "" {
			name += "." + rest
		}
	}
	return name
}

// windowsReserved holds the device names Windows will not use as file names.
var windowsReserved = func() map[string]bool {
	m := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}
	for _, d := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
		m["COM"+d] = true
		m["LPT"+d] = true
	}
	return m
}()
