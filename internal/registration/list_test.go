package registration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/codecheckers/chekhov/internal/check"
)

const (
	codecheckersHeader  = "name,handle,ORCID,contact,fields,languages,ecr_until,ecr_checked,fediverse,registration\n"
	institutionalHeader = "name,handle,ORCID,institution,fediverse\n"
	agileHeader         = "name,handle,ORCID,fediverse\n"
	// goodListRow is a row as the list holds it, with its registration.
	goodListRow = validRow + ",12\n"
)

// listsWith are the three lists, empty but for the rows given.
func listsWith(codecheckers, institutional, agile string) map[string]string {
	return map[string]string{
		"codecheckers.csv":               codecheckersHeader + codecheckers,
		"institutional-codecheckers.csv": institutionalHeader + institutional,
		"agile-codecheckers.csv":         agileHeader + agile,
	}
}

func listWorld() ListWorld {
	return ListWorld{
		ORCID: world().ORCID,
		Login: func(_ context.Context, login string) (string, error) { return login, nil },
		Now:   func() time.Time { return time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC) },
	}
}

// said is every finding of the reports that holds up, and every one that does
// not.
func said(reports []FileReport) (blocking, other string) {
	var held, rest []Finding
	for _, report := range reports {
		all := report.Findings
		for _, row := range report.Rows {
			all = append(all, row.Findings...)
		}
		for _, finding := range all {
			if finding.Blocks() {
				held = append(held, finding)
			} else {
				rest = append(rest, finding)
			}
		}
	}
	return texts(held), texts(rest)
}

func TestAGoodRowPasses(t *testing.T) {
	reports := CheckLists(context.Background(), listsWith(goodListRow, "", ""), listsWith("", "", ""), listWorld())
	if blocking, rest := said(reports); blocking != "" || rest != "" {
		t.Errorf("held up by %q, and said %q", blocking, rest)
	}
	if !Passes(reports) {
		t.Error("does not pass")
	}
	if rows := CheckedRows(reports); rows != 1 {
		t.Errorf("checked %d rows, want 1", rows)
	}
}

// What is wrong with a row that is new or changed: insufficient and
// conflicting entries hold it up, the pull request being the one time they are
// sure to be read.
func TestWhatHoldsARowUp(t *testing.T) {
	change := func(old, new string) string { return strings.Replace(goodListRow, old, new, 1) }
	for name, c := range map[string]struct{ row, want string }{
		"a tenth column is read":     {goodListRow, ""},
		"no name":                    {change("Josiah Carberry,", ","), "`name` column is empty"},
		"handle without @":           {change("@a-made-up", "a-made-up"), "written `@a-made-up-registrant`"},
		"ORCID as a link":            {change(",0000-0002-1825-0097,", ",https://orcid.org/0000-0002-1825-0097,"), "bare iD"},
		"stray space":                {change(",see ORCID page", ", see ORCID page"), "space"},
		"empty item":                 {change(`"R, Python"`, `"R, Python, "`), "empty item"},
		"no fields":                  {change(`"psychoceramics, cracked pots"`, ""), "`fields` column is empty"},
		"no languages":               {change(`"R, Python"`, ""), "`languages` column is empty"},
		"no contact":                 {change("see ORCID page", ""), "`contact` column says nothing"},
		"a profile as only contact":  {change("see ORCID page", "https://www.linkedin.com/in/made-up"), "only a profile"},
		"ECR date without a source":  {change("2026-11;https://orcid.org/0000-0002-1825-0097", "NA"), "where `ecr_until`"},
		"ECR source without a date":  {change(",expired,", ",NA,"), "`ecr_until` is `NA`"},
		"ECR date out of range":      {change(",expired,", ",2040-01,"), "more than eight years"},
		"ECR checked in the future":  {change("2026-11;", "2027-01;"), "in the future"},
		"ECR source that is no link": {change("2026-11;https://orcid.org/0000-0002-1825-0097", "2026-12;DN"), "neither"},
		"neither ECR column known":   {change(",expired,2026-11;https://orcid.org/0000-0002-1825-0097,", ",NA,NA,"), ""},
		"fediverse as a link":        {change("@carberry@fediscience.org", "https://fediscience.org/@carberry"), "`@user@instance`"},
		"registration not a number":  {change(",12\n", ",#12\n"), "`registration` column"},
		"a column too few":           {change(",12\n", "\n"), "has 9 fields"},
		"two email addresses":        {change("see ORCID page", "a@example.org b@example.org"), ""},
	} {
		blocking, _ := said(CheckLists(context.Background(), listsWith(c.row, "", ""), listsWith("", "", ""), listWorld()))
		switch {
		case c.want == "" && blocking != "":
			t.Errorf("%s: held up by %q", name, blocking)
		case c.want != "" && !strings.Contains(blocking, c.want):
			t.Errorf("%s: want %q among what holds it up, got %q", name, c.want, blocking)
		}
		if strings.Contains(blocking, "does not hold up") {
			t.Errorf("%s: says it holds nothing up while it does: %q", name, blocking)
		}
	}
}

func TestAContactIsNeverQuoted(t *testing.T) {
	row := strings.Replace(goodListRow, "see ORCID page", "made-up@localhost", 1)
	blocking, rest := said(CheckLists(context.Background(), listsWith(row, "", ""), listsWith("", "", ""), listWorld()))
	if blocking == "" || strings.Contains(blocking+rest, "made-up@localhost") {
		t.Errorf("want held up without quoting the contact, got %q and %q", blocking, rest)
	}
}

// A row nobody touched never fails somebody else's pull request, and a column
// added to the file changes no row.
func TestOnlyNewAndChangedRowsAreChecked(t *testing.T) {
	bad := "Made Up,made-up-old,x,,,,NA,NA,,\n"
	for name, c := range map[string]struct {
		head, base map[string]string
		rows       int
	}{
		"unchanged":      {listsWith(bad, "", ""), listsWith(bad, "", ""), 0},
		"removed":        {listsWith("", "", ""), listsWith(bad, "", ""), 0},
		"added":          {listsWith(bad+goodListRow, "", ""), listsWith(bad, "", ""), 1},
		"a line doubled": {listsWith(bad+bad, "", ""), listsWith(bad, "", ""), 1},
		"a column added": {listsWith(bad, "", ""), map[string]string{"codecheckers.csv": strings.Replace(codecheckersHeader, ",registration", "", 1) +
			"Made Up,made-up-old,x,,,,NA,NA,\n"}, 0},
		"no base": {listsWith(bad+goodListRow, "", ""), nil, 2},
	} {
		reports := CheckLists(context.Background(), c.head, c.base, listWorld())
		if rows := CheckedRows(reports); rows != c.rows {
			t.Errorf("%s: checked %d rows, want %d", name, rows, c.rows)
		}
	}
}

func TestEntriesThatContradictOneAnotherAreHeldUp(t *testing.T) {
	other := "Somebody Else,@made-up-other,0000-0002-1825-0097\n"
	for name, c := range map[string]struct{ head, want string }{
		"same person twice": {goodListRow + goodListRow, "line 3"},
		"same ORCID twice": {goodListRow + strings.Replace(goodListRow, "@a-made-up-registrant", "@made-up-other", 1),
			"line 3"},
	} {
		blocking, _ := said(CheckLists(context.Background(), listsWith(c.head, "", ""), nil, listWorld()))
		if !strings.Contains(blocking, c.want) {
			t.Errorf("%s: want %q, got %q", name, c.want, blocking)
		}
	}
	// Across lists the same person may be on several, but the rows agree.
	agreeing := "Josiah Carberry,@a-made-up-registrant,0000-0002-1825-0097,\n"
	blocking, _ := said(CheckLists(context.Background(), listsWith(goodListRow, "", agreeing), listsWith("", "", ""), listWorld()))
	if blocking != "" {
		t.Errorf("on two lists, agreeing: %q", blocking)
	}
	blocking, _ = said(CheckLists(context.Background(), listsWith(goodListRow, "", other), listsWith("", "", other), listWorld()))
	if !strings.Contains(blocking, "agile-codecheckers.csv") {
		t.Errorf("same ORCID, two handles across lists: %q", blocking)
	}
}

func TestTheOtherListsHaveRulesOfTheirOwn(t *testing.T) {
	institutional := "Josiah Carberry,@a-made-up-registrant,NA,Brown University,\n"
	agile := "Josiah Carberry,NA,0000-0002-1825-0097,\n"
	reports := CheckLists(context.Background(), listsWith("", institutional, agile), listsWith("", "", ""), listWorld())
	if blocking, _ := said(reports); blocking != "" {
		t.Errorf("unknown ORCID and handle are allowed there: %q", blocking)
	}
	noInstitution := "Josiah Carberry,@a-made-up-registrant,NA,,\n"
	blocking, _ := said(CheckLists(context.Background(), listsWith("", noInstitution, ""), listsWith("", "", ""), listWorld()))
	if !strings.Contains(blocking, "`institution` column is empty") {
		t.Errorf("no institution: %q", blocking)
	}
}

func TestAHeaderThatIsNotTheListsIsSaid(t *testing.T) {
	head := map[string]string{"codecheckers.csv": "name,handle,ORCID,email\nMade Up,@made-up-other,x,y\n"}
	reports := CheckLists(context.Background(), head, nil, listWorld())
	blocking, _ := said(reports)
	for _, want := range []string{"`email`", "`contact`"} {
		if !strings.Contains(blocking, want) {
			t.Errorf("want %s named, got %q", want, blocking)
		}
	}
	if CheckedRows(reports) != 0 {
		t.Error("rows read by a header that is not the list's")
	}
}

func TestAFileThatIsNotCSVIsSaid(t *testing.T) {
	head := map[string]string{"codecheckers.csv": codecheckersHeader + `Made Up, "quoted",x` + "\n"}
	if blocking, _ := said(CheckLists(context.Background(), head, nil, listWorld())); !strings.Contains(blocking, "CSV") {
		t.Errorf("got %q", blocking)
	}
}

func TestWhatCannotBeAskedIsNotAPass(t *testing.T) {
	world := listWorld()
	world.Login = func(context.Context, string) (string, error) { return "", errors.New("offline") }
	reports := CheckLists(context.Background(), listsWith(goodListRow, "", ""), listsWith("", "", ""), world)
	if Passes(reports) {
		t.Error("passed without asking GitHub")
	}
}

func TestAnAccountThatIsNotThereIsSaid(t *testing.T) {
	world := listWorld()
	world.Login = func(context.Context, string) (string, error) {
		return "", &check.StatusError{URL: "https://api.github.com/users/x", Status: 404}
	}
	blocking, _ := said(CheckLists(context.Background(), listsWith(goodListRow, "", ""), listsWith("", "", ""), world))
	if !strings.Contains(blocking, "no account") {
		t.Errorf("got %q", blocking)
	}
}

// A cell may hold a line break, and a blank line ends the backticks a value is
// quoted in: what followed would be markdown in a reply, a mention included.
func TestNoValueBreaksOutOfItsQuoting(t *testing.T) {
	row := strings.Replace(goodListRow, "@a-made-up-registrant", "\"x\n\n@made-up-other\"", 1)
	row = strings.Replace(row, "expired", "\"y\r\n\r\n@made-up-other\"", 1)
	head := listsWith(row, "", "")
	head["agile-codecheckers.csv"] = "name,handle,ORCID,fediverse,\"z\n\n@made-up-other\"\n"
	reports := CheckLists(context.Background(), head, listsWith("", "", ""), listWorld())
	var values []string
	for _, report := range reports {
		for _, finding := range report.Findings {
			values = append(values, finding.Text)
		}
		for _, checked := range report.Rows {
			values = append(values, checked.Handle)
			for _, finding := range checked.Findings {
				values = append(values, finding.Text)
			}
		}
	}
	for _, value := range values {
		if strings.ContainsAny(value, "\n\r") {
			t.Errorf("a line break got through: %q", value)
		}
	}
	blocking, _ := said(reports)
	if !strings.Contains(blocking, "line break") {
		t.Errorf("the line break is not said: %q", blocking)
	}
}

func TestMoreRowsThanCanBeCheckedAreNotAPass(t *testing.T) {
	var rows strings.Builder
	for i := range mostRows + 1 {
		fmt.Fprintf(&rows, "Made Up %d,@made-up-%d,NA,Nowhere,\n", i, i)
	}
	reports := CheckLists(context.Background(), listsWith("", rows.String(), ""), listsWith("", "", ""), listWorld())
	if Passes(reports) || CheckedRows(reports) != 0 {
		t.Errorf("%d rows were checked, passing = %v", CheckedRows(reports), Passes(reports))
	}
}

// `include check` of a list file reads its rows as registrations, which have
// no registration column.
func TestRowsOfAListAreReadWithoutItsRegistrationColumn(t *testing.T) {
	rows, err := Rows(codecheckersHeader + goodListRow)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %q, %v", rows, err)
	}
	if _, findings := Parse(Body(rows[0])); len(findings) != 0 {
		t.Errorf("findings = %q", texts(findings))
	}
}

// Whatever is done to a row makes it a changed one, cells the header has no
// name for and cells left out included.
func TestAnyEditOfARowIsAChange(t *testing.T) {
	row := "Made Up,@made-up-old,NA,Nowhere,\n"
	quoted := "Made Up,@made-up-old,NA,\"No where\",\n"
	for name, c := range map[string]struct{ head, base string }{
		"cells appended":  {"Made Up,@made-up-old,NA,Nowhere,,made-up-extra,more\n", row},
		"a cell left out": {"Made Up,@made-up-old,NA,Nowhere\n", row},
		"a line break":    {strings.Replace(quoted, "No where", "No\nwhere", 1), quoted},
	} {
		reports := CheckLists(context.Background(), listsWith("", c.head, ""), listsWith("", c.base, ""), listWorld())
		if CheckedRows(reports) != 1 || Passes(reports) {
			t.Errorf("%s: checked %d rows, passes = %v", name, CheckedRows(reports), Passes(reports))
		}
	}
}

func TestAColumnTheListHadCannotBeDropped(t *testing.T) {
	head := map[string]string{"codecheckers.csv": strings.Replace(codecheckersHeader, ",registration", "", 1)}
	base := map[string]string{"codecheckers.csv": codecheckersHeader + goodListRow}
	blocking, _ := said(CheckLists(context.Background(), head, base, listWorld()))
	if !strings.Contains(blocking, "`registration` is gone") {
		t.Errorf("got %q", blocking)
	}
}

// What a row of a list is only warned of is not said as to a registrant.
func TestAWarningOnARowSpeaksOfTheChange(t *testing.T) {
	row := strings.Replace(goodListRow, "see ORCID page", "a@example.org b@example.org", 1)
	_, rest := said(CheckLists(context.Background(), listsWith(row, "", ""), listsWith("", "", ""), listWorld()))
	if !strings.Contains(rest, "does not block the change") || strings.Contains(rest, "your registration") {
		t.Errorf("got %q", rest)
	}
}

// A pull request that only records where an old row came from is not asked to
// put the rest of it in order.
func TestFillingInTheRegistrationDoesNotReopenAnOldRow(t *testing.T) {
	old := strings.Replace(validRow, `"psychoceramics, cracked pots"`, "", 1)
	for name, c := range map[string]struct {
		number string
		passes bool
	}{"a number": {"12", true}, "not a number": {"twelve", false}} {
		reports := CheckLists(context.Background(), listsWith(old+","+c.number+"\n", "", ""),
			listsWith(old+",\n", "", ""), listWorld())
		if Passes(reports) != c.passes {
			blocking, _ := said(reports)
			t.Errorf("%s: passes = %v, %q", name, Passes(reports), blocking)
		}
	}
}

func TestAFileWrongAlreadyDoesNotFailAChangeElsewhere(t *testing.T) {
	head, base := listsWith(goodListRow, "", ""), listsWith("", "", "")
	head["agile-codecheckers.csv"], base["agile-codecheckers.csv"] = "name,oops\n", "name,oops\n"
	if reports := CheckLists(context.Background(), head, base, listWorld()); !Passes(reports) {
		blocking, _ := said(reports)
		t.Errorf("held up by %q", blocking)
	}
	if Passes(CheckLists(context.Background(), head, nil, listWorld())) {
		t.Error("a check of every row passes a file it cannot read")
	}
}

func TestEveryRowCanBeCheckedAtOnce(t *testing.T) {
	var rows strings.Builder
	for i := range mostRows + 1 {
		fmt.Fprintf(&rows, "Made Up %d,@made-up-%d,NA,Nowhere,\n", i, i)
	}
	reports := CheckLists(context.Background(), listsWith("", rows.String(), ""), nil, listWorld())
	if checked := CheckedRows(reports); checked != mostRows+1 {
		t.Errorf("checked %d rows", checked)
	}
}

func TestChangedRowsAreTrimmed(t *testing.T) {
	rows, err := ChangedRows("codecheckers.csv", codecheckersHeader+strings.Replace(goodListRow, ",expired,", ", expired ,", 1),
		codecheckersHeader)
	if err != nil || len(rows) != 1 || rows[0]["ecr_until"] != "expired" {
		t.Errorf("rows = %q, %v", rows, err)
	}
}

// A name keeps its capitals, and is not warned once it is known to be one.
func TestAKnownNameAmongTheFieldsIsNotWarned(t *testing.T) {
	if found := fieldsForm("Cylc, Autosubmit, Python, Julia, Go, Docker, hydrology"); len(found) != 0 {
		t.Errorf("warned: %q", texts(found))
	}
	if found := fieldsForm("Cylc, Statistics"); len(found) != 1 || strings.Contains(found[0].Text, "Cylc") {
		t.Errorf("findings = %q", texts(found))
	}
}
