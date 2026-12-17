package check

import (
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// What a dependency file says a repository runs on: its language, and the
// packages it names.
//
// Read line by line and never evaluated. Each format is read just far enough
// to find the names, so that a file cut short or not quite valid still says
// what it can; for a suggestion, a name missed costs little.

// The registries a package name is looked up in. The same name is different
// software in another one.
const (
	RegistryR      = "R"
	RegistryPython = "Python"
	RegistryJulia  = "Julia"
	RegistryNPM    = "npm"
	// RegistryConda is for what is neither an R nor a Python package: the
	// command-line tools only an environment.yml can name.
	RegistryConda = "conda"
)

// A Package is one name a dependency file declares.
type Package struct{ Registry, Name string }

var pythonSeparators = regexp.MustCompile(`[-_.]+`)

// Key is what two spellings of one package have in common. PyPI reads a dash,
// a dot and an underscore as the same; the others ignore case at most.
func (p Package) Key() string {
	name := strings.ToLower(p.Name)
	if p.Registry == RegistryPython {
		name = pythonSeparators.ReplaceAllString(name, "-")
	}
	return p.Registry + "/" + name
}

// A dependencyKind is one kind of dependency file.
type dependencyKind struct {
	name *regexp.Regexp
	// language is what the file's presence says, and names finds the packages
	// of registry in it. Without names, its name is all there is to read.
	language, registry string
	names              func(text string) []string
	role               dependencyRole
	// custom reads the kinds that say more than one language.
	custom func(text string) (languages []string, packages []Package)
}

// A dependencyRole says which files stand for which. A lock file beside its
// manifest is not read: it names everything the packages pull in, which says
// little about the paper. An install.R is neither, because it often only
// restores the lock.
type dependencyRole int

const (
	neither dependencyRole = iota
	manifest
	lock
)

func named(pattern string) *regexp.Regexp { return regexp.MustCompile("^(?:" + pattern + ")$") }

var dependencyKinds = []dependencyKind{
	{name: named(`DESCRIPTION`), language: "R", registry: RegistryR, role: manifest, names: descriptionPackages},
	{name: named(`renv\.lock`), language: "R", registry: RegistryR, role: lock, names: everyMatch(`"Package":\s*"([^"]+)"`)},
	{name: named(`install\.R`), language: "R", registry: RegistryR, names: installedPackages},

	{name: named(`requirements[\w.-]*\.txt`), language: "Python", registry: RegistryPython, role: manifest, names: requirementLines},
	{name: named(`pyproject\.toml`), language: "Python", registry: RegistryPython, role: manifest, names: pyprojectPackages},
	{name: named(`setup\.py`), language: "Python", registry: RegistryPython, role: manifest, names: setupPyPackages},
	{name: named(`setup\.cfg`), language: "Python", registry: RegistryPython, role: manifest, names: setupCfgPackages},
	{name: named(`Pipfile`), language: "Python", registry: RegistryPython, role: manifest, names: tomlKeysOf("packages", "dev-packages")},
	{name: named(`Pipfile\.lock`), language: "Python", registry: RegistryPython, role: lock, names: pipfileLockPackages},
	{name: named(`(?:poetry|uv)\.lock`), language: "Python", registry: RegistryPython, role: lock, names: everyMatch(`(?m)^name = "([^"]+)"`)},
	{name: named(`environment\.ya?ml`), registry: RegistryPython, role: manifest, custom: environmentPackages},

	{name: named(`Project\.toml`), language: "Julia", registry: RegistryJulia, role: manifest, names: tomlKeysOf("deps")},
	{name: named(`Manifest\.toml`), language: "Julia", registry: RegistryJulia, role: lock, names: everyMatch(`(?m)^\[\[(?:deps\.)?([\w-]+)\]\]`)},
	{name: named(`package\.json`), language: "JavaScript", registry: RegistryNPM, role: manifest, names: packageJSONPackages},

	{name: named(`(?:Dockerfile|Containerfile)(?:\.[\w@.-]+)?`), custom: baseImageLanguages},
	{name: named(`[\w.-]+\.def`), custom: baseImageLanguages},
	{name: named(`Snakefile`), language: "Snakemake"},
	{name: named(`nextflow\.config`), language: "Nextflow"},
}

// presenceOnly says there is nothing to read in the file.
func (k *dependencyKind) presenceOnly() bool { return k.names == nil && k.custom == nil }

// read is the languages and the packages a file of this kind says.
func (k *dependencyKind) read(text string) (languages []string, packages []Package) {
	if k.custom != nil {
		return k.custom(text)
	}
	if k.names != nil {
		for _, name := range k.names(text) {
			packages = append(packages, Package{k.registry, name})
		}
	}
	return []string{k.language}, packages
}

// dependencyKindOf is how to read a file of this name, nil for one that is no
// dependency file.
func dependencyKindOf(name string) *dependencyKind {
	for i := range dependencyKinds {
		if dependencyKinds[i].name.MatchString(name) {
			return &dependencyKinds[i]
		}
	}
	return nil
}

func everyMatch(pattern string) func(string) []string {
	compiled := regexp.MustCompile(pattern)
	return func(text string) []string {
		var names []string
		for _, match := range compiled.FindAllStringSubmatch(text, -1) {
			names = append(names, match[1])
		}
		return names
	}
}

// requirement is the name at the start of "scikit-learn[io]>=1.2 ; python<4",
// and no match for an option, an address or a path.
var requirement = regexp.MustCompile(`^\s*([A-Za-z0-9](?:[\w.-]*\w)?)\s*(?:$|[\[<>=!~;@(,])`)

func requirementsIn(lines []string) []string {
	var names []string
	for _, line := range lines {
		if match := requirement.FindStringSubmatch(line); match != nil {
			names = append(names, match[1])
		}
	}
	return names
}

func requirementLines(text string) []string { return requirementsIn(linesWithoutComments(text)) }

// linesWithoutComments are the lines of a text without their comments.
func linesWithoutComments(text string) []string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(withoutComment(line), " \t\r")
	}
	return lines
}

// withoutComment is a line up to a # that is not inside quotes.
func withoutComment(line string) string {
	var quote rune
	for at, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '#':
			return line[:at]
		}
	}
	return line
}

// quotedInBrackets are the quoted strings of the brackets a text opens with,
// up to where they close. A string given to a named argument is left out:
// repos = "https://..." is no package.
//
// end is where the reading stopped. Whoever looks for more goes on from there:
// starting over inside brackets that never close takes quarter of a minute in
// a file of nothing else.
func quotedInBrackets(text string) (found []string, end int) {
	depth, start := 0, 0
	var quote, before rune
	for at, r := range text {
		switch {
		case quote != 0:
			if r == quote {
				if quote = 0; before != '=' {
					found = append(found, text[start:at])
				}
				before = r
			}
			continue
		case r == '"' || r == '\'':
			quote, start = r, at+1
			continue
		case strings.ContainsRune("([{", r):
			depth++
		case strings.ContainsRune(")]}", r):
			if depth--; depth <= 0 {
				return found, at
			}
		}
		if !strings.ContainsRune(" \t\r\n", r) {
			before = r
		}
	}
	return found, len(text)
}

// --- R ---

var descriptionField = regexp.MustCompile(`^([A-Za-z@/]+):(.*)$`)

func descriptionPackages(text string) []string {
	var names []string
	field := ""
	for _, line := range strings.Split(text, "\n") {
		if match := descriptionField.FindStringSubmatch(line); match != nil {
			field, line = match[1], match[2]
		}
		switch field {
		case "Depends", "Imports", "Suggests", "LinkingTo":
			for _, name := range requirementsIn(strings.Split(line, ",")) {
				if name != "R" {
					names = append(names, name)
				}
			}
		case "Remotes":
			names = append(names, remoteNames(strings.Split(line, ","))...)
		}
	}
	return names
}

var (
	installCall = regexp.MustCompile(`\b(?:install\.packages|install_(?:github|gitlab|cran|bioc|version)|BiocManager::install|pkg_install)\s*\(`)
	rName       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9.]+$`)
)

// installedPackages are the names written in the calls that install them. A
// vector put together elsewhere in the script is not followed.
func installedPackages(text string) []string {
	text = strings.Join(linesWithoutComments(text), "\n")
	var names []string
	resume := 0
	for _, call := range installCall.FindAllStringIndex(text, -1) {
		opening := call[1] - 1
		if opening < resume {
			continue
		}
		quoted, end := quotedInBrackets(text[opening:])
		names = append(names, remoteNames(quoted)...)
		resume = opening + end
	}
	return names
}

// remoteNames are the packages of "sf" and "github::owner/gstat@v1" alike: a
// repository of an R package is mostly named after it.
func remoteNames(written []string) []string {
	var names []string
	for _, name := range written {
		if strings.Contains(name, "://") {
			continue
		}
		name, _, _ = strings.Cut(strings.TrimSpace(name), "@")
		if name = path.Base(name); rName.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

// --- Python ---

var (
	tomlSection = regexp.MustCompile(`^\s*\[([^\[\]]+)\]\s*$`)
	tomlKey     = regexp.MustCompile(`^\s*"?([\w.-]+)"?\s*=`)
)

// tomlKeys hands every key of a TOML file to each, with the section it is in
// and where in the text its line starts.
func tomlKeys(text string, each func(at int, section, key string)) {
	section, at := "", 0
	for line := range strings.SplitSeq(text, "\n") {
		if match := tomlSection.FindStringSubmatch(line); match != nil {
			section = strings.TrimSpace(match[1])
		} else if match := tomlKey.FindStringSubmatch(line); match != nil {
			each(at, section, match[1])
		}
		at += len(line) + 1
	}
}

// tomlKeysOf are the keys of some sections, where the package is the key.
func tomlKeysOf(sections ...string) func(string) []string {
	return func(text string) []string {
		var names []string
		tomlKeys(text, func(_ int, section, key string) {
			if slices.Contains(sections, section) {
				names = append(names, key)
			}
		})
		return names
	}
}

var poetryDependencies = regexp.MustCompile(`^tool\.poetry\.(?:group\.[\w-]+\.|dev-)?dependencies$`)

func pyprojectPackages(text string) []string {
	var names []string
	text = strings.Join(linesWithoutComments(text), "\n")
	resume := 0
	tomlKeys(text, func(at int, section, key string) {
		switch {
		case at < resume:
		case section == "project" && key == "dependencies",
			section == "project.optional-dependencies", section == "dependency-groups":
			value := at + strings.IndexByte(text[at:], '=') + 1
			quoted, end := quotedInBrackets(text[value:])
			names = append(names, requirementsIn(quoted)...)
			resume = value + end
		case poetryDependencies.MatchString(section) && key != "python":
			names = append(names, key)
		}
	})
	return names
}

var installRequires = regexp.MustCompile(`\binstall_requires\s*=\s*\[`)

func setupPyPackages(text string) []string {
	text = strings.Join(linesWithoutComments(text), "\n")
	at := installRequires.FindStringIndex(text)
	if at == nil {
		return nil
	}
	quoted, _ := quotedInBrackets(text[at[1]-1:])
	return requirementsIn(quoted)
}

func setupCfgPackages(text string) []string {
	var names []string
	inside := false
	for _, line := range linesWithoutComments(text) {
		if line == "" {
			continue
		}
		if line != strings.TrimLeft(line, " \t") {
			if inside {
				names = append(names, requirementsIn([]string{line})...)
			}
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		if inside = strings.TrimSpace(key) == "install_requires"; inside {
			names = append(names, requirementsIn([]string{value})...)
		}
	}
	return names
}

var (
	pipfileLockSection = regexp.MustCompile(`^ {4}"([\w-]+)": \{`)
	pipfileLockPackage = regexp.MustCompile(`^ {8}"([^"]+)": \{`)
)

// pipfileLockPackages goes by the indentation pipenv writes, so that a file
// cut short is read as far as it goes.
func pipfileLockPackages(text string) []string {
	var names []string
	section := ""
	for _, line := range strings.Split(text, "\n") {
		if match := pipfileLockSection.FindStringSubmatch(line); match != nil {
			section = match[1]
		} else if match := pipfileLockPackage.FindStringSubmatch(line); match != nil && section != "_meta" {
			names = append(names, match[1])
		}
	}
	return names
}

var (
	yamlTopLevelKey = regexp.MustCompile(`^([\w-]+):`)
	condaPackage    = regexp.MustCompile(`^(\s*)-\s*["']?(?:[\w./-]+::)?([A-Za-z0-9_][\w.-]*)(:?)`)
)

// environmentPackages reads a conda environment, where R packages carry a
// prefix and anything else is from PyPI or a tool of its own: both are asked.
func environmentPackages(text string) (languages []string, packages []Package) {
	var usesR, usesPython bool
	inside, pipIndent := false, -1
	for _, line := range linesWithoutComments(text) {
		if match := yamlTopLevelKey.FindStringSubmatch(line); match != nil {
			inside = match[1] == "dependencies"
			continue
		}
		match := condaPackage.FindStringSubmatch(line)
		if !inside || match == nil {
			continue
		}
		indent, name := len(match[1]), match[2]
		if pipIndent >= 0 && indent > pipIndent {
			packages = append(packages, Package{RegistryPython, name})
			continue
		}
		pipIndent = -1
		prefix, rest, prefixed := strings.Cut(name, "-")
		switch {
		case name == "pip" && match[3] == ":":
			usesPython, pipIndent = true, indent
		case name == "python" || name == "pip":
			usesPython = true
		case name == "r-base":
			usesR = true
		case prefixed && (prefix == "r" || prefix == "bioconductor"):
			usesR = true
			packages = append(packages, Package{RegistryR, rest})
		default:
			packages = append(packages, Package{RegistryPython, name}, Package{RegistryConda, name})
		}
	}
	if usesR {
		languages = append(languages, "R")
	}
	// An environment for R names tools beside it, which are not Python.
	if usesPython || !usesR {
		languages = append(languages, "Python")
	}
	return languages, packages
}

// --- JavaScript, containers ---

func packageJSONPackages(text string) []string {
	var file struct {
		Dependencies    map[string]any `json:"dependencies"`
		DevDependencies map[string]any `json:"devDependencies"`
	}
	if json.Unmarshal([]byte(text), &file) != nil {
		return nil
	}
	return append(slices.Sorted(maps.Keys(file.Dependencies)), slices.Sorted(maps.Keys(file.DevDependencies))...)
}

var (
	// baseImage is the image a container is built from: FROM in a Dockerfile,
	// From: in an Apptainer definition.
	baseImage      = regexp.MustCompile(`(?im)^\s*FROM:?\s+(?:--platform=\S+\s+)?(\S+)`)
	imageLanguages = []struct {
		image    *regexp.Regexp
		language string
	}{
		{regexp.MustCompile(`(^|/)(rocker/[\w.-]+|r-base)(:|@|$)`), "R"},
		{regexp.MustCompile(`(^|/)python(:|@|$)`), "Python"},
		{regexp.MustCompile(`(^|/)julia(:|@|$)`), "Julia"},
	}
)

// baseImageLanguages reads only what a container starts from. What it goes on
// to install is a script, and that it is a container says little of a paper.
func baseImageLanguages(text string) ([]string, []Package) {
	var languages []string
	for _, match := range baseImage.FindAllStringSubmatch(text, -1) {
		for _, known := range imageLanguages {
			if known.image.MatchString(match[1]) && !slices.Contains(languages, known.language) {
				languages = append(languages, known.language)
			}
		}
	}
	return languages, nil
}
