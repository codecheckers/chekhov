package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/codecheckers/chekhov/internal/httpretry"
)

// A PullChange is what a pull request does to some files. Reading only: what
// is in them was chosen by whoever opened it.
type PullChange struct {
	Open bool
	// Author opened the pull request, and Branch is its branch when that is in
	// this repository, empty for one in a fork.
	Author, Branch string
	// Head and Base are the files by path, at the pull request's head and where
	// its branch left the base; one that is not there is left out.
	Head, Base map[string]string
}

// PullRequestFiles reads files as a pull request has them, and as they were.
func (c *Client) PullRequestFiles(ctx context.Context, repository string, number int,
	paths []string) (PullChange, error) {
	if err := c.mine(repository, "read a pull request"); err != nil {
		return PullChange{}, err
	}
	api := strings.TrimSuffix(c.BaseURL, "/") + "/repos/" + repository

	type end struct {
		SHA  string `json:"sha"`
		Ref  string `json:"ref"`
		Repo struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	}
	var pull struct {
		State string `json:"state"`
		User  struct {
			Login string `json:"login"`
		} `json:"user"`
		Head end `json:"head"`
		Base end `json:"base"`
	}
	if err := c.read(ctx, fmt.Sprintf("%s/pulls/%d", api, number), &pull); err != nil {
		return PullChange{}, err
	}
	change := PullChange{Open: pull.State == "open", Author: pull.User.Login,
		Head: map[string]string{}, Base: map[string]string{}}
	if strings.EqualFold(pull.Head.Repo.FullName, repository) {
		change.Branch = pull.Head.Ref
	}
	// Where the branch left the base, not where the base is now: a row merged
	// since is no change of this pull request.
	var compared struct {
		MergeBase struct {
			SHA string `json:"sha"`
		} `json:"merge_base_commit"`
	}
	// The second page: the first lists the changed files and their patches,
	// which for a large pull request is more than is read of a response.
	if err := c.read(ctx, api+"/compare/"+pull.Base.SHA+"..."+pull.Head.SHA+"?per_page=1&page=2", &compared); err != nil {
		return PullChange{}, err
	}
	for _, path := range paths {
		for _, at := range []struct {
			ref  string
			into map[string]string
		}{{pull.Head.SHA, change.Head}, {compared.MergeBase.SHA, change.Base}} {
			text, err := c.fileAt(ctx, api, path, at.ref)
			switch {
			case httpretry.IsStatus(err, http.StatusNotFound):
			case err != nil:
				return PullChange{}, err
			default:
				at.into[path] = text
			}
		}
	}
	return change, nil
}
