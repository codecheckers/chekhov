package check

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A venue lists as many organisations as it has, on either platform, and an
// entry nobody can read does not take the others with it.
func TestVenueOrganisations(t *testing.T) {
	for cell, want := range map[string]struct{ allowed, invalid []string }{
		"":                                 {},
		"github::org-a":                    {allowed: []string{"github::org-a"}},
		"github::org-a;gitlab::ga":         {allowed: []string{"github::org-a", "gitlab::ga"}},
		" github::org-a ; github::org-b; ": {allowed: []string{"github::org-a", "github::org-b"}},
		"gitlab::group/sub/deeper":         {allowed: []string{"gitlab::group/sub/deeper"}},
		"github::org-a;org-b":              {allowed: []string{"github::org-a"}, invalid: []string{"org-b"}},
		"osf::abcde":                       {invalid: []string{"osf::abcde"}},
		"github::org-a/repo":               {invalid: []string{"github::org-a/repo"}},
		"gitlab::group//sub":               {invalid: []string{"gitlab::group//sub"}},
		"github::":                         {invalid: []string{"github::"}},
	} {
		got := readOrganisations(cell)
		if !slices.Equal(got.names(), want.allowed) || !slices.Equal(got.invalid, want.invalid) {
			t.Errorf("%q reads as %v and invalid %v, want %v and %v", cell, got.names(), got.invalid, want.allowed, want.invalid)
		}
	}
}

func TestOrganisationHolds(t *testing.T) {
	for _, test := range []struct {
		organisation, repository string
		want                     bool
	}{
		{"github::org-a", "github::org-a/paper", true},
		{"github::org-a", "github::Org-A/paper", true},
		{"github::org-a", "github::org-a/reviews|reports/08", true},
		{"github::org-a", "github::org-ab/paper", false},
		{"github::org-a", "gitlab::org-a/paper", false},
		{"gitlab::group/sub", "gitlab::group/sub/paper", true},
		{"gitlab::group/sub", "gitlab::group/sub/deeper/paper", true},
		{"gitlab::group/sub", "gitlab::group/subway/paper", false},
		{"gitlab::group/sub", "gitlab::group/paper", false},
		// The project of the same name is in the group, not in the subgroup.
		{"gitlab::group/sub", "gitlab::group/sub", false},
	} {
		spec, err := ParseRepositorySpec(test.repository)
		if err != nil {
			t.Fatal(err)
		}
		if got := readOrganisations(test.organisation).hold(spec); got != test.want {
			t.Errorf("%s holds %s: %v, want %v", test.organisation, test.repository, got, test.want)
		}
	}
}

const organisationsCSV = "name,longname,label,organisations\n" +
	"GigaScience,GigaScience,journal,\n" +
	"AGILEGIS,AGILE,conference,github::agile-a;github::agile-b;gitlab::agile/reviews\n"

func place(t *testing.T, services *Services, repository, venue string) Placement {
	t.Helper()
	spec, err := ParseRepositorySpec(repository)
	if err != nil {
		t.Fatal(err)
	}
	placement, err := services.Place(spec, venue)
	if err != nil {
		t.Fatal(err)
	}
	return placement
}

// A venue nobody has settled yet does not make an organisation of some venue
// an author's: the venues it would be right for are named instead.
func TestPlaceWithoutAVenue(t *testing.T) {
	s := newStub(t)
	s.register(registerRow, organisationsCSV)
	if got := place(t, s.services, "github::agile-b/paper", ""); got.Allowed || !slices.Equal(got.Venues, []string{"AGILEGIS"}) {
		t.Errorf("placed as %+v, want AGILEGIS named", got)
	}
	if got := place(t, s.services, "github::a-made-up-author/paper", ""); got.Allowed || len(got.Venues) != 0 {
		t.Errorf("placed as %+v, want nothing that allows it", got)
	}
	if got := place(t, s.services, "github::agile-b/paper", "agilegis"); !got.Allowed {
		t.Errorf("placed as %+v, want it allowed for the venue, however capitalised", got)
	}
}

// What every venue allows needs no list, and an unreadable one is not asked.
func TestPlaceAsksTheListOnlyWhenItMatters(t *testing.T) {
	s := newStub(t)
	s.register(registerRow, "")
	for _, repository := range []string{"github::codecheckers/demo", "gitlab::cdchck/group/demo", "osf::abcde", "zenodo::123"} {
		if got := place(t, s.services, repository, "GigaScience"); !got.Allowed {
			t.Errorf("%s is not allowed: %+v", repository, got)
		}
	}
	spec, _ := ParseRepositorySpec("github::a-made-up-author/paper")
	if got, err := s.services.Place(spec, "GigaScience"); err == nil {
		t.Errorf("an unreadable list was an answer: %+v", got)
	}
}

// --- the cache -------------------------------------------------------------

var cacheStart = time.Date(2026, time.December, 16, 9, 0, 0, 0, time.UTC)

func listing(cell string) venues {
	return venues{{Name: "V", Organisations: readOrganisations(cell)}}
}

func TestOrganisationsCacheExpires(t *testing.T) {
	var cache Organisations
	reads := 0
	read := func() (venues, error) { reads++; return listing("github::org-a"), nil }
	for _, step := range []struct {
		after time.Duration
		reads int
	}{{0, 1}, {time.Hour, 1}, {organisationsTTL - time.Second, 1}, {organisationsTTL, 2}} {
		if _, err := cache.get(cacheStart.Add(step.after), read); err != nil || reads != step.reads {
			t.Errorf("after %s: %d reads, error %v; want %d", step.after, reads, err, step.reads)
		}
	}
}

// A failure keeps the previous list and is not repeated for a while; without
// a previous list it is the answer.
func TestOrganisationsCacheKeepsTheListThroughAFailure(t *testing.T) {
	var cache Organisations
	down, reads := errors.New("down"), 0
	failing := func() (venues, error) { reads++; return nil, down }

	if _, err := cache.get(cacheStart, failing); !errors.Is(err, down) {
		t.Errorf("nothing was ever read, and the error is %v", err)
	}
	if _, err := cache.get(cacheStart.Add(time.Minute), failing); !errors.Is(err, down) || reads != 1 {
		t.Errorf("asked %d times within the retry window, error %v", reads, err)
	}

	cache.store(cacheStart, listing("github::org-a"))
	later := cacheStart.Add(organisationsTTL)
	for _, at := range []time.Time{later, later.Add(time.Minute)} {
		got, err := cache.get(at, failing)
		if err != nil || len(got) != 1 {
			t.Errorf("the previous list is gone: %v, %v", got, err)
		}
	}
	if reads != 2 {
		t.Errorf("read %d times, want one for the expiry and none within the retry window", reads)
	}
	if cache.get(later.Add(organisationsRetry), failing); reads != 3 {
		t.Errorf("read %d times, want another try after the retry window", reads)
	}
}

func TestOrganisationsCacheSharesOneRead(t *testing.T) {
	var cache Organisations
	var reads atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			got, err := cache.get(cacheStart, func() (venues, error) {
				reads.Add(1)
				time.Sleep(10 * time.Millisecond)
				return listing("github::org-a"), nil
			})
			if err != nil || len(got) != 1 {
				t.Errorf("got %v, %v", got, err)
			}
		})
	}
	wg.Wait()
	if reads.Load() != 1 {
		t.Errorf("%d reads for commands arriving together, want 1", reads.Load())
	}
}

// The list outlives the command that read it, and a command that downloads
// venues.csv for the register rules brings it up to date.
func TestOrganisationsBetweenCommands(t *testing.T) {
	s := newStub(t)
	s.services.Organisations = &Organisations{}
	s.register(registerRow, organisationsCSV)
	if !place(t, s.services.Fresh(), "github::agile-a/paper", "AGILEGIS").Allowed {
		t.Fatal("the organisation is not allowed")
	}

	// The file changes: the next command still answers from the copy in hand...
	s.register(registerRow, strings.ReplaceAll(organisationsCSV, "agile-a", "agile-c"))
	if place(t, s.services.Fresh(), "github::agile-c/paper", "AGILEGIS").Allowed {
		t.Error("the list was read again")
	}
	// ...until one reads the register.
	if _, err := s.services.Fresh().registerCSV(); err != nil {
		t.Fatal(err)
	}
	if !place(t, s.services.Fresh(), "github::agile-c/paper", "AGILEGIS").Allowed {
		t.Error("reading the register did not update the list")
	}

	// A venues.csv that cannot be read takes nothing away.
	s.Status("/raw/codecheckers/testing/HEAD/venues.csv", http.StatusBadGateway)
	s.services.Fresh().registerCSV()
	if !place(t, s.services.Fresh(), "github::agile-c/paper", "AGILEGIS").Allowed {
		t.Error("a failed read replaced the list")
	}
}

func TestLoadOrganisations(t *testing.T) {
	s := newStub(t)
	s.services.Organisations = &Organisations{}
	s.register(registerRow, organisationsCSV)
	if venues, err := s.services.LoadOrganisations(); err != nil || venues != 1 {
		t.Errorf("loaded %d venues with organisations, %v; want 1", venues, err)
	}
	s.Status("/raw/codecheckers/testing/HEAD/venues.csv", http.StatusBadGateway)
	if !place(t, s.services.Fresh(), "github::agile-a/paper", "AGILEGIS").Allowed {
		t.Error("the list loaded at startup is not used")
	}
}
