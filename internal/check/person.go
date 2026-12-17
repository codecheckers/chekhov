package check

import (
	"cmp"
	"strings"
	"sync"
	"time"

	"github.com/codecheckers/chekhov/internal/safe"
)

// An Activity is what the register says somebody has done: how many checks
// they conducted, when the last of them was, and how many checked works they
// are an author of.
type Activity struct {
	Checks int
	// LastCheck is the zero time for somebody who conducted none. A work of
	// theirs that was checked does not move it.
	LastCheck time.Time
	Works     int
}

// A PersonPage is one page Activities read. Both fields are nil when there was
// no page to ask for, which is not knowing rather than a failure.
type PersonPage struct {
	Activity *Activity
	Err      error
}

// Activities reads the register's pages of several people at once, each a URL
// ending in a slash, and answers in the order they were asked for. An empty
// page is somebody whose page is not known, and is not asked about.
func (s *Services) Activities(pages ...string) []PersonPage {
	read := make([]PersonPage, len(pages))
	var wg sync.WaitGroup
	for i, page := range pages {
		if page == "" {
			continue
		}
		safe.Go(&wg, "reading "+page, func() {
			activity, err := s.activity(page)
			read[i] = PersonPage{Activity: activity, Err: err}
		}, func(err error) { read[i].Err = err })
	}
	wg.Wait()
	return read
}

// activity reads one person's page. The register renders none for somebody
// who is not on it yet, so a page that is not there is nobody's failure: they
// have done nothing the register knows of.
func (s *Services) activity(page string) (*Activity, error) {
	var rows []struct {
		Certificate string `json:"Certificate ID"`
		Work        string `json:"Work reference"`
		Date        string `json:"Check date"`
		Role        string `json:"Role"`
	}
	if err := s.getJSON(page+"register.json", nil, &rows); IsNotFound(err) {
		return &Activity{}, nil
	} else if err != nil {
		return nil, err
	}

	// Counted apart rather than by row: the register lists a certificate
	// twice for some people, and one work can have two certificates.
	checks, works := map[string]bool{}, map[string]bool{}
	var activity Activity
	for _, row := range rows {
		switch row.Role {
		case "codechecker":
			checks[row.Certificate] = true
			if date, ok := parseTimestamp(row.Date); ok && date.After(activity.LastCheck) {
				activity.LastCheck = date
			}
		case "author":
			// By DOI, however it is written; by text for a work without one.
			works[strings.ToLower(cmp.Or(DOIIn(row.Work), strings.TrimSpace(row.Work), row.Certificate))] = true
		}
	}
	activity.Checks, activity.Works = len(checks), len(works)
	return &activity, nil
}
