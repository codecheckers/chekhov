package check

import (
	"cmp"
	"errors"
	"fmt"
	neturl "net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/codecheckers/chekhov/internal/safe"
)

// What a repository says about itself, for finding somebody who could check
// it: its README, what it depends on, its codecheck.yml, and its tags.
//
// One listing says which files there are, and only those are asked for. A file
// that is not there is no news this early; one that could not be read is named
// and costs none of the others. Nothing read is judged here: what of it counts
// is internal/suggest's to say.

const (
	// evidenceLimit is how much of one file is read. Files are read at once,
	// and the deployment has some 25 MB to spare for all of them.
	evidenceLimit = 256 << 10
	// mostDependencyFiles is how many are read: a repository of many projects
	// says no more about the paper with its thirteenth.
	mostDependencyFiles = 12
)

// RepositoryEvidence is what was found.
type RepositoryEvidence struct {
	// Config is the codecheck.yml, nil without one that can be read, and
	// ConfigFile where it is.
	Config     *Config
	ConfigFile EvidenceFile
	// Readme is nil when there is none.
	Readme       *EvidenceFile
	Dependencies []DependencyFile
	// Skipped is how many more dependency files there are.
	Skipped int
	// FileLanguages are inferred from the file names of a deposit, which has
	// no language statistics; empty for a repository that has them.
	FileLanguages []string
	Unread        []UnreadFile
}

// An EvidenceFile is one file that was read, up to evidenceLimit.
type EvidenceFile struct {
	// Name is the path in the repository, and URL where a person can read it:
	// the file, or the whole deposit where a file has no page.
	Name, URL string
	Text      string
	// Cut says there is more of the file than Text.
	Cut bool
}

// A DependencyFile is one of them with what it declares.
type DependencyFile struct {
	EvidenceFile
	Languages []string
	Packages  []Package
	// Lock says the file is a lock file, read for want of the manifest:
	// its packages include all those the paper's own pull in.
	Lock bool
}

// An UnreadFile is there and could not be read.
type UnreadFile struct {
	Name string
	Err  error
}

// NamedCodecheckers are the codecheckers a codecheck.yml names, passing over
// what the template leaves to fill in.
func (c Config) NamedCodecheckers() []Person {
	var named []Person
	for _, person := range c.Codechecker {
		if isPlaceholder(person.Name) || isPlaceholder(person.ORCID) ||
			strings.TrimSpace(person.Name+person.ORCID) == "" {
			continue
		}
		named = append(named, person)
	}
	return named
}

// PaperDOI is the DOI of the paper under check, empty when the codecheck.yml
// gives none.
//
// Only the characters a DOI is written in: it is somebody else's text, and goes
// into a reply when it cannot be followed.
func (c Config) PaperDOI() string {
	doi := DOIIn(c.Paper.Reference)
	if isPlaceholder(doi) || !plainDOI.MatchString(doi) || strings.Contains(doi, "www.") {
		return ""
	}
	return doi
}

var plainDOI = regexp.MustCompile(`^10\.[0-9]{4,}/[-._;()/:A-Za-z0-9]+$`)

// RepositoryEvidence reads what a repository says about itself.
//
// All of it is read in the directory the spec names, and the root of the
// repository is left alone.
func (s *Services) RepositoryEvidence(spec RepositorySpec) (RepositoryEvidence, error) {
	var evidence RepositoryEvidence
	if !s.Enabled() {
		return evidence, fmt.Errorf("reading the files of %s needs the external services", spec)
	}
	source := &evidenceSource{spec: spec.Copy(), bundle: bundleFor(spec.Copy(), s)}
	if source.bundle == nil {
		return evidence, fmt.Errorf("unsupported repository type %q", spec.Type)
	}
	here, err := source.list(spec.SubPath)
	if err != nil {
		return evidence, err
	}

	if !spec.isForge() {
		evidence.FileLanguages = languagesOfFiles(here)
	}
	if holds(here, "codecheck.yml", false) {
		evidence.readConfig(source.file(spec.SubPath, "codecheck.yml"))
	}

	// Not the root of a directory's repository: that is a collection of
	// checks, and what it depends on is not this paper's.
	files := source.dependencyFiles(spec.SubPath, here)
	for _, binder := range []string{".binder", "binder"} {
		if !holds(here, binder, true) {
			continue
		}
		inside := path.Join(spec.SubPath, binder)
		entries, err := source.list(inside)
		if err != nil {
			evidence.Unread = append(evidence.Unread, UnreadFile{inside, err})
			continue
		}
		files = append(files, source.dependencyFiles(inside, entries)...)
	}
	if len(files) > mostDependencyFiles {
		evidence.Skipped = len(files) - mostDependencyFiles
		files = files[:mostDependencyFiles]
	}
	if name := readmeOf(here); name != "" {
		files = append(files, source.file(spec.SubPath, name))
	}

	var wg sync.WaitGroup
	for _, file := range files {
		safe.Go(&wg, "reading "+file.Name, file.read, func(err error) { file.err = err })
	}
	wg.Wait()
	for _, file := range files {
		switch {
		case file.err != nil:
			evidence.Unread = append(evidence.Unread, UnreadFile{file.Name, file.err})
		case file.kind == nil:
			evidence.Readme = &file.EvidenceFile
		default:
			languages, packages := file.kind.read(file.Text)
			// What it says is in hand, and the text is not needed twice.
			file.Text = ""
			evidence.Dependencies = append(evidence.Dependencies,
				DependencyFile{file.EvidenceFile, languages, packages, file.kind.role == lock})
		}
	}
	return evidence, nil
}

// readConfig reads the codecheck.yml. Why one does not parse is not said: the
// parser quotes the file, and the author will hear it from `check`.
func (e *RepositoryEvidence) readConfig(file *evidenceFile) {
	file.read()
	if file.err == nil && file.Cut {
		file.err = errors.New("it is too long for a codecheck.yml")
	}
	if file.err == nil {
		if read := FromBytes([]byte(file.Text)); read.ParseError != nil {
			file.err = errors.New("it is not valid")
		} else {
			e.Config, e.ConfigFile = &read.Config, file.EvidenceFile
			return
		}
	}
	e.Unread = append(e.Unread, UnreadFile{file.Name, file.err})
}

// --- its files ---

// An evidenceSource is the repository the files are read from, whole: every
// path is one in the repository.
type evidenceSource struct {
	spec   RepositorySpec
	bundle repositoryBundle
}

func (s *evidenceSource) list(dir string) ([]BundleEntry, error) {
	entries, err := s.bundle.List(dir)
	if IsNotFound(err) && dir == "" && s.spec.isForge() {
		// How a forge answers for an empty repository. One that is not there
		// is reported by whoever asks for its languages.
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not list the files of %s: %w", s.spec, err)
	}
	return entries, nil
}

// dependencyFiles are those of one directory to read, lock files only where no
// manifest of the same registry is beside them.
func (s *evidenceSource) dependencyFiles(dir string, entries []BundleEntry) []*evidenceFile {
	var files []*evidenceFile
	manifests := map[string]bool{}
	for _, entry := range entries {
		if kind := dependencyKindOf(entry.Name); kind != nil && !entry.IsDir {
			file := s.file(dir, entry.Name)
			file.kind = kind
			files = append(files, file)
			if kind.role == manifest {
				manifests[kind.registry] = true
			}
		}
	}
	return slices.DeleteFunc(files, func(file *evidenceFile) bool {
		return file.kind.role == lock && manifests[file.kind.registry]
	})
}

func (s *evidenceSource) file(dir, name string) *evidenceFile {
	name = path.Join(dir, name)
	return &evidenceFile{bundle: s.bundle, EvidenceFile: EvidenceFile{Name: name,
		// Somebody else named the file, and the address is for a reply.
		URL: cmp.Or(s.spec.FileURL(escapePathSegments(name)), s.spec.URL())}}
}

// An evidenceFile is one file to read; kind is nil for prose.
type evidenceFile struct {
	EvidenceFile
	bundle repositoryBundle
	kind   *dependencyKind
	err    error
}

func (f *evidenceFile) read() {
	if f.kind != nil && f.kind.presenceOnly() {
		return
	}
	// One more than is kept, to see that there is more.
	raw, err := f.bundle.readUpTo(f.Name, evidenceLimit+1)
	if err != nil {
		f.err = err
		return
	}
	if len(raw) > evidenceLimit {
		raw, f.Cut = raw[:evidenceLimit], true
	}
	f.Text = strings.ToValidUTF8(string(raw), "")
}

// readmeText is a README in a format that is text, best first; another is
// rendered, or binary.
var readmeText = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^README\.(md|markdown)$`),
	regexp.MustCompile(`(?i)^README\.(rmd|qmd|rst|txt|org|adoc)$`),
	regexp.MustCompile(`(?i)^README$`),
}

// readmeOf is the README of a listing to read, empty when it has none in text.
func readmeOf(entries []BundleEntry) string {
	for _, name := range readmeText {
		if found := fileNamed(entries, name); found != "" {
			return found
		}
	}
	return ""
}

// holds says a listing has a file, or a directory, of this name.
func holds(entries []BundleEntry, name string, dir bool) bool {
	return slices.ContainsFunc(entries, func(entry BundleEntry) bool {
		return entry.Name == name && entry.IsDir == dir
	})
}

// --- tags ---

// TagsURL is where a repository's tags are read.
func (s *Services) TagsURL(spec RepositorySpec) string {
	switch spec.Type {
	case "github":
		return s.GitHub + "/repos/" + spec.Path
	case "gitlab":
		return s.GitLab + "/api/v4/projects/" + neturl.PathEscape(spec.Path)
	case "osf":
		return s.OSF + "/nodes/" + spec.Path + "/"
	case "zenodo", "zenodo-sandbox":
		return spec.zenodoRecordURL(s)
	default:
		return ""
	}
}

// Tags are the topics, tags or keywords its owner gave a repository.
func (s *Services) Tags(spec RepositorySpec) ([]string, error) {
	url := s.TagsURL(spec)
	if !s.Enabled() || url == "" {
		return nil, fmt.Errorf("reading the tags of %s needs the external services", spec)
	}
	var tags []string
	var err error
	switch spec.Type {
	case "github", "gitlab":
		var repository struct {
			Topics []string `json:"topics"`
		}
		if spec.Type == "github" {
			err = s.github(url, &repository)
		} else {
			err = s.getJSON(url, nil, &repository)
		}
		tags = repository.Topics
	case "osf":
		var node struct {
			Data struct {
				Attributes struct {
					Tags []string `json:"tags"`
				} `json:"attributes"`
			} `json:"data"`
		}
		err = s.getJSON(url, nil, &node)
		tags = node.Data.Attributes.Tags
	default:
		var record zenodoRecord
		record, err = s.zenodoRecordOf(spec)
		tags = record.keywords()
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the tags of %s: %w", spec, err)
	}
	return tags, nil
}
