package assistant

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

func checkSnapshot(t *testing.T, client *Client, version string) {
	path := os.Getenv("SCHEDULER_AI_CATALOG")
	if path == "" {
		t.Skip("no university snapshot")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	if err = json.Unmarshal(data, &names); err != nil || len(names) == 0 {
		t.Fatal(err)
	}
	for _, mode := range []string{"literal", "typo"} {
		before, after, ask, wrong, total := 0, 0, 0, 0, 0
		for _, name := range names {
			hint := name
			if mode == "typo" {
				w := searchtext.Tokens(name)
				for i, v := range w {
					token := []rune(v)
					if len(token) > 5 && token[2] != token[3] {
						token[2], token[3] = token[3], token[2]
						w[i] = string(token)
						hint = strings.Join(w, " ")
						break
					}
				}
				if hint == name {
					continue
				}
			}
			total++
			raw := dialogue.Question{Subject: hint}
			matches := map[string]bool{}
			for _, n := range names {
				if raw.MatchesSubject(n) {
					matches[searchtext.TokenKey(n)] = true
				}
			}
			if len(matches) == 1 && matches[searchtext.TokenKey(name)] {
				before++
			}
			q, r, err := dialogue.CheckSubject(t.Context(), client, version, "покажи занятия по "+hint+" завтра", raw, names)
			if err != nil {
				t.Fatal(err)
			}
			if r.Text != "" {
				ask++
			} else if q.MatchesSubject(name) && q.Catalog {
				after++
			} else {
				wrong++
				t.Errorf("%s => %s", hint, q.Subject)
			}
		}
		t.Logf("%s total=%d before=%d after=%d clarify=%d wrong=%d", mode, total, before, after, ask, wrong)
		if after < before {
			t.Errorf("catalog regression for %s", mode)
		}
	}
}
