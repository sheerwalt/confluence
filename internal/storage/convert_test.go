package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestToMarkdown_Fixtures enumerates every *.xhtml file in testdata/ and runs
// ToMarkdown against it, comparing the output to a sibling *.md file with the
// same stem. Adding a new fixture pair requires no test-code changes.
//
// If a fixture needs non-default conversion options (for example the jira
// macro with JiraBaseURL set), drop a sibling "<stem>.opts.json" file whose
// fields mirror a subset of Options. When absent, a zero-value Options is
// used.
//
// Options also has three func-valued fields (PageURLFor, AttachmentPath,
// UserDisplayName) that JSON cannot marshal. To exercise fixtures that depend
// on those functions, a fixture's .opts.json can set "UseTestResolvers": true
// which causes the loader to install the canonical test resolvers defined in
// fixtureTestResolvers below. The resolvers are deliberately predictable so
// fixture authors can write the expected .md by hand:
//
//   - PageURLFor(spaceKey, title) -> "https://example.atlassian.net/wiki/
//     spaces/<spaceKey>/pages/<title-slug>". The title is kept verbatim
//     except spaces become dashes, because that keeps the expected .md
//     readable.
//   - AttachmentPath(f) -> "attachments/<f>"
//   - UserDisplayName(id) -> "Alice Example" for id=="alice"; any other id
//     is returned unchanged so fallback-rendering-per-missing-name is
//     visible in the output.
func TestToMarkdown_Fixtures(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("testdata", "*.xhtml"))
	if err != nil {
		t.Fatalf("glob testdata: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("no *.xhtml fixtures found under testdata/")
	}
	for _, xhtmlPath := range matches {
		xhtmlPath := xhtmlPath
		stem := strings.TrimSuffix(filepath.Base(xhtmlPath), filepath.Ext(xhtmlPath))
		t.Run(stem, func(t *testing.T) {
			input, err := os.ReadFile(xhtmlPath)
			if err != nil {
				t.Fatalf("read %s: %v", xhtmlPath, err)
			}
			expectedPath := filepath.Join("testdata", stem+".md")
			expected, err := os.ReadFile(expectedPath)
			if err != nil {
				t.Fatalf("read %s: %v", expectedPath, err)
			}
			opts, err := loadFixtureOptions(filepath.Join("testdata", stem+".opts.json"))
			if err != nil {
				t.Fatalf("load opts for %s: %v", stem, err)
			}
			got, err := ToMarkdown(string(input), opts)
			if err != nil {
				t.Fatalf("ToMarkdown error: %v", err)
			}
			gotNorm := normalize(got)
			wantNorm := normalize(string(expected))
			if gotNorm != wantNorm {
				t.Errorf("ToMarkdown(%s) mismatch\n--- got ---\n%s\n--- want ---\n%s", stem, gotNorm, wantNorm)
			}
		})
	}
}

// fixtureOpts is the on-disk shape of a per-fixture .opts.json sidecar. It
// carries JSON-serializable settings directly, plus a UseTestResolvers flag
// that causes the loader to install fixtureTestResolvers on the returned
// Options. Options itself is never unmarshaled from JSON because its func
// fields are not JSON-representable.
type fixtureOpts struct {
	JiraBaseURL       string `json:"JiraBaseURL,omitempty"`
	UseTestResolvers  bool   `json:"UseTestResolvers,omitempty"`
	ObsidianWikilinks bool   `json:"ObsidianWikilinks,omitempty"`
}

// loadFixtureOptions reads a JSON sidecar if present. A missing file returns
// a zero-value Options and no error; any other read/parse error is returned.
func loadFixtureOptions(path string) (Options, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Options{}, nil
		}
		return Options{}, err
	}
	var fo fixtureOpts
	if err := json.Unmarshal(data, &fo); err != nil {
		return Options{}, err
	}
	opts := Options{
		JiraBaseURL:       fo.JiraBaseURL,
		ObsidianWikilinks: fo.ObsidianWikilinks,
	}
	if fo.UseTestResolvers {
		fixtureTestResolvers(&opts)
	}
	return opts, nil
}

// fixtureTestResolvers installs the canonical test resolvers on opts. See the
// comment on TestToMarkdown_Fixtures for the contract.
func fixtureTestResolvers(opts *Options) {
	opts.PageURLFor = func(spaceKey, title string) string {
		slug := strings.ReplaceAll(title, " ", "-")
		return "https://example.atlassian.net/wiki/spaces/" + spaceKey + "/pages/" + slug
	}
	opts.AttachmentPath = func(filename string) string {
		return "attachments/" + filename
	}
	opts.UserDisplayName = func(accountID string) string {
		if accountID == "alice" {
			return "Alice Example"
		}
		return accountID
	}
}

// normalize converts CRLF to LF and trims trailing whitespace on each line,
// plus any trailing blank lines, so fixture comparison is insensitive to
// semantically irrelevant whitespace.
func normalize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(ln, " \t")
	}
	out := strings.Join(lines, "\n")
	return strings.TrimRight(out, "\n")
}
