package ivgpu

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

type groupFixtureTransport struct {
	groupID int
	title   string
	paths   []string
}

func (transport *groupFixtureTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.paths = append(transport.paths, request.URL.RequestURI())
	body := `{"lesson_times":{"1":"08:30-10:00"},"rasp":[{"lessons_on_period":[{"lesson_title":"Математика","lesson_time":1,"dates":["2026-12-10"],"form":"ЛЕК"}]}]}`
	if request.URL.Path == "/api/grouplist/" {
		body = fmt.Sprintf(`[{"abr":"ИТ","groups":[{"id":%d,"title":%q}]}]`, transport.groupID, transport.title)
	}
	return (fixtureTransport{body: body}).RoundTrip(request)
}

func TestGroupRenumberingPreservesScheduleIdentity(t *testing.T) {
	ctx := context.Background()
	transport := &groupFixtureTransport{groupID: 1739, title: "ЭБУ9д-31"}
	parser := New().(*Parser)
	parser.client = &http.Client{Transport: transport}
	parser.requestInterval = 0
	before, err := parser.FetchGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	beforeLessons, err := parser.FetchSchedule(ctx, before[0].ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	transport.groupID = 1735
	after, err := parser.FetchGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after[0].ExternalID != before[0].ExternalID || after[0].Metadata["source_group_id"] != "1735" {
		t.Fatalf("renumbering changed identity or retained stale API ID: before=%#v after=%#v", before, after)
	}
	afterLessons, err := parser.FetchSchedule(ctx, after[0].ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterLessons) != 1 || len(beforeLessons) != 1 || afterLessons[0].ExternalID != beforeLessons[0].ExternalID {
		t.Fatalf("renumbering changed lesson identity: before=%#v after=%#v", beforeLessons, afterLessons)
	}
	if got := transport.paths[len(transport.paths)-1]; got != "/api/rasp/?group_id=1735" {
		t.Fatalf("schedule used stale API ID: %s", got)
	}
	transport.title = "ЭБУ9д-24"
	reused, err := parser.FetchGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if reused[0].ExternalID == after[0].ExternalID {
		t.Fatal("reused API ID attached a different group to the previous identity")
	}
}

func TestGroupListRejectsAmbiguousIdentities(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate API ID": `[{"groups":[{"id":1,"title":"А-11"},{"id":1,"title":"Б-11"}]}]`,
		"duplicate name":   `[{"abr":"ИТ","groups":[{"id":1,"title":"А-11"},{"id":2,"title":"А-11"}]}]`,
	} {
		t.Run(name, func(t *testing.T) {
			parser := New().(*Parser)
			parser.client = newFixtureClient(t, body)
			if groups, err := parser.FetchGroups(context.Background()); err == nil {
				t.Fatalf("ambiguous catalog accepted: %#v", groups)
			}
		})
	}
}

func TestGroupNamesAreDisambiguatedByInstitute(t *testing.T) {
	parser := New().(*Parser)
	parser.client = newFixtureClient(t, `[{"abr":"ИТ","groups":[{"id":1,"title":"А-11"}]},{"abr":"ИС","groups":[{"id":2,"title":"А-11"}]}]`)
	groups, err := parser.FetchGroups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[0].Name == groups[1].Name || groups[0].ExternalID == groups[1].ExternalID {
		t.Fatalf("groups from different institutes merged: %#v", groups)
	}
}
