package registration

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/codecheckers/chekhov/internal/check"
)

// The rows of the list files, as a pull request changes them. A registration
// is checked while somebody can still be asked about it, and a warning is
// enough there; a row on its way into a list may never be looked at again, so
// what is insufficient or contradicts itself holds it up.

// The other two lists, of people who codecheck for an institution or a
// conference.
const (
	InstitutionalList = "institutional-codecheckers.csv"
	AgileList         = "agile-codecheckers.csv"
)

// mostRows is the most new and changed rows one check looks at: each asks
// ORCID and GitHub, and whoever opens a pull request chooses how many there
// are.
const mostRows = 200

// ListNames are the list files, in the order they are reported.
var ListNames = []string{RegistrationList, InstitutionalList, AgileList}

// listColumns are each list's columns, and optional the ones a file may be
// without: the registration column came after the rows did.
var (
	listColumns = map[string][]string{
		RegistrationList:  append(slices.Clone(columns), RegistrationColumn),
		InstitutionalList: {"name", "handle", "ORCID", "institution", "fediverse"},
		AgileList:         {"name", "handle", "ORCID", "fediverse"},
	}
	optionalColumns = map[string]bool{RegistrationColumn: true}
)

// unknownValue is what the other two lists write for a handle or an ORCID
// nobody knows.
const unknownValue = "NA"

// ListWorld is what the rows are checked against.
type ListWorld struct {
	ORCID func(ctx context.Context, orcid string) (check.ORCIDProfile, error)
	// Login is a GitHub account as GitHub spells it; check.IsNotFound for
	// none.
	Login func(ctx context.Context, login string) (string, error)
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

// A FileReport is what one list file needs.
type FileReport struct {
	File string
	// Findings are about the file as a whole: its header, or that it could
	// not be read.
	Findings []Finding
	// Rows are the new and changed rows, in the file's order.
	Rows []RowReport
	// Every says there was no base: these are all the rows, not a change's.
	Every bool
}

// A RowReport is what one new or changed row needs.
type RowReport struct {
	Line     int
	Handle   string
	Findings []Finding
}

// ChangedRows are the rows of one list file that base does not have, by
// column name.
func ChangedRows(file, head, base string) ([]map[string]string, error) {
	_, rows, err := readList(file, head)
	if err != nil {
		return nil, err
	}
	var changed []map[string]string
	for _, row := range newRows(file, rows, map[string]string{file: base}) {
		for column, value := range row.values {
			row.values[column] = strings.TrimSpace(value)
		}
		changed = append(changed, row.values)
	}
	return changed, nil
}

// CheckedRows is how many rows the reports looked at.
func CheckedRows(reports []FileReport) int {
	rows := 0
	for _, report := range reports {
		rows += len(report.Rows)
	}
	return rows
}

// Passes reports whether nothing holds any row or file up.
func Passes(reports []FileReport) bool {
	for _, report := range reports {
		if slices.ContainsFunc(report.Findings, Finding.Blocks) {
			return false
		}
		for _, row := range report.Rows {
			if slices.ContainsFunc(row.Findings, Finding.Blocks) {
				return false
			}
		}
	}
	return true
}

// listRow is one row of a list file as written.
type listRow struct {
	file   string
	line   int
	header []string
	cells  []string
	// values are the cells by column name, and broken the columns whose cell
	// held a line break or another control character.
	values map[string]string
	broken []string
	// onlyRegistration says all that changed is an empty `registration` cell
	// filled in, so the rest of the row is not this change's to answer for.
	onlyRegistration bool
}

func (r listRow) handle() string { return strings.ToLower(login(r.values["handle"])) }

func (r listRow) orcid() string { return check.ORCIDDigits(r.values["ORCID"]) }

// identity is the row as written, whatever the order of the columns: an empty
// cell says nothing, so a column added to a file changes none of its rows. A
// cell too few, or one more than the header names, does.
func (r listRow) identity() string {
	var said []string
	for i, cell := range r.cells {
		switch {
		case i >= len(r.header):
			said = append(said, strconv.Itoa(i)+"\x00"+cell)
		case cell != "":
			said = append(said, r.header[i]+"\x00"+cell)
		}
	}
	slices.Sort(said)
	if len(r.cells) < len(r.header) {
		said = append(said, "short")
	}
	return strings.Join(said, "\x00")
}

// readList reads a list file strictly: the leniency a registration issue is
// read with would pass a quote the file itself cannot be read with.
func readList(file, text string) (header []string, rows []listRow, err error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	reader.FieldsPerRecord = -1
	header, err = reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, nil, errors.New("the file is empty")
	}
	if err != nil {
		return nil, nil, err
	}
	for i := range header {
		header[i], _ = oneLine(header[i])
	}
	for {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return header, rows, nil
		}
		if err != nil {
			return header, nil, err
		}
		line, _ := reader.FieldPos(0)
		row := listRow{file: file, line: line, header: header, cells: cells, values: map[string]string{}}
		for i, column := range header {
			if i < len(cells) {
				value, broken := oneLine(cells[i])
				if broken {
					row.broken = append(row.broken, column)
				}
				row.values[column] = value
			}
		}
		rows = append(rows, row)
	}
}

// oneLine is a cell on one line, and whether it was not: every value is quoted
// in backticks in a reply, which a blank line ends, so that what followed it
// would be read as markdown, a mention included.
func oneLine(cell string) (string, bool) {
	broken := false
	cell = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			broken = true
			return ' '
		}
		return r
	}, cell)
	return cell, broken
}

// headerProblems is what is wrong with a file's header.
func headerProblems(file string, header []string) []Finding {
	var findings []Finding
	want := listColumns[file]
	for i, column := range header {
		switch {
		case !slices.Contains(want, column):
			findings = append(findings, failed("The header has a column %s, which this list does not have.", code(column)))
		case slices.Contains(header[:i], column):
			findings = append(findings, failed("The header names %s twice.", code(column)))
		}
	}
	for _, column := range want {
		if !optionalColumns[column] && !slices.Contains(header, column) {
			findings = append(findings, failed("The header is missing the column %s.", code(column)))
		}
	}
	return findings
}

// droppedColumns are the columns a file had and no longer has: an optional one
// may be missing from a file that never had it, not be taken out of one.
func droppedColumns(file string, header []string, base map[string]string) []Finding {
	text, present := base[file]
	if !present {
		return nil
	}
	before, _, err := readList(file, text)
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, column := range before {
		// A required one is said to be missing already.
		if optionalColumns[column] && !slices.Contains(header, column) {
			findings = append(findings, failed("The column %s is gone.", code(column)))
		}
	}
	return findings
}

// CheckLists checks the rows of head that base does not have. head and base
// are the list files by name; a nil base checks every row.
func CheckLists(ctx context.Context, head, base map[string]string, world ListWorld) []FileReport {
	var reports []FileReport
	var all []listRow
	changed := map[string][]listRow{}
	for _, file := range ListNames {
		text, present := head[file]
		if !present {
			if _, was := base[file]; was {
				reports = append(reports, FileReport{File: file, Findings: []Finding{failed("The file is gone.")}})
			}
			continue
		}
		report := FileReport{File: file}
		before, was := base[file]
		header, rows, err := readList(file, text)
		if err != nil {
			report.Findings = []Finding{failed("I could not read the file as CSV (%s).", err)}
		} else {
			report.Findings = append(headerProblems(file, header), droppedColumns(file, header, base)...)
		}
		readable := len(report.Findings) == 0
		// A file this change does not touch is not failed for what was
		// wrong with it already.
		if was && before == text {
			report.Findings = nil
		}
		if readable {
			all = append(all, rows...)
			changed[file] = newRows(file, rows, base)
		}
		reports = append(reports, report)
	}
	total := 0
	for _, rows := range changed {
		total += len(rows)
	}
	for i := range reports {
		file := reports[i].File
		// The limit is for a change, whose rows whoever opened it chose.
		if base != nil && total > mostRows {
			if len(changed[file]) > 0 {
				reports[i].Findings = []Finding{finding(NotChecked, "%d rows of the lists are new or "+
					"changed, more than the %d I check at once.", total, mostRows)}
			}
			continue
		}
		for _, row := range changed[file] {
			reports[i].Rows = append(reports[i].Rows, checkRow(ctx, row, all, world))
		}
	}
	for i := range reports {
		reports[i].Every = base == nil
	}
	return reports
}

// newRows are the rows base does not have, one for one: a line written twice
// is one row more than it was.
func newRows(file string, rows []listRow, base map[string]string) []listRow {
	had := map[string]int{}
	if text, present := base[file]; present {
		// A base that cannot be read has no rows, so every row is checked.
		if _, before, err := readList(file, text); err == nil {
			for _, row := range before {
				had[row.identity()]++
			}
		}
	}
	var added []listRow
	for _, row := range rows {
		if key := row.identity(); had[key] > 0 {
			had[key]--
			continue
		}
		added = append(added, row)
	}
	// What is left of the base once the unchanged rows have taken theirs: a
	// row that is one of these but for its registration only had that filled.
	for i, row := range added {
		if row.values[RegistrationColumn] == "" {
			continue
		}
		without := row
		without.cells = slices.Clone(row.cells)
		if at := slices.Index(row.header, RegistrationColumn); at >= 0 && at < len(without.cells) {
			without.cells[at] = ""
		}
		if key := without.identity(); had[key] > 0 {
			had[key]--
			added[i].onlyRegistration = true
		}
	}
	return added
}

// registrationNumber is what is wrong with a `registration` cell.
func registrationNumber(number string) []Finding {
	if n, err := strconv.Atoi(number); number != "" && (err != nil || n <= 0) {
		return []Finding{failed("The `registration` column, %s, is not the number of an issue.", code(number))}
	}
	return nil
}

func checkRow(ctx context.Context, row listRow, all []listRow, world ListWorld) RowReport {
	report := RowReport{Line: row.line, Handle: strings.TrimSpace(row.values["handle"])}
	if len(row.cells) != len(row.header) {
		report.Findings = []Finding{failed("The row has %d fields, and the header has %d.", len(row.cells), len(row.header))}
		return report
	}
	if row.onlyRegistration {
		report.Findings = registrationNumber(row.values[RegistrationColumn])
		return report
	}
	var findings []Finding
	for _, column := range row.broken {
		findings = append(findings, failed("The %s column has a line break in it.", code(column)))
	}
	for _, column := range row.header {
		if value := row.values[column]; value != strings.TrimSpace(value) {
			findings = append(findings, failed("The %s column has a space before or after its value.", code(column)))
		}
		row.values[column] = strings.TrimSpace(row.values[column])
	}

	v := row.values
	unknownAllowed := row.file != RegistrationList
	known := func(column string) bool { return !unknownAllowed || v[column] != unknownValue }
	if written := handle(v["handle"]); known("handle") && v["handle"] != written && login(written) != "" {
		findings = append(findings, failed("The `handle` column, %s, is written %s in this list.",
			code(v["handle"]), code(written)))
	}
	if digits := check.ORCIDDigits(v["ORCID"]); known("ORCID") && digits != "" && v["ORCID"] != digits {
		findings = append(findings, failed("The `ORCID` column is written as the bare iD, %s.", code(digits)))
	}
	if written := fediverse(v["fediverse"]); written != "" && written != v["fediverse"] {
		findings = append(findings, failed("The `fediverse` column is written as `@user@instance`: %s.", code(written)))
	}

	registrant := Row{Name: v["name"], Handle: handle(v["handle"]), ORCID: check.ORCIDDigits(v["ORCID"])}
	switch row.file {
	case RegistrationList:
		registrant.Contact, registrant.Fields, registrant.Languages = v["contact"], list(v["fields"]), list(v["languages"])
		registrant.ECRUntil, registrant.ECRChecked = v["ecr_until"], v["ecr_checked"]
		registrant.Fediverse = fediverse(v["fediverse"])
		cells := make([]string, len(columns))
		for i, column := range columns {
			cells[i] = v[column]
		}
		findings = append(findings, form(registrant, cells)...)
		for _, column := range []string{"fields", "languages"} {
			if v[column] != "" && slices.ContainsFunc(strings.Split(v[column], ","), blank) {
				findings = append(findings, failed("The %s column has an empty item: a comma too many.", code(column)))
			}
		}
		findings = append(findings, aboutECR(checkedInTheFuture(v["ecr_checked"], world))...)
		findings = append(findings, registrationNumber(v[RegistrationColumn])...)
		contact, profile := orcid(ctx, registrant, World{ORCID: world.ORCID})
		findings = append(findings, contact...)
		if profile != nil {
			findings = append(findings, nameOnRecord(registrant, *profile)...)
		}
	default:
		// The registration list's rows are read by form, which says these.
		if v["name"] == "" {
			findings = append(findings, failed("The `name` column is empty."))
		}
		if known("handle") && !isHandle(registrant.Login()) {
			findings = append(findings, notAHandle(v["handle"]))
		}
		if v["fediverse"] != "" && fediverse(v["fediverse"]) == "" {
			findings = append(findings, notFediverse(v["fediverse"]))
		}
		if row.file == InstitutionalList && v["institution"] == "" {
			findings = append(findings, failed("The `institution` column is empty."))
		}
		findings = append(findings, otherORCID(ctx, registrant, v["ORCID"], world)...)
	}

	if login := registrant.Login(); known("handle") && isHandle(login) {
		findings = append(findings, githubAccount(ctx, login, world)...)
	}
	findings = append(findings, contradictions(row, all)...)
	report.Findings = strict(findings)
	return report
}

func blank(item string) bool { return strings.TrimSpace(item) == "" }

// checkedInTheFuture holds up a check dated after today.
func checkedInTheFuture(written string, world ListWorld) []Finding {
	month, _, found := strings.Cut(written, ";")
	when, err := time.Parse("2006-01", month)
	now := time.Now
	if world.Now != nil {
		now = world.Now
	}
	if !found || err != nil || !when.After(now()) {
		return nil
	}
	return []Finding{failed("`ecr_checked` says %s, which is in the future.", code(month))}
}

// otherORCID checks the ORCID of a row on the other two lists, where it may
// be unknown and there is no contact to go with it.
func otherORCID(ctx context.Context, row Row, written string, world ListWorld) []Finding {
	if written == unknownValue {
		return nil
	}
	if !check.ORCIDWellFormed(row.ORCID) {
		return []Finding{failed("The `ORCID` column, %s, is neither an ORCID iD nor `NA`.", code(written))}
	}
	profile, err := world.ORCID(ctx, row.ORCID)
	switch {
	case check.IsNotFound(err):
		return []Finding{failed("ORCID has no record %s.", code(row.ORCID))}
	case err != nil:
		return []Finding{finding(NotChecked, "I could not ask ORCID whether %s exists (%s).", code(row.ORCID), err)}
	}
	return nameOnRecord(row, profile)
}

// githubAccount asks GitHub whether a handle is somebody's.
func githubAccount(ctx context.Context, login string, world ListWorld) []Finding {
	spelled, err := world.Login(ctx, login)
	switch {
	case check.IsNotFound(err):
		return []Finding{failed("GitHub has no account %s.", code("@"+login))}
	case err != nil:
		return []Finding{finding(NotChecked, "I could not ask GitHub whether %s exists (%s).", code("@"+login), err)}
	case spelled != login:
		return []Finding{warning("GitHub writes %s as %s.", code("@"+login), code("@"+spelled))}
	}
	return nil
}

// contradictions are the other rows that are about the same person and say
// something else: a second row in one file, or a handle and an ORCID that two
// files pair differently. Being on several lists is possible.
func contradictions(row listRow, all []listRow) []Finding {
	var findings []Finding
	handle, orcid := row.handle(), row.orcid()
	known := func(value string) bool { return value != "" && value != strings.ToLower(unknownValue) }
	for _, other := range all {
		if other.file == row.file && other.line == row.line {
			continue
		}
		sameHandle := known(handle) && other.handle() == handle
		sameORCID := orcid != "" && other.orcid() == orcid
		where := fmt.Sprintf("%s line %d", code(other.file), other.line)
		switch {
		case other.file == row.file && (sameHandle || sameORCID):
			findings = append(findings, failed("The same person is on %s too: one row each.", where))
		case sameHandle && orcid != "" && other.orcid() != "" && !sameORCID:
			findings = append(findings, failed("%s has the same handle with another ORCID iD.", where))
		case sameORCID && known(handle) && known(other.handle()) && !sameHandle:
			findings = append(findings, failed("%s has the same ORCID iD with another handle.", where))
		}
	}
	return findings
}

// strict turns what a registration only warns of into what holds a row up,
// for the warnings that say an entry is insufficient or contradicts itself,
// and says the others of the change rather than of a registration.
func strict(findings []Finding) []Finding {
	for i, found := range findings {
		if found.inList != "" {
			findings[i] = Finding{Outcome: Failed, Text: found.inList, ecr: found.ecr}
			continue
		}
		findings[i].Text = strings.Replace(found.Text, holdsNothingUp, "This does not block the change; ", 1)
	}
	return findings
}
