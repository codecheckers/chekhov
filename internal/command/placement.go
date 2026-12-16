package command

import "fmt"

// Where the repository of a check may be when it is registered, as `repository
// set` and `finish` say it (#76). What decides is check.Place and CC-REG-009;
// these say what to do about it.

// copyFirst is what is needed before the row can name the repository.
func copyFirst() string {
	return fmt.Sprintf("the register should name a copy in `codecheckers/`, in `cdchck/` on GitLab or in an "+
		"organisation of the venue: make one, and record it with `%s repository set github::codecheckers/<name>`", Bot)
}

// AuthorsRepository follows the record of a repository outside every
// organisation: no fault while the check is under way.
func AuthorsRepository(repository string) string {
	return fmt.Sprintf("\nℹ %s looks like the author's repository, which is fine while the check is "+
		"under way. By the time it is registered, %s.\n", Code(repository), copyFirst())
}

// VenuesRepository follows the record of a repository in an organisation of
// venues the check may or may not be for.
func VenuesRepository(repository string, venues []string) string {
	return fmt.Sprintf("\nℹ %s is in an organisation of %s, and right for a check of that venue. "+
		"For any other, %s.\n", Code(repository), CodeList(venues), copyFirst())
}

// PlacementUnknown says that nobody could tell, which stops nothing.
func PlacementUnknown(repository string, err error) string {
	return fmt.Sprintf("\n… I could not check whether the register may name %s: %s\n", Code(repository), err)
}

// CopyNeeded follows the rule's finding about the row's repository, with what
// to do about it.
func CopyNeeded() string { return fmt.Sprintf("\nℹ About the repository: %s.\n", copyFirst()) }

// RepositoryOutside is the finding of `finish`, as RegisterFindings lists it,
// for a proposed row the rule could not judge.
//
// symbol is that of the rule's severity, which the rule file decides.
func RepositoryOutside(symbol, rule, repository string) string {
	return fmt.Sprintf("%s %s: the row would name %s, but %s.", symbol, rule, Code(repository), copyFirst())
}
