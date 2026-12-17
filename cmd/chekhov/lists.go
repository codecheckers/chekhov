package main

import (
	stdcontext "context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/registration"
)

// `chekhov lists check` checks the rows of the codechecker lists a change adds
// or alters. It is what the lists repository's own workflow runs on a pull
// request, so it needs no token and no settings.

const listsUsage = `chekhov lists check [--online] [--base <directory>] <directory>

Both directories hold codecheckers.csv, institutional-codecheckers.csv and
agile-codecheckers.csv. Only the rows --base does not have are checked;
without it every row is. Without --online, ORCID and GitHub are reported as
not checked, never as fine. Exits non-zero when a row or a file needs
something.
`

func runLists(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "check" {
		return fmt.Errorf("lists takes check:\n\n%s", listsUsage)
	}
	var base, head string
	var services *check.Services
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--online":
			services = check.Online()
		case "--base":
			if i+1 >= len(args) {
				return fmt.Errorf("--base needs a directory")
			}
			i++
			base = args[i]
		default:
			if head != "" {
				return fmt.Errorf("lists check takes one directory\n\n%s", listsUsage)
			}
			head = args[i]
		}
	}
	if head == "" {
		return fmt.Errorf("lists check needs a directory:\n\n%s", listsUsage)
	}
	return checkListsIn(stdcontext.Background(), services, head, base, out)
}

// checkListsIn checks the lists in head against those in base, or every row
// when there is no base.
func checkListsIn(ctx stdcontext.Context, services *check.Services, head, base string, out io.Writer) error {
	heads, err := readLists(head)
	if err != nil {
		return err
	}
	if len(heads) == 0 {
		return fmt.Errorf("%s holds none of the codechecker lists", head)
	}
	var bases map[string]string
	if base != "" {
		// A base that is not there would pass for one without any list.
		if _, err := os.Stat(base); err != nil {
			return fmt.Errorf("the base: %w", err)
		}
		if bases, err = readLists(base); err != nil {
			return err
		}
	}
	reports := registration.CheckLists(ctx, heads, bases, registration.ListWorld{
		ORCID: services.ORCIDProfile, Login: services.GitHubLogin})
	fmt.Fprint(out, command.ListsReport(reports))
	if !registration.Passes(reports) {
		return errors.New("the codechecker lists need something")
	}
	return nil
}

// readLists reads the list files of a directory, by name; one that is not
// there is left out.
func readLists(dir string) (map[string]string, error) {
	lists := map[string]string{}
	for _, name := range registration.ListNames {
		file := filepath.Join(dir, name)
		info, err := os.Lstat(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		// Whoever opened the pull request chose what this is, and a link
		// could lead anywhere on the machine checking it.
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", file)
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		lists[name] = string(text)
	}
	return lists, nil
}
