package bot

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/codecheckers/chekhov/internal/check"
	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/github"
	"github.com/codecheckers/chekhov/internal/suggest"
)

// Finding a codechecker: where the lists are, and who on them fits this check.
//
// See codecheckers/chekhov#24. The ranking itself is internal/suggest; what is
// here is the reading of the world it ranks on, and the refusals for what this
// deployment cannot reach.

// Issues is the part of the reply path that reads the register's issues: what
// a check is about when nobody said, and who is already busy. A Poster that
// cannot read them - the test recorder, or the command line preview - simply
// does not, and the reply says which exclusions it could not apply.
type Issues interface {
	Issue(ctx context.Context, repository string, issue int) (github.Issue, error)
	OpenIssues(ctx context.Context, repository string) ([]github.Issue, error)
}

// The reply path a deployment uses reads them, which a type assertion would
// otherwise only discover at runtime, as a missing exclusion.
var _ Issues = (*github.Client)(nil)

// codecheckerListPages is where the lists are, as a person opens them. Every
// reply naming a list goes through suggest.PageOf, so that they name the same
// thing.
func (s *Server) codecheckerListPages() []string {
	configured := s.Settings.CodecheckerLists()
	pages := make([]string, 0, len(configured))
	for _, url := range configured {
		pages = append(pages, suggest.PageOf(url))
	}
	return pages
}

// codecheckers says where the lists are, and how long each one is.
func (s *Server) codecheckers(services *check.Services) string {
	pages := s.codecheckerListPages()
	lists := make([]command.CodecheckerList, len(pages))
	for i, page := range pages {
		lists[i] = command.CodecheckerList{Page: page, Count: -1}
	}
	// The links are worth having offline; the count is the only part of the
	// answer that needs the network.
	if services.Enabled() {
		for i, table := range services.CSVs(s.Settings.CodecheckerLists()...) {
			if table.Err != nil {
				lists[i].Problem = table.Err.Error()
			} else {
				lists[i].Count = len(table.Rows)
			}
		}
	}
	return command.CodecheckerListsReply(lists)
}

// suggestCodecheckers proposes who could check this paper: the matches, people
// picked at random, or both, as the command asks.
func (s *Server) suggestCodecheckers(ctx context.Context, event mention, parsed command.Command,
	services *check.Services) string {
	if !services.Enabled() {
		return "Not online, so I cannot read the codechecker lists.\n"
	}

	codecheckers, unread := suggest.Load(services, s.Settings)
	if len(codecheckers) == 0 {
		return "No codechecker list could be read.\n"
	}

	text := command.BodyText(event.Body)
	hints := suggest.Hints(parsed.Args, text)
	// With nothing named and nothing pasted, the issue itself is the check.
	nothingNamed := onlyEmptyText(hints)
	if nothingNamed {
		hints = append(hints, s.issueAsHints(ctx, event)...)
	}

	vocabulary := suggest.VocabularyOf(codecheckers)
	evidence := suggest.Gather(services, vocabulary, hints)
	if len(evidence.Named) > 0 {
		return command.AlreadyNamedReply(evidence.NamedIn, namedOnTheLists(codecheckers, evidence.Named),
			listsUnread(unread))
	}
	// What could not be read is the answer when there is no other: saying
	// "nothing to go on" about a DOI that simply would not load sends the
	// editor looking for a better command rather than for the outage.
	nothing := evidence.Empty() && len(evidence.Unread) == 0
	// What was named was read, and says nothing anybody declares: asking for a
	// repository would send the editor round in a circle.
	saidNothing := nothing && slices.ContainsFunc(hints, func(hint suggest.Hint) bool { return hint.Kind != "text" })
	nothing = nothing && !saidNothing

	matching, random := true, 0
	switch parsed.Name {
	case command.CodecheckersMatch:
		if nothing {
			return command.NothingToMatchOn
		}
	case command.CodecheckersRandom:
		// The evidence is still gathered, for the authors a paper's DOI names.
		matching, random = false, suggest.Most
	default:
		random = suggest.AlsoRandom
	}

	if random > 0 && !nothingNamed {
		// The issue was not read as what to match on, but the paper it names
		// is the one being checked, and a random pick may be its author.
		for _, hint := range s.issueAsHints(ctx, event) {
			evidence.AddAuthorsNamedIn(services, hint)
		}
	}

	excluded, notChecked := s.exclusions(ctx, event)
	reply := command.Suggestions{
		Read:            append(evidence.Sources, s.listsRead(unread)...),
		Unread:          append(evidence.Unread, listsUnread(unread)...),
		NotChecked:      notChecked,
		Considered:      len(codecheckers),
		ListsRepository: s.Settings.ListsRepository(),
		Sorted:          random > 0,
	}
	var ranking suggest.Ranking
	if matching {
		ranking = suggest.Rank(codecheckers, evidence, excluded, thisCheck(event))
		reply.Matched, reply.Undistinguished = ranking.Matched, ranking.Undistinguished
		reply.NothingToMatchOn, reply.SaidNothing = nothing, saidNothing
		// What the suggestions share with the check is the useful half of what
		// was gathered: OpenAlex names thirty subjects for a paper, and the two
		// that somebody declares are what decided the answer. With nobody to
		// suggest, what was looked for is all there is to report.
		reply.Languages, reply.Fields = ranking.SharedLanguages, ranking.SharedFields
		if len(ranking.Suggested) == 0 {
			reply.Languages, reply.Fields = evidence.Languages, evidence.Fields
		}
	}
	people := slices.Concat(ranking.Suggested,
		suggest.Draw(codecheckers, evidence.Authors, excluded, ranking.Suggested, random))
	// Asked only now, about the few people shown: the figures sort them, and
	// decide nothing about who they are.
	pages, missing := s.addActivity(services, people)
	reply.Read, reply.Unread = append(reply.Read, pages...), append(reply.Unread, missing...)
	matches, picks := people[:len(ranking.Suggested)], people[len(ranking.Suggested):]
	if reply.Sorted {
		suggest.FewestChecksFirst(matches)
		suggest.FewestChecksFirst(picks)
	}
	reply.Candidates, reply.Random = shownAs(matches), shownAs(picks)
	for _, out := range ranking.LeftOut {
		reply.LeftOut = append(reply.LeftOut, command.LeftOut{Handle: out.Handle, Why: out.Why})
	}
	return command.SuggestionsReply(reply)
}

// namedOnTheLists is who a codecheck.yml names as the lists know them. They are
// found by ORCID; the name is whatever somebody wrote, and is not used.
func namedOnTheLists(codecheckers []suggest.Codechecker, people []check.Person) []command.NamedCodechecker {
	named := make([]command.NamedCodechecker, 0, len(people))
	for _, person := range people {
		found := command.NamedCodechecker{ORCID: check.ORCIDDigits(person.ORCID)}
		if at := slices.IndexFunc(codecheckers, func(listed suggest.Codechecker) bool {
			return found.ORCID != "" && listed.ORCID == found.ORCID
		}); at >= 0 {
			found.Handle = codecheckers[at].Handle
		}
		named = append(named, found)
	}
	return named
}

// addActivity fills in what the register says each of them has done, all asked
// at once, and returns the pages that had something to say and those that could
// not be read.
func (s *Server) addActivity(services *check.Services,
	people []suggest.Suggestion) (read []command.Source, unread []string) {
	pages := make([]string, len(people))
	for i, person := range people {
		pages[i] = s.Settings.PersonURL(person.ORCID)
	}
	for i, page := range services.Activities(pages...) {
		people[i].Activity = page.Activity
		if page.Err != nil {
			unread = append(unread, fmt.Sprintf("the register's page of `@%s`: %s", people[i].Handle, page.Err))
		} else if page.Activity != nil && page.Activity.Checks+page.Activity.Works > 0 {
			// Somebody not on the register has no page to send a reader to.
			read = append(read, command.Source{What: "the register's page of " + people[i].Name, URL: pages[i]})
		}
	}
	return read, unread
}

// shownAs is the suggestions as the reply shows them.
func shownAs(people []suggest.Suggestion) []command.Candidate {
	shown := make([]command.Candidate, 0, len(people))
	for _, person := range people {
		shown = append(shown, command.Candidate{
			Handle: person.Handle, Name: person.Name, Why: person.Why(),
			Registration: person.Registration, Activity: person.Activity,
		})
	}
	return shown
}

// thisCheck is what a tied shortlist is ordered by: an editor asking twice
// about one check gets the same order, and two checks that match the same
// fifty people do not both get the same five. On the command line there is no
// issue to be this check, so the comment stands in for one.
func thisCheck(event mention) string {
	if event.Issue > 0 {
		return fmt.Sprintf("%s#%d", event.Repository, event.Issue)
	}
	return event.Body
}

// onlyEmptyText reports that the editor named nothing at all.
func onlyEmptyText(hints []suggest.Hint) bool {
	for _, hint := range hints {
		if hint.Kind != "text" || strings.TrimSpace(hint.Value) != "" {
			return false
		}
	}
	return true
}

// issueAsHints reads the checks issue as the evidence: its title and its first
// comment are where the paper and its repository are named.
func (s *Server) issueAsHints(ctx context.Context, event mention) []suggest.Hint {
	if event.Issue <= 0 {
		return nil
	}
	issue, err := s.issue(ctx, event)
	if err != nil {
		s.Logger.Warn("the checks issue could not be read for a suggestion",
			"repository", event.Repository, "issue", event.Issue, "error", err)
		return nil
	}
	return []suggest.Hint{{Kind: "text", Value: issue.Title + "\n" + issue.Body,
		From: fmt.Sprintf("this check's issue, #%d", event.Issue), IsThisCheck: true}}
}

// exclusions is who may not be suggested, and what could not be asked.
//
// Each part fails softly and says so: an editor is better served by a list
// with a caveat than by a refusal, as long as the caveat is in the reply.
func (s *Server) exclusions(ctx context.Context, event mention) (suggest.Excluded, []string) {
	var excluded suggest.Excluded
	var notChecked []string

	switch {
	case event.Issue <= 0 || s.Checks == nil:
		notChecked = append(notChecked,
			"No check here, so authors and current assignees are not excluded.")
	default:
		reading, err := s.checks(event).Read(ctx, event.Repository, event.Issue)
		// A record somebody edited names nobody, exactly as it grants nobody a
		// role in checkRoles: whoever edited it could have deleted the author
		// line of the paper they wrote, and being suggested to check it is the
		// prize for doing so.
		if err != nil || reading.Tampered != nil {
			notChecked = append(notChecked,
				"Authors are not excluded: "+
					errors.Join(err, reading.Tampered).Error())
			break
		}
		holders := reading.Record.Holders()
		excluded.Authors = holders.Authors
		excluded.OnThisCheck = nonEmpty(holders.AssignedCodechecker, holders.HandlingEditor)
	}

	reader, ok := s.Replies.(Issues)
	if !ok {
		notChecked = append(notChecked,
			"Open issues not read here, so I do not know who is busy.")
		return excluded, notChecked
	}
	issues, err := reader.OpenIssues(ctx, s.Settings.TargetRepository())
	if err != nil {
		notChecked = append(notChecked,
			"Could not read the open issues, so I do not know who is busy: "+err.Error())
		return excluded, notChecked
	}
	excluded.OpenChecks = map[string]int{}
	for _, issue := range issues {
		if issue.Number == event.Issue {
			// Being assigned to the check somebody is being sought for is not
			// being busy elsewhere.
			continue
		}
		for _, assignee := range issue.Assignees {
			excluded.OpenChecks[command.Handle(assignee)]++
		}
	}
	return excluded, notChecked
}

// listsRead is every configured list but those that could not be read.
func (s *Server) listsRead(unread []string) []command.Source {
	var read []command.Source
	for _, list := range s.Settings.CodecheckerLists() {
		if !slices.Contains(unread, list) {
			read = append(read, command.Source{What: "a list of codecheckers", URL: suggest.PageOf(list)})
		}
	}
	return read
}

func listsUnread(lists []string) []string {
	unread := make([]string, 0, len(lists))
	for _, list := range lists {
		unread = append(unread, "the list at "+list)
	}
	return unread
}

func nonEmpty(handles ...string) []string {
	var kept []string
	for _, handle := range handles {
		if strings.TrimSpace(handle) != "" {
			kept = append(kept, handle)
		}
	}
	return kept
}
