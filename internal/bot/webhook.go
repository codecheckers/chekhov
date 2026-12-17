// Package bot is the listener: it receives GitHub's events, decides whether
// they are genuine and meant for it, and hands the comment to the command
// parser.
package bot

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/codecheckers/chekhov/internal/command"
	"github.com/codecheckers/chekhov/internal/people"
)

// event is the part of GitHub's issues, issue_comment and pull_request payloads
// the bot reads. The first two carry a repository, an issue and an actor; only
// the comment body differs, and an opened issue is treated as a comment made of
// its own body.
type event struct {
	Action string `json:"action"`
	// Number is the pull request's, on a pull_request event.
	Number     int `json:"number"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Issue struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		Body   string `json:"body"`
		User   struct {
			Login string `json:"login"`
		} `json:"user"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		Assignees []struct {
			Login string `json:"login"`
		} `json:"assignees"`
		// PullRequest is present when the "issue" is a pull request:
		// issue_comment is delivered for those too.
		PullRequest *struct{} `json:"pull_request"`
	} `json:"issue"`
	Comment struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	} `json:"comment"`
}

// mention is what the bot acts on: one comment, on one issue, by one person.
type mention struct {
	Repository string
	Issue      int
	Author     string
	// Body is the command's own lines: its line and those under it, up to the
	// next command (command.Split).
	Body string
	// CommentBody is the whole comment the command is in, for what is about
	// the comment rather than the command: a share link anywhere in it is a
	// reason to delete all of it. Empty when the command is not from a comment.
	CommentBody string
	// linkDealt is what became of a share link in the comment, once that was
	// dealt with for all of its commands; nil when it has not been.
	linkDealt *command.ShareLink
	// Comment is the comment the command is in, 0 for an issue's description.
	Comment int64
	// IssueAuthor, IssueBody and Labels are the issue's own, as GitHub sent
	// them with the event: a registration on the lists is read from them,
	// whoever wrote the comment that asked (#49).
	IssueAuthor string
	IssueBody   string
	Labels      []string
	// Assignees and PullRequest are as the event said them, for the gate:
	// who may task the bot here (gate.go).
	Assignees   []string
	PullRequest bool
	// PullChanged says the delivery is a pull request opened or pushed to,
	// with no comment in it: see listpull.go.
	PullChanged bool
	// confirming says the command is `ecr confirm`, which replaces a
	// confirmation that cannot be read rather than stopping at it.
	confirming bool

	// read is the issue this mention is on, read once for the whole command,
	// with whatever the command has since done to its labels applied.
	// Three parts of one command want it - which team an assignment leads to,
	// what the check is about, and whether the labels still describe it - and
	// nothing the bot does changes a label or a title, so one read serves all
	// three. Set up by answer and shared by every copy of the mention made
	// after that; nil means "read it yourself", which is what a caller
	// outside the dispatch gets. See Server.issue.
	read *issueMemo
	// comments is the issue's comments, listed once for the whole command in
	// the same way: the record of the check, the label note, the note already
	// said and the follow-ups `status` reports all come out of them. Set up by
	// answer; nil means "list them yourself". See people.Listing and
	// codecheckers/chekhov#54.
	comments *people.Listing
}

// check names the issue, the one way it is written everywhere: in a signed
// record, in a problem the sweep reports, and in a log line.
func (m mention) check() string { return people.CheckOf(m.Repository, m.Issue) }

// parseEvent reads a delivery, and says whether it is one the bot acts on.
//
// An issue being opened, a comment being created, and a pull request being
// opened or pushed to are: an edited comment would make the bot answer the
// same instruction twice, and every other event is somebody else's business.
func parseEvent(eventType string, payload []byte) (mention, bool, error) {
	var parsed event
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return mention{}, false, fmt.Errorf("could not read the %s payload: %w", eventType, err)
	}

	labels := make([]string, 0, len(parsed.Issue.Labels))
	for _, label := range parsed.Issue.Labels {
		labels = append(labels, label.Name)
	}
	assignees := make([]string, 0, len(parsed.Issue.Assignees))
	for _, assignee := range parsed.Issue.Assignees {
		assignees = append(assignees, assignee.Login)
	}
	switch {
	case eventType == "pull_request" && (parsed.Action == "opened" || parsed.Action == "synchronize" ||
		parsed.Action == "reopened"):
		return mention{Repository: parsed.Repository.FullName, Issue: parsed.Number, PullChanged: true}, true, nil
	case eventType == "issues" && parsed.Action == "opened":
		return mention{
			Repository:  parsed.Repository.FullName,
			Issue:       parsed.Issue.Number,
			Author:      parsed.Issue.User.Login,
			Body:        parsed.Issue.Body,
			IssueAuthor: parsed.Issue.User.Login,
			IssueBody:   parsed.Issue.Body,
			Labels:      labels,
			Assignees:   assignees,
		}, true, nil
	case eventType == "issue_comment" && parsed.Action == "created":
		return mention{
			Repository:  parsed.Repository.FullName,
			Issue:       parsed.Issue.Number,
			Author:      parsed.Comment.User.Login,
			Body:        parsed.Comment.Body,
			Comment:     parsed.Comment.ID,
			IssueAuthor: parsed.Issue.User.Login,
			IssueBody:   parsed.Issue.Body,
			Labels:      labels,
			Assignees:   assignees,
			PullRequest: parsed.Issue.PullRequest != nil,
		}, true, nil
	default:
		return mention{}, false, nil
	}
}

// verifySignature checks GitHub's HMAC over the raw body.
//
// It runs before the body is parsed: an unsigned delivery is not data the bot
// has any business reading.
func verifySignature(secret string, signature string, body []byte) error {
	if secret == "" {
		return fmt.Errorf("no webhook secret is configured, so no delivery can be trusted")
	}
	if !strings.HasPrefix(signature, "sha256=") {
		return fmt.Errorf("the delivery carries no sha256 signature")
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := mac.Sum(nil)

	given, err := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
	if err != nil {
		return fmt.Errorf("the signature is not hexadecimal")
	}
	if !hmac.Equal(expected, given) {
		return fmt.Errorf("the signature does not match the body")
	}
	return nil
}

// Sign produces the header GitHub would send for a body, used by the tests and
// by anyone replaying a delivery by hand.
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
