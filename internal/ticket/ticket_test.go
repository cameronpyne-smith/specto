package ticket

import (
	"errors"
	"strings"
	"testing"
)

func TestParseRepo(t *testing.T) {
	valid := map[string]Repo{
		"cam/specto":           {Owner: "cam", Name: "specto"},
		"Work-Org/Platform.Ui": {Owner: "Work-Org", Name: "Platform.Ui"},
		"a/b_c-d.e":            {Owner: "a", Name: "b_c-d.e"},
	}
	for in, want := range valid {
		got, err := ParseRepo(in)
		if err != nil {
			t.Errorf("ParseRepo(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParseRepo(%q) = %+v, want %+v", in, got, want)
		}
		if got.String() != in {
			t.Errorf("String() = %q, want %q", got.String(), in)
		}
	}

	invalid := []string{
		"", "specto", "cam/", "/specto", "a/b/c", "cam/spec to", "-cam/specto",
		"ca_m/specto", "cam/.", "cam/..", "cam/specto#1", " cam/specto",
	}
	for _, in := range invalid {
		if _, err := ParseRepo(in); err == nil {
			t.Errorf("ParseRepo(%q): expected an error", in)
		}
	}
}

func TestParse(t *testing.T) {
	specto := Repo{Owner: "cam", Name: "specto"}
	valid := map[string]Ref{
		"123":           {Number: 123},
		"#123":          {Number: 123},
		"  7 ":          {Number: 7},
		"cam/specto#42": {Repo: specto, Number: 42},
		"https://github.com/cam/specto/issues/42":                         {Repo: specto, Number: 42},
		"https://github.com/cam/specto/pull/42":                           {Repo: specto, Number: 42},
		"http://www.github.com/cam/specto/issues/42":                      {Repo: specto, Number: 42},
		"github.com/cam/specto/issues/42":                                 {Repo: specto, Number: 42},
		"https://GitHub.com/cam/specto/issues/42":                         {Repo: specto, Number: 42},
		"https://github.com/cam/specto/pull/42/files":                     {Repo: specto, Number: 42},
		"https://github.com/cam/specto/issues/42#issuecomment-1234567":    {Repo: specto, Number: 42},
		"https://github.com/cam/specto/issues/42?notification_referrer=x": {Repo: specto, Number: 42},
		"https://github.com/cam/specto/issues/42/":                        {Repo: specto, Number: 42},
	}
	for in, want := range valid {
		got, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("Parse(%q) = %+v, want %+v", in, got, want)
		}
	}

	invalid := []string{
		"", "   ", "0", "#0", "-5", "+5", "12a", "#", "abc",
		"99999999999999999999",
		"cam/specto", "cam/specto#", "cam/specto#x", "..#12", "a b#12", "a/b/c#12",
		"https://gitlab.com/cam/specto/issues/42",
		"https://github.com/cam/specto",
		"https://github.com/cam/specto/discussions/42",
		"https://github.com/cam/specto/issues/abc",
		"https://github.com/cam/specto/issues",
		"ftp://github.com/cam/specto/issues/42",
	}
	for _, in := range invalid {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %+v, expected an error", in, got)
		}
	}
}

func TestRefString(t *testing.T) {
	ref := Ref{Repo: Repo{Owner: "cam", Name: "specto"}, Number: 9}
	if got := ref.String(); got != "cam/specto#9" {
		t.Errorf("String() = %q", got)
	}
	if got := (Ref{Number: 9}).String(); got != "#9" {
		t.Errorf("String() = %q", got)
	}
}

func TestResolve(t *testing.T) {
	app := Repo{Owner: "cam", Name: "app"}
	appTickets := Repo{Owner: "cam", Name: "app-tickets"}
	platform := Repo{Owner: "work-org", Name: "platform"}
	explicit := Repo{Owner: "other", Name: "thing"}

	inFolder := func(r Repo) func() (Repo, error) {
		return func() (Repo, error) { return r, nil }
	}
	noFolder := func() (Repo, error) { return Repo{}, errors.New("not inside a git repository") }
	both := map[string]Repo{"*": platform, "cam/app": appTickets}

	cases := []struct {
		name    string
		ref     Ref
		tickets map[string]Repo
		folder  func() (Repo, error)
		want    Repo
	}{
		{"explicit repo beats everything", Ref{Repo: explicit, Number: 1}, both, inFolder(app), explicit},
		{"folder mapping beats global", Ref{Number: 1}, both, inFolder(app), appTickets},
		{"folder mapping ignores case", Ref{Number: 1}, both, inFolder(Repo{Owner: "Cam", Name: "App"}), appTickets},
		{"global beats unmapped folder", Ref{Number: 1}, both, inFolder(Repo{Owner: "cam", Name: "else"}), platform},
		{"global applies outside a repository", Ref{Number: 1}, both, noFolder, platform},
		{"folder used when nothing is configured", Ref{Number: 1}, nil, inFolder(app), app},
		{"folder used when only other folders are mapped", Ref{Number: 1}, map[string]Repo{"x/y": platform}, inFolder(app), app},
		{"bare repo takes its owner from global", Ref{Repo: Repo{Name: "Api"}, Number: 1}, both, inFolder(app), Repo{Owner: "work-org", Name: "Api"}},
		{"bare repo takes its owner from global outside a repository", Ref{Repo: Repo{Name: "api"}, Number: 1}, both, noFolder, Repo{Owner: "work-org", Name: "api"}},
		{"bare repo takes its owner from the folder without global", Ref{Repo: Repo{Name: "api"}, Number: 1}, map[string]Repo{"cam/app": appTickets}, inFolder(app), Repo{Owner: "cam", Name: "api"}},
	}
	for _, c := range cases {
		got, err := Resolve(c.ref, c.tickets, c.folder)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got.Repo != c.want || got.Number != c.ref.Number {
			t.Errorf("%s: got %v, want %v#%d", c.name, got, c.want, c.ref.Number)
		}
	}
}

func TestResolveDoesNotLookAtFolderForExplicitRepo(t *testing.T) {
	ref := Ref{Repo: Repo{Owner: "cam", Name: "specto"}, Number: 3}
	_, err := Resolve(ref, nil, func() (Repo, error) {
		t.Fatal("folder lookup ran")
		return Repo{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestResolveFailsWithoutAnyRepository(t *testing.T) {
	_, err := Resolve(Ref{Number: 12}, nil, func() (Repo, error) {
		return Repo{}, errors.New("not inside a git repository")
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, part := range []string{"#12", "not inside a git repository"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not mention %q", err, part)
		}
	}
}

func TestBareRepoParsesAndNeedsAnOwner(t *testing.T) {
	ref, err := Parse("Remundo.Api#12")
	if err != nil || ref != (Ref{Repo: Repo{Name: "Remundo.Api"}, Number: 12}) || ref.String() != "Remundo.Api#12" {
		t.Fatalf("Parse = %+v, %v", ref, err)
	}
	_, err = Resolve(ref, nil, func() (Repo, error) { return Repo{}, errors.New("not inside a git repository") })
	if err == nil || !strings.Contains(err.Error(), "no owner for Remundo.Api#12") {
		t.Errorf("Resolve error = %v", err)
	}
}
