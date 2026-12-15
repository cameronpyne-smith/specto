package ticket

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	ownerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

type Repo struct {
	Owner string
	Name  string
}

func ParseRepo(s string) (Repo, error) {
	owner, name, found := strings.Cut(s, "/")
	if !found || !ownerPattern.MatchString(owner) || !namePattern.MatchString(name) || name == "." || name == ".." {
		return Repo{}, fmt.Errorf("%q is not a repository in the form owner/repo", s)
	}
	return Repo{Owner: owner, Name: name}, nil
}

func (r Repo) IsZero() bool {
	return r == Repo{}
}

func (r Repo) String() string {
	return r.Owner + "/" + r.Name
}

type Ref struct {
	Repo   Repo
	Number int
}

func (r Ref) String() string {
	if r.Repo.Owner == "" {
		return r.Repo.Name + "#" + strconv.Itoa(r.Number)
	}
	return r.Repo.String() + "#" + strconv.Itoa(r.Number)
}

func Parse(arg string) (Ref, error) {
	arg = strings.TrimSpace(arg)
	ref, err := parse(arg)
	if err != nil {
		return Ref{}, fmt.Errorf("cannot read %q as a ticket: %w", arg, err)
	}
	return ref, nil
}

func parse(arg string) (Ref, error) {
	if arg == "" {
		return Ref{}, fmt.Errorf("want 123, repo#123, owner/repo#123 or a GitHub URL")
	}
	if isURL(arg) {
		return parseURL(arg)
	}
	repoPart, numberPart, found := strings.Cut(arg, "#")
	if !found {
		repoPart, numberPart = "", arg
	}
	var ref Ref
	switch {
	case repoPart == "":
	case strings.Contains(repoPart, "/"):
		repo, err := ParseRepo(repoPart)
		if err != nil {
			return Ref{}, err
		}
		ref.Repo = repo
	case !namePattern.MatchString(repoPart) || repoPart == "." || repoPart == "..":
		return Ref{}, fmt.Errorf("%q is not a repository name", repoPart)
	default:
		ref.Repo = Repo{Name: repoPart}
	}
	number, err := parseNumber(numberPart)
	if err != nil {
		return Ref{}, err
	}
	ref.Number = number
	return ref, nil
}

func isURL(arg string) bool {
	lower := strings.ToLower(arg)
	return strings.Contains(arg, "://") ||
		strings.HasPrefix(lower, "github.com/") ||
		strings.HasPrefix(lower, "www.github.com/")
}

func parseURL(arg string) (Ref, error) {
	if !strings.Contains(arg, "://") {
		arg = "https://" + arg
	}
	u, err := url.Parse(arg)
	if err != nil {
		return Ref{}, fmt.Errorf("not a valid URL")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return Ref{}, fmt.Errorf("not an http or https URL")
	}
	host := strings.ToLower(u.Hostname())
	if host != "github.com" && host != "www.github.com" {
		return Ref{}, fmt.Errorf("not a github.com URL")
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segments) < 4 || (segments[2] != "issues" && segments[2] != "pull") {
		return Ref{}, fmt.Errorf("not an issue or pull request URL")
	}
	repo, err := ParseRepo(segments[0] + "/" + segments[1])
	if err != nil {
		return Ref{}, err
	}
	number, err := parseNumber(segments[3])
	if err != nil {
		return Ref{}, err
	}
	return Ref{Repo: repo, Number: number}, nil
}

func parseNumber(s string) (int, error) {
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%q is not a ticket number", s)
		}
	}
	number, err := strconv.ParseInt(s, 10, 32)
	if err != nil || number < 1 {
		return 0, fmt.Errorf("%q is not a ticket number", s)
	}
	return int(number), nil
}

const Global = "*"

func Key(repo Repo) string {
	return strings.ToLower(repo.String())
}

func Resolve(ref Ref, tickets map[string]Repo, folder func() (Repo, error)) (Ref, error) {
	if ref.Repo.Owner != "" {
		return ref, nil
	}
	folderRepo, folderErr := folder()
	if ref.Repo.Name != "" {
		owner := folderRepo.Owner
		if repo, ok := tickets[Global]; ok {
			owner = repo.Owner
		} else if folderErr != nil {
			return Ref{}, fmt.Errorf("no owner for %s: set %q in the config file, or run this inside a clone: %w", ref, Global, folderErr)
		}
		return Ref{Repo: Repo{Owner: owner, Name: ref.Repo.Name}, Number: ref.Number}, nil
	}
	if folderErr == nil {
		if repo, ok := tickets[Key(folderRepo)]; ok {
			return Ref{Repo: repo, Number: ref.Number}, nil
		}
	}
	if repo, ok := tickets[Global]; ok {
		return Ref{Repo: repo, Number: ref.Number}, nil
	}
	if folderErr != nil {
		return Ref{}, fmt.Errorf("no repository for #%d: %w", ref.Number, folderErr)
	}
	return Ref{Repo: folderRepo, Number: ref.Number}, nil
}
