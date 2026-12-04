package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sifatulrabbi/prledger/internal/core"
	"github.com/sifatulrabbi/prledger/internal/server"
)

func stackedHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	fixture, err := os.ReadFile(filepath.Join("testdata", "gh-pr-list-stacked.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.gh.stdout = fixture
	return h
}

// The stack shape in the JSON contract: group stack, entries, base.
func TestListJSONDescribesStacks(t *testing.T) {
	h := stackedHarness(t)
	if err := h.run("list", "--json"); err != nil {
		t.Fatal(err)
	}
	golden(t, "list-stacked.golden.json", h.stdout.Bytes())
}

func TestListTableShowsStacksInOrder(t *testing.T) {
	h := stackedHarness(t)
	if err := h.run("list"); err != nil {
		t.Fatal(err)
	}
	golden(t, "list-stacked.golden.txt", h.stdout.Bytes())
}

// A cached snapshot flattens groups; regrouping must rebuild the same stacks.
func TestCachedListRebuildsTheSameStacks(t *testing.T) {
	h := stackedHarness(t)
	if err := h.run("list", "--json"); err != nil {
		t.Fatal(err)
	}
	fresh := h.stdout.String()
	h.stdout.Reset()
	if err := h.run("list", "--json", "--cached"); err != nil {
		t.Fatal(err)
	}
	if got := h.stdout.String(); got != fresh {
		t.Fatalf("cached stacks differ from fresh:\n%s\nvs\n%s", got, fresh)
	}
}

const stackBeforeMerge = `[
  {"number":2,"title":"feat(ui): results page","headRefName":"alice/results","baseRefName":"alice/search-api","state":"OPEN","isDraft":false,"url":"https://github.com/octo/hello-world/pull/2","createdAt":"2026-09-24T10:00:00Z","mergedAt":null,"closedAt":null},
  {"number":1,"title":"feat(api): search endpoint","headRefName":"alice/search-api","baseRefName":"main","state":"OPEN","isDraft":false,"url":"https://github.com/octo/hello-world/pull/1","createdAt":"2026-09-23T10:00:00Z","mergedAt":null,"closedAt":null}
]`

const stackAfterMergeAndRetarget = `[
  {"number":2,"title":"feat(ui): results page","headRefName":"alice/results","baseRefName":"main","state":"OPEN","isDraft":false,"url":"https://github.com/octo/hello-world/pull/2","createdAt":"2026-09-24T10:00:00Z","mergedAt":null,"closedAt":null},
  {"number":1,"title":"feat(api): search endpoint","headRefName":"alice/search-api","baseRefName":"main","state":"MERGED","isDraft":false,"url":"https://github.com/octo/hello-world/pull/1","createdAt":"2026-09-23T10:00:00Z","mergedAt":"2026-09-25T09:00:00Z","closedAt":"2026-09-25T09:00:00Z"}
]`

func assertOneStackOfTwo(t *testing.T, snap core.Snapshot) {
	t.Helper()
	want := []core.StackEntry{{Number: 1}, {Number: 2, On: 1, Depth: 1}}
	if len(snap.Groups) != 1 || snap.Groups[0].Stack == nil || !reflect.DeepEqual(snap.Groups[0].Stack.Entries, want) {
		t.Fatalf("groups = %+v, want #2 stacked on merged #1", snap.Groups)
	}
}

func listJSON(t *testing.T, h *harness, args ...string) core.Snapshot {
	t.Helper()
	h.stdout.Reset()
	if err := h.run(append([]string{"list", "--json"}, args...)...); err != nil {
		t.Fatal(err)
	}
	var snap core.Snapshot
	if err := json.Unmarshal(h.stdout.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestListKeepsAStackAfterGitHubRetargetsTheChild(t *testing.T) {
	h := newHarness(t)
	h.gh.stdout = []byte(stackBeforeMerge)
	listJSON(t, h)
	h.gh.stdout = []byte(stackAfterMergeAndRetarget)
	assertOneStackOfTwo(t, listJSON(t, h))
	assertOneStackOfTwo(t, listJSON(t, h))
	assertOneStackOfTwo(t, listJSON(t, h, "--cached"))
}

func TestServeRefreshKeepsAStackAfterGitHubRetargetsTheChild(t *testing.T) {
	h := newHarness(t)
	h.gh.stdout = []byte(stackBeforeMerge)
	listJSON(t, h)
	h.gh.stdout = []byte(stackAfterMergeAndRetarget)
	url, _ := startServe(t, h, "--no-open")
	req, _ := http.NewRequest("POST", url+"api/refresh", nil)
	req.Header.Set(server.RequestHeader, "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var snap core.Snapshot
	if err := json.NewDecoder(res.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	assertOneStackOfTwo(t, snap)
}
