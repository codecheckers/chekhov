package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/codecheckers/chekhov/internal/httpretry"
)

// The pull request that adds a certificate's row to the register (#21).
//
// The one place the bot writes anything but an issue of the register: a
// commit on a branch of its own, and a pull request from it. Fenced like
// team.go - here, and again in guard.go, which reads the bodies of these
// requests because they, not their paths, say which branch and which file -
// since a token that can write a file can write any file:
//
//   - the branch is register-YYYY-NNN, built from a certificate identifier
//     checked here, so it can never name the default branch;
//   - the commit changes the configured register file and nothing else, on
//     top of the default branch;
//   - a branch with a commit by anybody but the bot is somebody's work, and is
//     refused rather than replaced;
//   - nothing is merged, and nothing is deleted: an editor reviews and
//     merges, which is the point of a pull request.
//
// The commit is built with the git data API - a tree on the default branch's,
// a commit with the default branch as its parent - and the branch moved once,
// onto it. Resetting the branch to the default branch and committing on top
// would leave an open pull request for a moment with nothing in it, which
// GitHub answers by closing it.

// registerBranch is a branch the bot writes: register-YYYY-NNN. Repeated from
// the certificate identifier the rules check rather than imported, as
// handleShape is in team.go: the fence must not depend on another package
// agreeing with it.
var registerBranch = regexp.MustCompile(`^register-[0-9]{4}-[0-9]{3}$`)

// codecheckerBranch is the branch adding somebody to the codechecker list:
// codechecker-<login>, the login lowercased as GitHub compares it, and in
// handleShape's alphabet so that it can never name the default branch.
var codecheckerBranch = regexp.MustCompile(`^codechecker-[a-z0-9](?:[a-z0-9-]{0,38})$`)

// A RowFile is the one CSV a client proposes rows to: where it is, the column
// that tells one row from another and how to compare it, and the branch a
// proposal goes on. One per client - the register, or the lists - so that
// every fence keeps meaning one file on one kind of branch; the zero RowFile
// writes nothing.
type RowFile struct {
	path, key, prefix string
	branch            *regexp.Regexp
	normalise         func(string) string
}

// RegisterRows is the register file, keyed by certificate, on
// register-YYYY-NNN branches.
func RegisterRows(path string) RowFile {
	return RowFile{path: path, key: "Certificate", prefix: "register-", branch: registerBranch,
		normalise: strings.TrimSpace}
}

// ListRows is a codechecker list, keyed by handle - with or without its @, in
// any case, as GitHub compares logins - on codechecker-<login> branches.
func ListRows(path string) RowFile {
	return RowFile{path: path, key: "handle", prefix: "codechecker-", branch: codecheckerBranch,
		normalise: func(s string) string { return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "@")) }}
}

// writes reports whether there is a file at all.
func (f RowFile) writes() bool { return f.path != "" }

// branchFor is the branch a row goes on: the prefix and the row's key.
func (f RowFile) branchFor(row map[string]string) string { return f.prefix + f.normalise(row[f.key]) }

// sameKey compares two keys as the file means them.
func (f RowFile) sameKey(a, b string) bool { return f.normalise(a) == f.normalise(b) }

// A RowProposal is the row to add, and what to say about it.
type RowProposal struct {
	// Row is the value of each column by its name in the file's header. A
	// column the file has and Row does not is left empty, so the row is
	// written in the file's own shape, whatever that is. Its key - the
	// Certificate of a register row, the handle of a codechecker - names the
	// branch and is checked against the file.
	Row map[string]string
	// FillColumn, when set, makes this a proposal to fill one cell of a row
	// the file already has, rather than to add a row: the cell of that column
	// is set to Row's value for it, and only if it is empty. Row's key says
	// whose row.
	FillColumn string
	// Title and Body are the pull request's, and Message the commit's.
	Title, Body, Message string
}

// A RowPullRequest is what ProposeRow left behind.
type RowPullRequest struct {
	Number int `json:"number"`
	// Created is when the pull request was opened, as GitHub says: how long
	// it has waited, whatever reminded whom since.
	Created time.Time `json:"created_at"`
	Title   string    `json:"title"`
	Body    string    `json:"body"`
	// Updated says the pull request was there already and has been brought
	// up to date, rather than opened; Unchanged that it already proposed
	// exactly this, and nothing was written.
	Updated   bool `json:"-"`
	Unchanged bool `json:"-"`
	// Branch is the branch the row is on, or would have been on: named also
	// with ErrBranchNotOurs, so that the refusal says which.
	Branch string `json:"-"`
	// By is who opened a pull request somebody else opened, found by
	// OpenRowPullRequest; empty for the bot's own.
	By string `json:"-"`
	// Draft says it is a draft, which GitHub will not merge: the bot's own
	// while the registration it came from needs something (#49).
	Draft bool `json:"draft"`
}

// ErrRowExists is a key - a certificate, a handle - the default branch's file
// already has a row for.
var ErrRowExists = errors.New("the file already has a row for it")

// ErrNothingToFill is a cell the proposal would fill, and the file does not
// need it filled: the row has a value there, or the file has no such column.
var ErrNothingToFill = errors.New("the row has no empty cell to fill")

// ErrBranchNotOurs is a row's branch with commits by somebody other than the
// bot, which asking again would otherwise throw away.
var ErrBranchNotOurs = errors.New("the branch has commits by somebody else")

// ProposeRow opens a pull request adding one row to the file this client
// writes - the register, or the codechecker list - or brings the one it
// opened before up to date: the row is added to the default branch as it is
// now, so a file that moved on in between is the one the row is added to. A
// branch that already holds exactly that is left alone.
func (c *Client) ProposeRow(ctx context.Context, repository string, proposal RowProposal) (RowPullRequest, error) {
	if err := c.mine(repository, "propose a row"); err != nil {
		return RowPullRequest{}, err
	}
	file := c.Rows
	if !file.writes() || c.Account == "" {
		return RowPullRequest{}, refused("no file to add rows to or no account of the bot's own is configured, " +
			"so I write none: without the account a branch of mine cannot be told from somebody's work")
	}
	branch := file.branchFor(proposal.Row)
	if !file.branch.MatchString(branch) {
		return RowPullRequest{}, fmt.Errorf("%q cannot name a branch of mine", proposal.Row[file.key])
	}
	api := strings.TrimSuffix(c.BaseURL, "/") + "/repos/" + repository

	var about struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := c.read(ctx, api, &about); err != nil {
		return RowPullRequest{}, err
	}
	base, err := c.refSHA(ctx, api, about.DefaultBranch)
	if err != nil {
		return RowPullRequest{}, err
	}
	var baseCommit gitCommit
	if err := c.read(ctx, api+"/git/commits/"+base, &baseCommit); err != nil {
		return RowPullRequest{}, err
	}
	// The file as that commit has it, not as the branch has it by the time
	// the request arrives: one snapshot, whatever is merged meanwhile.
	text, err := c.fileAt(ctx, api, file.path, base)
	if err != nil {
		return RowPullRequest{}, err
	}
	var content string
	if proposal.FillColumn != "" {
		content, err = withCell(text, file, proposal.Row, proposal.FillColumn)
	} else {
		content, err = withRow(text, file, proposal.Row)
	}
	if err != nil {
		return RowPullRequest{}, err
	}

	current, err := c.refSHA(ctx, api, branch)
	exists := err == nil
	if err != nil && !httpretry.IsStatus(err, http.StatusNotFound) {
		return RowPullRequest{}, err
	}
	if exists {
		if err := c.onlyOurs(ctx, api, about.DefaultBranch, branch); err != nil {
			return RowPullRequest{Branch: branch}, err
		}
	}
	held := exists && c.holds(ctx, api, file.path, current, base, content)
	if !held {
		commit, err := c.commitRow(ctx, api, file.path, baseCommit.Tree.SHA, base, content, proposal.Message)
		if err != nil {
			return RowPullRequest{}, err
		}
		if err := c.moveBranch(ctx, api, branch, commit, exists); err != nil {
			return RowPullRequest{}, err
		}
	}
	pull, err := c.pullRequest(ctx, api, repository, about.DefaultBranch, branch, proposal)
	pull.Unchanged = held && pull.Unchanged
	pull.Branch = branch
	return pull, err
}

// gitCommit is as much of a commit as the writer needs.
type gitCommit struct {
	SHA  string `json:"sha"`
	Tree struct {
		SHA string `json:"sha"`
	} `json:"tree"`
	Parents []struct {
		SHA string `json:"sha"`
	} `json:"parents"`
}

// refSHA is the commit a branch points at.
func (c *Client) refSHA(ctx context.Context, api, branch string) (string, error) {
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := c.read(ctx, api+"/git/ref/heads/"+url.PathEscape(branch), &ref); err != nil {
		return "", err
	}
	return ref.Object.SHA, nil
}

// fileAt is a file as one commit has it.
func (c *Client) fileAt(ctx context.Context, api, path, ref string) (string, error) {
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := c.read(ctx, api+"/contents/"+escapePath(path)+"?ref="+url.QueryEscape(ref), &file); err != nil {
		return "", err
	}
	if file.Encoding != "base64" {
		return "", fmt.Errorf("%s came back as %q, not base64: too large to edit through the API",
			path, file.Encoding)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("%s could not be decoded: %w", path, err)
	}
	return string(raw), nil
}

// escapePath escapes each segment of a path in the repository, so that a
// register file in a directory is still the path GitHub and the guard see.
func escapePath(path string) string {
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

// withRow is the file with the row appended in the order of its own header,
// in its own line endings. The copy is the default branch's as it is now, so
// a row somebody added since the bot last read the file - a certificate
// registered, a codechecker listed - is caught here, by its key column.
func withRow(text string, file RowFile, row map[string]string) (string, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comment = '#'
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return "", fmt.Errorf("the file is not CSV I can read: %w", err)
	}
	if len(records) == 0 {
		return "", errors.New("the file is empty")
	}
	header := make([]string, len(records[0]))
	for i, column := range records[0] {
		header[i] = strings.TrimSpace(strings.TrimPrefix(column, "\ufeff"))
	}
	at, err := columnIn(header, file.key)
	if err != nil {
		return "", err
	}
	for _, record := range records[1:] {
		if at < len(record) && file.sameKey(record[at], row[file.key]) {
			return "", ErrRowExists
		}
	}

	values := make([]string, len(header))
	for i, column := range header {
		values[i] = row[column]
	}
	var line bytes.Buffer
	writer := csv.NewWriter(&line)
	writer.UseCRLF = strings.Contains(text, "\r\n")
	if err := writer.Write(values); err != nil {
		return "", err
	}
	writer.Flush()
	// A file that does not end in a newline - the testing register's does
	// not - would otherwise have the row glued to its last line.
	if text != "" && !strings.HasSuffix(text, "\n") {
		if writer.UseCRLF {
			text += "\r\n"
		} else {
			text += "\n"
		}
	}
	return text + line.String(), nil
}

// withCell is the file with one empty cell of an existing row filled in, and
// nothing else touched: the row is found by its key, and only its own line is
// written again, so that the diff is the one cell. The row is padded to the
// header's width, as a row written before the column existed is shorter.
func withCell(text string, file RowFile, row map[string]string, column string) (string, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comment = '#'
	reader.FieldsPerRecord = -1
	var header []string
	lines := lineOffsets(text)
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("the file is not CSV I can read: %w", err)
		}
		end := int(reader.InputOffset())
		if header == nil {
			header = make([]string, len(record))
			for i, name := range record {
				header[i] = strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
			}
			continue
		}
		key, err := columnIn(header, file.key)
		if err != nil {
			return "", err
		}
		if key >= len(record) || !file.sameKey(record[key], row[file.key]) {
			continue
		}
		cell, err := columnIn(header, column)
		if err != nil {
			return "", ErrNothingToFill
		}
		for len(record) < len(header) {
			record = append(record, "")
		}
		if strings.TrimSpace(record[cell]) != "" || row[column] == "" {
			return "", ErrNothingToFill
		}
		record[cell] = row[column]

		line, _ := reader.FieldPos(0)
		start := lines[line-1]
		var out bytes.Buffer
		writer := csv.NewWriter(&out)
		writer.UseCRLF = strings.Contains(text, "\r\n")
		if err := writer.Write(record); err != nil {
			return "", err
		}
		writer.Flush()
		written := out.String()
		if !strings.HasSuffix(text[start:end], "\n") {
			// The last line of a file without a final newline stays so.
			written = strings.TrimRight(written, "\r\n")
		}
		return text[:start] + written + text[end:], nil
	}
	if header == nil {
		return "", errors.New("the file is empty")
	}
	return "", fmt.Errorf("the file has no row for %s", row[file.key])
}

// lineOffsets are the byte offsets at which each line of the text starts.
func lineOffsets(text string) []int {
	starts := []int{0}
	for i, c := range text {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// holds reports whether the branch already is the row on the base: its one
// commit sits on base and its file is the content. Asking again with nothing
// changed then writes nothing, rather than a commit that changes nothing.
func (c *Client) holds(ctx context.Context, api, path, head, base, content string) bool {
	var commit gitCommit
	if err := c.read(ctx, api+"/git/commits/"+head, &commit); err != nil {
		return false
	}
	if len(commit.Parents) != 1 || commit.Parents[0].SHA != base {
		return false
	}
	text, err := c.fileAt(ctx, api, path, head)
	return err == nil && text == content
}

// commitRow makes the commit: a tree that is base's with the file replaced,
// and a commit of it whose parent is base. Neither moves a branch.
func (c *Client) commitRow(ctx context.Context, api, path, baseTree, base, content, message string) (string, error) {
	var tree struct {
		SHA string `json:"sha"`
	}
	err := c.write(ctx, http.MethodPost, api+"/git/trees", map[string]any{
		"base_tree": baseTree,
		"tree": []map[string]string{
			{"path": path, "mode": "100644", "type": "blob", "content": content},
		},
	}, &tree)
	if err != nil {
		return "", fmt.Errorf("could not write %s: %w", path, err)
	}
	var commit gitCommit
	err = c.write(ctx, http.MethodPost, api+"/git/commits", map[string]any{
		"message": message, "tree": tree.SHA, "parents": []string{base},
	}, &commit)
	if err != nil {
		return "", fmt.Errorf("could not commit %s: %w", path, err)
	}
	return commit.SHA, nil
}

// moveBranch points the branch at the commit, creating it when it is not
// there.
func (c *Client) moveBranch(ctx context.Context, api, branch, commit string, exists bool) error {
	if exists {
		return c.write(ctx, http.MethodPatch, api+"/git/refs/heads/"+url.PathEscape(branch),
			map[string]any{"sha": commit, "force": true}, nil)
	}
	err := c.write(ctx, http.MethodPost, api+"/git/refs",
		map[string]string{"ref": "refs/heads/" + branch, "sha": commit}, nil)
	// A create that was retried after it landed is answered "Reference
	// already exists"; the branch being where it should is what counts.
	return landed(err, func() bool {
		now, err := c.refSHA(ctx, api, branch)
		return err == nil && now == commit
	})
}

// landed forgives a write that failed when a look afterwards finds it done:
// the retry of a write whose first try arrived is answered as a conflict.
func landed(err error, done func() bool) error {
	if err != nil && done() {
		return nil
	}
	return err
}

// onlyOurs refuses a branch with a commit the bot did not make. Commits by
// the bot are its own earlier rows, which it may replace; anybody else's is
// an editor's fix it must not throw away.
func (c *Client) onlyOurs(ctx context.Context, api, defaultBranch, branch string) error {
	var compared struct {
		Commits []struct {
			Author *struct {
				Login string `json:"login"`
			} `json:"author"`
			Parents []struct{} `json:"parents"`
		} `json:"commits"`
	}
	path := api + "/compare/" + url.PathEscape(defaultBranch) + "..." + url.PathEscape(branch)
	if err := c.read(ctx, path, &compared); err != nil {
		return err
	}
	for _, commit := range compared.Commits {
		// A merge brings the default branch in - GitHub's "Update branch" -
		// and is nobody's change to the row; the row is rebuilt on the
		// default branch as it is now anyway.
		if len(commit.Parents) > 1 {
			continue
		}
		if commit.Author == nil || !strings.EqualFold(commit.Author.Login, c.Account) {
			return fmt.Errorf("%w: %s", ErrBranchNotOurs, branch)
		}
	}
	return nil
}

// openPull is the open pull request from a row's branch into the default
// branch, the zero one for none. By head and base both: a pull request from
// the branch into somewhere else is not the one adding the row.
func (c *Client) openPull(ctx context.Context, api, repository, defaultBranch, branch string) (RowPullRequest, error) {
	owner, _, _ := strings.Cut(repository, "/")
	var pulls []struct {
		RowPullRequest
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	err := c.read(ctx, api+"/pulls?state=open&head="+url.QueryEscape(owner+":"+branch)+
		"&base="+url.QueryEscape(defaultBranch), &pulls)
	if err != nil || len(pulls) == 0 {
		return RowPullRequest{}, err
	}
	pull := pulls[0].RowPullRequest
	// Somebody with write access can open a pull request from the bot's
	// branch too; theirs is never the bot's to change.
	if by := pulls[0].User.Login; by != "" && c.Account != "" && !strings.EqualFold(by, c.Account) {
		pull.By = by
	}
	return pull, nil
}

// OpenRowPullRequest is the pull request open to add the row with this key -
// a certificate, a handle - whoever opened it, the zero one when there is
// none: never opened, or closed without being merged. A read only, which is
// how `include` keeps from opening a second pull request beside an editor's,
// and how the sweep tells a row waiting for an editor from one nobody is
// going to merge (#49).
//
// The bot's own branch is asked first, by name. Then every other pull
// request open into the default branch is read for a line it adds to the
// file whose key column is this key: an editor who opened one by hand named
// the branch as they liked. The lists have few open pull requests, so this is
// a read per pull request rather than a search, and it reads what the pull
// request changes rather than what its title says.
func (c *Client) OpenRowPullRequest(ctx context.Context, repository, key string) (RowPullRequest, error) {
	if err := c.mine(repository, "read the pull requests"); err != nil {
		return RowPullRequest{}, err
	}
	file := c.Rows
	if !file.writes() {
		return RowPullRequest{}, errors.New("this client adds rows to no file")
	}
	api := strings.TrimSuffix(c.BaseURL, "/") + "/repos/" + repository
	var about struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := c.read(ctx, api, &about); err != nil {
		return RowPullRequest{}, err
	}
	branch := file.branchFor(map[string]string{file.key: key})
	pull, err := c.openPull(ctx, api, repository, about.DefaultBranch, branch)
	if err != nil || pull.Number != 0 {
		pull.Branch = branch
		return pull, err
	}

	text, err := c.fileAt(ctx, api, file.path, about.DefaultBranch)
	if err != nil {
		return RowPullRequest{}, err
	}
	at, err := keyColumn(text, file.key)
	if err != nil {
		return RowPullRequest{}, err
	}
	type openPull struct {
		RowPullRequest
		Head struct {
			Ref string `json:"ref"`
		} `json:"head"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	var open []openPull
	err = paged(ctx, c, "reading the open pull requests of "+repository,
		api+"/pulls?state=open&per_page=100&base="+url.QueryEscape(about.DefaultBranch), 100,
		func(batch []openPull) { open = append(open, batch...) })
	if err != nil {
		return RowPullRequest{}, err
	}
	for _, candidate := range open {
		var files []struct {
			Filename string `json:"filename"`
			Patch    string `json:"patch"`
		}
		// One that cannot be read - closed since the listing, say - is not
		// the one, and must not hide the one that is.
		if err := c.read(ctx, fmt.Sprintf("%s/pulls/%d/files?per_page=100", api, candidate.Number), &files); err != nil {
			continue
		}
		for _, changed := range files {
			if changed.Filename == file.path && file.adds(changed.Patch, at, key) {
				found := candidate.RowPullRequest
				found.Branch, found.By = candidate.Head.Ref, candidate.User.Login
				if strings.EqualFold(found.By, c.Account) {
					// The bot's own, on a branch named some other way.
					found.By = ""
				}
				return found, nil
			}
		}
	}
	return RowPullRequest{}, nil
}

// OwnRowPullRequest is the pull request open from the bot's own branch for
// the row with this key, the zero one for none: two reads, where
// OpenRowPullRequest goes on to read every open pull request for one opened
// by hand. What the sweep and a check look at each time, to keep the bot's
// own in step with its registration (#49).
func (c *Client) OwnRowPullRequest(ctx context.Context, repository, key string) (RowPullRequest, error) {
	if err := c.mine(repository, "read the pull requests"); err != nil {
		return RowPullRequest{}, err
	}
	file := c.Rows
	if !file.writes() {
		return RowPullRequest{}, errors.New("this client adds rows to no file")
	}
	api := strings.TrimSuffix(c.BaseURL, "/") + "/repos/" + repository
	var about struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := c.read(ctx, api, &about); err != nil {
		return RowPullRequest{}, err
	}
	branch := file.branchFor(map[string]string{file.key: key})
	pull, err := c.openPull(ctx, api, repository, about.DefaultBranch, branch)
	pull.Branch = branch
	return pull, err
}

// keyColumn is where the key is in the file's header.
func keyColumn(text, key string) (int, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comment = '#'
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return 0, fmt.Errorf("the file has no header I can read: %w", err)
	}
	return columnIn(header, key)
}

// columnIn is where a column is in a header, a byte-order mark and spaces
// aside.
func columnIn(header []string, key string) (int, error) {
	for i, column := range header {
		if strings.TrimSpace(strings.TrimPrefix(column, "\ufeff")) == key {
			return i, nil
		}
	}
	return 0, fmt.Errorf("the file has no %s column", key)
}

// adds reports whether a diff adds a line whose key column, at, is this key.
// A line that is not CSV is nobody's row.
func (f RowFile) adds(patch string, at int, key string) bool {
	for _, line := range strings.Split(patch, "\n") {
		added, ok := strings.CutPrefix(line, "+")
		if !ok || strings.HasPrefix(line, "+++") {
			continue
		}
		reader := csv.NewReader(strings.NewReader(added))
		reader.FieldsPerRecord = -1
		fields, err := reader.Read()
		if err == nil && at < len(fields) && f.sameKey(fields[at], key) {
			return true
		}
	}
	return false
}

// pullRequest opens the pull request, or updates the one that is open.
func (c *Client) pullRequest(ctx context.Context, api, repository, defaultBranch, branch string,
	proposal RowProposal) (RowPullRequest, error) {
	open := func() (RowPullRequest, error) { return c.openPull(ctx, api, repository, defaultBranch, branch) }

	existing, err := open()
	if err != nil {
		return RowPullRequest{}, err
	}
	if existing.Number != 0 {
		existing.Updated = true
		if existing.Title == proposal.Title && existing.Body == proposal.Body {
			existing.Unchanged = true
			return existing, nil
		}
		return existing, c.write(ctx, http.MethodPatch, fmt.Sprintf("%s/pulls/%d", api, existing.Number),
			map[string]string{"title": proposal.Title, "body": proposal.Body}, nil)
	}

	var created RowPullRequest
	err = c.write(ctx, http.MethodPost, api+"/pulls", map[string]string{
		"title": proposal.Title, "head": branch, "base": defaultBranch, "body": proposal.Body,
	}, &created)
	err = landed(err, func() bool {
		// Opened by the first try of a retried request: "A pull request
		// already exists".
		created, _ = open()
		return created.Number != 0
	})
	if err != nil {
		return RowPullRequest{}, fmt.Errorf("could not open the pull request: %w", err)
	}
	return created, nil
}

// RequestReview asks people to review a pull request adding a row, so that a
// person confirms the row before it is merged (#49): an ORCID and a contact
// address are somebody's identity. Only on a client that adds rows, only the
// reviewers field, and never a merge - see registerWrite.
func (c *Client) RequestReview(ctx context.Context, repository string, number int, reviewers []string) error {
	if err := c.mine(repository, "request a review"); err != nil {
		return err
	}
	if !c.Rows.writes() {
		return refused("this client adds rows to no file, so it requests no reviews")
	}
	for _, reviewer := range reviewers {
		if !IsHandle(reviewer) {
			return fmt.Errorf("%q is not a GitHub handle", reviewer)
		}
	}
	api := strings.TrimSuffix(c.BaseURL, "/") + "/repos/" + repository
	return c.write(ctx, http.MethodPost, fmt.Sprintf("%s/pulls/%d/requested_reviewers", api, number),
		map[string][]string{"reviewers": reviewers}, nil)
}

// Reviewed reports whether a pull request has a reviewer: one requested, or a
// review given. A read only, so that a review request that failed is asked
// again, and one that was given is not asked for twice (#49).
func (c *Client) Reviewed(ctx context.Context, repository string, number int) (bool, error) {
	if err := c.mine(repository, "read the reviews"); err != nil {
		return false, err
	}
	api := fmt.Sprintf("%s/repos/%s/pulls/%d", strings.TrimSuffix(c.BaseURL, "/"), repository, number)
	var requested struct {
		Users []struct{} `json:"users"`
		Teams []struct{} `json:"teams"`
	}
	if err := c.read(ctx, api+"/requested_reviewers", &requested); err != nil {
		return false, err
	}
	if len(requested.Users)+len(requested.Teams) > 0 {
		return true, nil
	}
	var reviews []struct{}
	if err := c.read(ctx, api+"/reviews?per_page=1", &reviews); err != nil {
		return false, err
	}
	return len(reviews) > 0, nil
}

// The two GraphQL mutations SetRowPullRequestDraft sends, written out once:
// the guard lets a POST to /graphql through only when its query is one of
// these word for word, so that the one endpoint that could change anything
// changes nothing else.
const (
	toDraft = `mutation($id: ID!) { convertPullRequestToDraft(input: {pullRequestId: $id}) { pullRequest { isDraft } } }`
	toReady = `mutation($id: ID!) { markPullRequestReadyForReview(input: {pullRequestId: $id}) { pullRequest { isDraft } } }`
)

// SetRowPullRequestDraft turns the bot's own pull request adding a row into
// a draft, which GitHub will not merge, while the registration it came from
// needs something - or back into one ready for review once it does not
// (#49). Only an open pull request the bot opened, from a branch of its own
// kind in the same repository: an editor's, or one opened by hand from the
// bot's branch, is never touched. REST cannot do this, so it is GraphQL's two
// mutations and nothing else GraphQL could do - see graphQLWrite.
func (c *Client) SetRowPullRequestDraft(ctx context.Context, repository string, number int, draft bool) error {
	if err := c.mine(repository, "change a pull request"); err != nil {
		return err
	}
	file := c.Rows
	if !file.writes() || c.Account == "" {
		return refused("this client adds rows to no file, or has no account of its own, so it changes no pull request")
	}
	var pull struct {
		NodeID string `json:"node_id"`
		State  string `json:"state"`
		Draft  bool   `json:"draft"`
		User   struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref  string `json:"ref"`
			Repo struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
	}
	api := strings.TrimSuffix(c.BaseURL, "/") + "/repos/" + repository
	if err := c.read(ctx, fmt.Sprintf("%s/pulls/%d", api, number), &pull); err != nil {
		return err
	}
	if pull.State != "open" || pull.NodeID == "" || !strings.EqualFold(pull.User.Login, c.Account) ||
		!file.branch.MatchString(pull.Head.Ref) || !strings.EqualFold(pull.Head.Repo.FullName, repository) {
		return refused("#%d is not an open pull request of mine adding a row, so I leave it as it is", number)
	}
	if pull.Draft == draft {
		return nil
	}
	mutation := toReady
	if draft {
		mutation = toDraft
	}
	var answer struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	err := c.write(ctx, http.MethodPost, strings.TrimSuffix(c.BaseURL, "/")+"/graphql",
		map[string]any{"query": mutation, "variables": map[string]string{"id": pull.NodeID}}, &answer)
	if err != nil {
		return err
	}
	if len(answer.Errors) > 0 {
		return fmt.Errorf("GitHub did not change #%d: %s", number, answer.Errors[0].Message)
	}
	return nil
}
