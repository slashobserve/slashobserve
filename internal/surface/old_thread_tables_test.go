package surface

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const oldThreadTable = `(?:public\.)?"?(?:thread_id_map|threads|thread_messages|thread_mentions)\b"?`

var (
	oldThreadTableUse = regexp.MustCompile(`(?is)\b(?:from|join|update|into|using)\s+` + oldThreadTable + `|\bfrom\s[^;]{0,300}?,\s*` + oldThreadTable)
	queryName         = regexp.MustCompile(`(?m)^-- name: (\w+)`)
)

var queriesKeepingTheOldThreadTablesInStep = []string{
	"CreateThread", "CreateMessage", "SetMessageRunRefusal", "SetThreadAgent", "InsertRunReply", "EditMessage", "SetThreadStatus",
	"DeleteMessage", "DeleteThread", "InsertThreadHome", "SyncThreadRoot", "DeleteMessagesOfDeletedThreads",
}

func TestNoQueryReadsTheOldTables(t *testing.T) {
	t.Parallel()
	check := func(where, sql string) {
		for _, match := range oldThreadTableUse.FindAllString(sql, -1) {
			t.Errorf("%s uses %q, but a thread is read from messages and conversations through thread_homes and thread_roots", where, strings.Join(strings.Fields(match), " "))
		}
	}
	walk(t, filepath.Join("..", "db", "queries"), func(path string, body []byte) {
		names := queryName.FindAllStringSubmatchIndex(string(body), -1)
		for i, loc := range names {
			end := len(body)
			if i+1 < len(names) {
				end = names[i+1][0]
			}
			name := string(body[loc[2]:loc[3]])
			if !slices.Contains(queriesKeepingTheOldThreadTablesInStep, name) {
				check(path+" "+name, string(body[loc[0]:end]))
			}
		}
	})
	for _, root := range []string{filepath.Join("..", "..", "cmd"), filepath.Join("..", "..", "pkg"), ".."} {
		walk(t, root, func(path string, body []byte) {
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "dbsqlc") || strings.Contains(path, filepath.Join("db", "dbtest")) {
				return
			}
			for _, literal := range rawGoString.FindAllString(string(body), -1) {
				check(path, literal)
			}
		})
	}
}

var queriesThatInsertMessages = map[string]string{
	"InsertThreadMessage":   "opens a shared thread, and writeMessage maps the root in the same transaction",
	"InsertRunReplyMessage": "always a reply, with a thread_id",
	"InsertChatTurnMessage": "a turn of a private chat",
	"UpsertChatQueuedTurn":  "a queued turn of a private chat",
	"InsertRefusedChatTurn": "a turn of a private chat",
	"InsertRunPost":         "a post of another kind than message, which is never a thread root",
}

var insertsMessages = regexp.MustCompile(`(?i)\binsert\s+into\s+messages\b`)

func TestEveryWriterOfAMessageIsOneThatMapsItsThreadRootOrCannotMakeOne(t *testing.T) {
	t.Parallel()
	found := map[string]bool{}
	walk(t, filepath.Join("..", "db", "queries"), func(path string, body []byte) {
		names := queryName.FindAllStringSubmatchIndex(string(body), -1)
		for i, loc := range names {
			end := len(body)
			if i+1 < len(names) {
				end = names[i+1][0]
			}
			if insertsMessages.Match(body[loc[0]:end]) {
				found[string(body[loc[2]:loc[3]])] = true
			}
		}
	})
	for name := range found {
		if _, ok := queriesThatInsertMessages[name]; !ok {
			t.Errorf("%s inserts into messages: classify it in queriesThatInsertMessages as a writer that maps the thread root it creates, or one that cannot create a root", name)
		}
	}
	for name := range queriesThatInsertMessages {
		if !found[name] {
			t.Errorf("%s is classified as a writer of messages but no query of that name inserts into messages", name)
		}
	}
	for _, root := range []string{filepath.Join("..", "..", "cmd"), filepath.Join("..", "..", "pkg"), ".."} {
		walk(t, root, func(path string, body []byte) {
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "dbsqlc") || strings.Contains(path, filepath.Join("db", "dbtest")) {
				return
			}
			if insertsMessages.Match(body) {
				t.Errorf("%s inserts into messages in Go: write it as a query and classify it in queriesThatInsertMessages", path)
			}
		})
	}
}
