package bot

import (
	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
)

// Where the repository of a check is, said before CC-REG-009 can say it: the
// rule judges a row, and there is none while the check is under way (#76).

// placed is whether a repository is outside every organisation the register
// may name, or else a note where the venue is not known or nobody could tell.
func placed(spec check.RepositorySpec, venue string, services *check.Services) (note string, outside bool) {
	placement, err := services.Place(spec, venue)
	switch {
	case err != nil:
		return command.PlacementUnknown(spec.String(), err), false
	case placement.Allowed:
		return "", false
	case len(placement.Venues) > 0:
		return command.VenuesRepository(spec.String(), placement.Venues), false
	}
	return "", true
}

// recordedWhere is what `repository set` adds about the repository it has
// recorded, empty for one the register may name. The venue is the record's:
// reading it off the labels would download the register's files for a remark.
func recordedWhere(repository, venue string, services *check.Services) string {
	spec, err := check.ParseRepositorySpec(repository)
	if err != nil {
		return ""
	}
	note, outside := placed(spec, venue, services)
	if outside {
		return command.AuthorsRepository(repository)
	}
	return note
}
