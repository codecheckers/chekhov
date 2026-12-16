package check

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Where the repository of a registered check may be.
//
// While a check is set up its repository is the author's; the register should
// name the copy, in the CODECHECK organisation or in one of the venue's own,
// which the `organisations` column of venues.csv lists - AGILE keeps its
// checks in reproducible-agile. "May hold a check" is not "is a CODECHECK
// copy": IsCodecheckCopy is what archiving is about, and stays apart.
// See codecheckers/chekhov#76.

// An organisation is a GitHub organisation, or a GitLab group with whatever
// subgroups follow.
type organisation struct{ platform, path string }

func (o organisation) String() string { return o.platform + "::" + o.path }

// everyVenue are the organisations no venue has to list.
var everyVenue = []organisation{{"github", gitHubOrganisation}, {"gitlab", gitLabGroup}}

// organisations are what one venue's cell lists.
type organisations struct {
	allowed []organisation
	// invalid are the entries that name no organisation, as written. They
	// allow nothing, and are named where that may be why.
	invalid []string
}

// readOrganisations reads a cell: entries separated by semicolons, each with
// its platform, as the Repository column of register.csv writes it.
func readOrganisations(cell string) organisations {
	var read organisations
	for entry := range strings.SplitSeq(cell, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		platform, path, _ := strings.Cut(entry, "::")
		segments := strings.Split(path, "/")
		if slices.Contains(segments, "") || platform != "gitlab" && (platform != "github" || len(segments) > 1) {
			read.invalid = append(read.invalid, entry)
			continue
		}
		read.allowed = append(read.allowed, organisation{platform, path})
	}
	return read
}

func (o organisations) names() []string {
	var names []string
	for _, allowed := range o.allowed {
		names = append(names, allowed.String())
	}
	return names
}

// hold reports whether a repository is in one of the organisations: on the
// same platform, below the whole path, however either was capitalised.
func (o organisations) hold(spec RepositorySpec) bool {
	return slices.ContainsFunc(o.allowed, func(in organisation) bool {
		prefix := in.path + "/"
		return spec.Type == in.platform && len(spec.Path) > len(prefix) &&
			strings.EqualFold(spec.Path[:len(prefix)], prefix)
	})
}

// Placement is whether a repository is where the register may point.
type Placement struct {
	Allowed bool
	// Detail says why, or where the repository should be instead.
	Detail string
	// Venues are the venues whose organisation the repository is in, when the
	// caller did not know the venue: for a check of theirs it is allowed.
	Venues []string
}

// Place judges where a repository is, for the venue named or, when that is
// empty, for one not known yet. An error is "could not tell": the venue's
// organisations matter and nobody could read them.
func (s *Services) Place(spec RepositorySpec, inVenue string) (Placement, error) {
	where := spec.Copy()
	if spec.Type != "github" && spec.Type != "gitlab" {
		return Placement{Allowed: true, Detail: fmt.Sprintf("%s is a deposit, which has no organisation to be in", where)}, nil
	}
	if IsCodecheckCopy(spec) {
		return Placement{Allowed: true, Detail: where.String()}, nil
	}
	if !s.Enabled() {
		return Placement{}, fmt.Errorf("the organisations of a venue need the register")
	}
	listed, err := s.venueOrganisations()
	if err != nil {
		return Placement{}, fmt.Errorf("could not read the organisations in venues.csv: %w", err)
	}

	theirs, _ := listed.find(inVenue)
	own := theirs.Organisations
	if own.hold(spec) {
		return Placement{Allowed: true, Detail: fmt.Sprintf("%s is in an organisation of %s", where, inVenue)}, nil
	}
	var placement Placement
	if inVenue == "" {
		placement.Venues = listed.names(func(v venue) bool { return v.Organisations.hold(spec) })
	}
	names := organisations{allowed: everyVenue}.names()
	placement.Detail = fmt.Sprintf("%s is not in %s", where, strings.Join(names, " or "))
	if len(own.allowed) > 0 {
		placement.Detail += fmt.Sprintf(", nor in an organisation of %s (%s)", inVenue, strings.Join(own.names(), ", "))
	}
	if len(own.invalid) > 0 {
		placement.Detail += fmt.Sprintf("; I cannot read %s in venues.csv", quotedList(own.invalid, ", "))
	}
	return placement, nil
}

// rule: CC-REG-009 repository-in-organisation
func repositoryInOrganisation(c Context) Result {
	_, entry, result := registerEntryFor(c, "CC-REG-009")
	if result != nil {
		return *result
	}
	spec, err := ParseRepositorySpec(entry.Repository)
	if err != nil {
		return skip("no repository to place, see CC-REG-003")
	}
	placement, err := c.Services.Place(spec, entry.Venue)
	switch {
	case err != nil:
		return skip(err.Error())
	case placement.Allowed:
		return pass(placement.Detail)
	}
	return fail(placement.Detail)
}

// --- the list between commands ---------------------------------------------

// organisationsTTL is how long the list is trusted, and organisationsRetry how
// long one that could not be read is left alone: as people.Teams keeps the
// membership of a team, and for the same reasons.
const (
	organisationsTTL   = 24 * time.Hour
	organisationsRetry = 5 * time.Minute
)

// Organisations keeps the organisations of every venue between commands, so
// that not every command downloads venues.csv for them. Nothing else of the
// file is kept: the other rules judge by the file as it is now. The zero value
// is ready to use.
type Organisations struct {
	// mu is held while the list is read, so that commands arriving together
	// share one read.
	mu     sync.Mutex
	listed venues // nil until read once
	failed error  // why the last read failed, nil when it did not
	next   time.Time
}

// get is the list in hand, read again when it is due. A read that fails
// leaves the previous list standing, and is an error only without one.
func (o *Organisations) get(now time.Time, read func() (venues, error)) (venues, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !now.Before(o.next) {
		if listed, err := read(); err != nil {
			o.failed, o.next = err, now.Add(organisationsRetry)
		} else {
			o.keep(now, listed)
		}
	}
	if o.listed == nil {
		return nil, o.failed
	}
	return o.listed, nil
}

// keep holds a list read now; o.mu is held.
func (o *Organisations) keep(now time.Time, listed venues) {
	o.listed, o.failed, o.next = listed, nil, now.Add(organisationsTTL)
}

// store keeps a list somebody has just read. A nil cache - the command line,
// which runs once - keeps nothing.
func (o *Organisations) store(now time.Time, listed venues) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.keep(now, listed)
}

// venueOrganisations is the list, from the cache when there is one.
func (s *Services) venueOrganisations() (venues, error) {
	read := func() (venues, error) {
		rows, err := s.CSV(s.RegisterFile("venues.csv"))
		if err != nil {
			return nil, err
		}
		return venuesIn(rows).organisationsOnly(), nil
	}
	if s.Organisations == nil {
		return read()
	}
	return s.Organisations.get(s.Today(), read)
}

// LoadOrganisations fills the cache before the first command needs it, and
// says how many venues list organisations. Through a fresh copy: these
// services live as long as the deployment, and their responses with them.
func (s *Services) LoadOrganisations() (int, error) {
	listed, err := s.Fresh().venueOrganisations()
	return len(listed), err
}
