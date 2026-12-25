package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sobh/upkg/internal/config"
	"github.com/sobh/upkg/internal/index"
	"github.com/sobh/upkg/internal/output"
	"github.com/sobh/upkg/internal/pkgmgr"
	"github.com/sobh/upkg/internal/ui"
)

// Every row takes its links from the index; the package manager is asked
// about the others alone, at most linkLookups of them, the most relevant.
func TestAddLinks(t *testing.T) {
	cache := t.TempDir()
	// The index has the first 250 packages of 300, with their homepages.
	var indexed [][]string
	rows := [][]string{}
	for i := 1; i <= 300; i++ {
		name := fmt.Sprintf("pkg%03d", i)
		rows = append(rows, []string{name, "extra"})
		if i <= 250 {
			row := make([]string, index.Fields)
			row[index.Name], row[index.Homepage] = name, "https://"+name+".example"
			indexed = append(indexed, row)
		}
	}
	if err := index.Write(cache, indexed, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	// xbps-query notes each package Void's backend asks about.
	bin, asked := t.TempDir(), filepath.Join(t.TempDir(), "asked")
	os.WriteFile(filepath.Join(bin, "xbps-query"), []byte("#!/bin/sh\necho \"$4\" >>'"+asked+"'\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, relevantLast := range []bool{true, false} {
		os.Remove(asked)
		a := &app{
			settings:     config.Settings{"UPKG_CACHE": cache, "UPKG_INDEX": t.TempDir()},
			env:          map[string]string{"HOME": t.TempDir()},
			ui:           &ui.UI{Format: ui.Human, Style: output.Style{Links: true}, Out: os.Stdout, Err: os.Stderr},
			system:       "void",
			relevantLast: relevantLast,
		}
		linked := a.addLinks(output.Table{Fields: []string{"name", "repository"}, Rows: rows})
		for _, row := range linked.Rows[:250] {
			if want := "https://" + row[0] + ".example"; linked.Get(row, "_url") != want {
				t.Fatalf("relevantLast %v: %s's link is %q", relevantLast, row[0], linked.Get(row, "_url"))
			}
		}
		// The index lacks 50, fewer than linkLookups: each is asked.
		data, _ := os.ReadFile(asked)
		got := strings.Fields(string(data))
		slices.Sort(got)
		if len(got) != 50 || got[0] != "pkg251" || got[49] != "pkg300" {
			t.Errorf("relevantLast %v: asked about %d packages: %v", relevantLast, len(got), got)
		}
	}
}

// With more rows missing from the index than pkgmgr.Lookups, the most
// relevant are asked, first: the last rows when search lists them last.
func TestAddLinksMostRelevant(t *testing.T) {
	cache := t.TempDir()
	rows := [][]string{}
	for i := 1; i <= 300; i++ {
		rows = append(rows, []string{fmt.Sprintf("pkg%03d", i), "extra"})
	}
	bin, asked := t.TempDir(), filepath.Join(t.TempDir(), "asked")
	os.WriteFile(filepath.Join(bin, "xbps-query"), []byte("#!/bin/sh\necho \"$4\" >>'"+asked+"'\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for relevantLast, ends := range map[bool][2]string{true: {"pkg300", "pkg101"}, false: {"pkg001", "pkg200"}} {
		os.Remove(asked)
		a := &app{
			settings:     config.Settings{"UPKG_CACHE": cache, "UPKG_INDEX": t.TempDir()},
			env:          map[string]string{"HOME": t.TempDir()},
			ui:           &ui.UI{Format: ui.Human, Style: output.Style{Links: true}, Out: os.Stdout, Err: os.Stderr},
			system:       "void",
			relevantLast: relevantLast,
		}
		a.addLinks(output.Table{Fields: []string{"name", "repository"}, Rows: rows})
		data, _ := os.ReadFile(asked)
		got := strings.Fields(string(data))
		if len(got) != pkgmgr.Lookups || got[0] != ends[0] || got[len(got)-1] != ends[1] {
			t.Errorf("relevantLast %v: asked about %d packages, %v to %v", relevantLast, len(got),
				got[:min(1, len(got))], got[max(0, len(got)-1):])
		}
	}
}
