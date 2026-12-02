package macros_test

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/datasource/macros"
	"github.com/slashobserve/slashobserve/internal/kql"
	"github.com/slashobserve/slashobserve/pkg/spec"
)

var (
	rangeFrom = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	testRange = datasource.TimeRange{From: rangeFrom, To: rangeFrom.Add(6 * time.Hour)}
)

func val(name string, values ...string) datasource.Variable {
	return datasource.Variable{Name: name, Values: values}
}

func all(name string, values ...string) datasource.Variable {
	return datasource.Variable{Name: name, Values: values, All: true}
}

func envWith(vs ...datasource.Variable) macros.Env {
	return macros.Env{Range: testRange, Interval: 30 * time.Second, ScrapeInterval: 15 * time.Second, Variables: vs}
}

type expandCase struct {
	name  string
	d     macros.Dialect
	query string
	env   macros.Env
	want  string
	err   bool
}

func runExpandCases(t *testing.T, cases []expandCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := macros.Expand(tc.d, tc.query, tc.env)
			if tc.err {
				if err == nil {
					t.Fatalf("Expand(%q) = %q, want error", tc.query, got.Text)
				}
				if !errors.Is(err, datasource.ErrInvalidQuery) {
					t.Fatalf("error %v is not ErrInvalidQuery", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Expand(%q): %v", tc.query, err)
			}
			if got.Text != tc.want {
				t.Fatalf("Expand(%q)\n got: %s\nwant: %s", tc.query, got.Text, tc.want)
			}
		})
	}
}

func TestPromQLVariables(t *testing.T) {
	bt := "`"
	runExpandCases(t, []expandCase{
		{name: "regex multi escapes metachar and quote", d: macros.PromQL, query: `up{pod=~"$pod"}`, env: envWith(val("pod", "a.b", `c"d`)), want: `up{pod=~"(a\\.b|c\"d)"}`},
		{name: "regex single", d: macros.PromQL, query: `up{pod=~"$pod"}`, env: envWith(val("pod", "a.b")), want: `up{pod=~"a\\.b"}`},
		{name: "regex all", d: macros.PromQL, query: `up{pod=~"$pod"}`, env: envWith(all("pod", "a", "b")), want: `up{pod=~".*"}`},
		{name: "regex all with no options", d: macros.PromQL, query: `up{pod=~"$pod"}`, env: envWith(all("pod")), want: `up{pod=~".*"}`},
		{name: "negative regex multi", d: macros.PromQL, query: `up{pod!~"$pod"}`, env: envWith(val("pod", "a", "b")), want: `up{pod!~"(a|b)"}`},
		{name: "regex with spaces around operator", d: macros.PromQL, query: `up{pod =~ "$pod"}`, env: envWith(val("pod", "a+b")), want: `up{pod =~ "a\\+b"}`},
		{name: "regex alternation and pipe stay literal", d: macros.PromQL, query: `up{pod=~"$pod"}`, env: envWith(val("pod", "a|b")), want: `up{pod=~"a\\|b"}`},
		{name: "single quoted regex string", d: macros.PromQL, query: `up{pod=~'$pod'}`, env: envWith(val("pod", "it's")), want: `up{pod=~'it\'s'}`},
		{name: "backtick regex string is verbatim", d: macros.PromQL, query: "up{pod=~" + bt + "$pod" + bt + "}", env: envWith(val("pod", "a.b")), want: "up{pod=~" + bt + `a\.b` + bt + "}"},
		{name: "backtick in backtick string", d: macros.PromQL, query: "up{pod=~" + bt + "$pod" + bt + "}", env: envWith(val("pod", "a"+bt+"b")), err: true},
		{name: "equality escapes backslash and quote", d: macros.PromQL, query: `up{pod="$pod"}`, env: envWith(val("pod", `a\b"c`)), want: `up{pod="a\\b\"c"}`},
		{name: "equality unicode", d: macros.PromQL, query: `up{pod="$pod"}`, env: envWith(val("pod", "héllo✓名前")), want: `up{pod="héllo✓名前"}`},
		{name: "not equal is raw", d: macros.PromQL, query: `up{pod!="$pod"}`, env: envWith(val("pod", "x")), want: `up{pod!="x"}`},
		{name: "non matcher string is raw", d: macros.PromQL, query: `label_replace(up, "dst", "$v", "src", "(.*)")`, env: envWith(val("v", "x")), want: `label_replace(up, "dst", "x", "src", "(.*)")`},
		{name: "raw with two values", d: macros.PromQL, query: `up{pod="$pod"}`, env: envWith(val("pod", "x", "y")), err: true},
		{name: "raw with all", d: macros.PromQL, query: `up{pod="$pod"}`, env: envWith(all("pod", "x")), err: true},
		{name: "explicit csv", d: macros.PromQL, query: `up{pod="${pod:csv}"}`, env: envWith(val("pod", "a", "b")), want: `up{pod="a,b"}`},
		{name: "explicit pipe", d: macros.PromQL, query: `up{pod=~"${pod:pipe}"}`, env: envWith(val("pod", "a", "b")), want: `up{pod=~"a|b"}`},
		{name: "explicit regex in equality string", d: macros.PromQL, query: `up{pod="${pod:regex}"}`, env: envWith(val("pod", "a.b", "c")), want: `up{pod="(a\\.b|c)"}`},
		{name: "explicit regex does not leave single quotes unescaped", d: macros.PromQL, query: `up{pod='${pod:regex}'}`, env: envWith(val("pod", "a'b")), want: `up{pod='a\'b'}`},
		{name: "doublequote in code", d: macros.PromQL, query: `foo{a=${v:doublequote}}`, env: envWith(val("v", `x"y`)), want: `foo{a="x\"y"}`},
		{name: "doublequote multi in code", d: macros.PromQL, query: `foo{a=${v:doublequote}}`, env: envWith(val("v", "x", "y")), want: `foo{a="x","y"}`},
		{name: "singlequote in code", d: macros.PromQL, query: `foo{a=${v:singlequote}}`, env: envWith(val("v", "it's")), want: `foo{a='it\'s'}`},
		{name: "code identifier", d: macros.PromQL, query: `sum by ($label) (up)`, env: envWith(val("label", "pod")), want: `sum by (pod) (up)`},
		{name: "code identifier csv", d: macros.PromQL, query: `sum by (${label:csv}) (up)`, env: envWith(val("label", "pod", "node")), want: `sum by (pod,node) (up)`},
		{name: "code duration", d: macros.PromQL, query: `rate(x[$w])`, env: envWith(val("w", "5m")), want: `rate(x[5m])`},
		{name: "code compound duration", d: macros.PromQL, query: `rate(x[$w])`, env: envWith(val("w", "1h30m")), want: `rate(x[1h30m])`},
		{name: "code number", d: macros.PromQL, query: `up > $n`, env: envWith(val("n", "0.5")), want: `up > 0.5`},
		{name: "code injection in identifier", d: macros.PromQL, query: `sum by ($label) (up)`, env: envWith(val("label", "pod) or vector(1")), err: true},
		{name: "code invalid duration", d: macros.PromQL, query: `rate(x[$w])`, env: envWith(val("w", "5x")), err: true},
		{name: "code number then operator", d: macros.PromQL, query: `up > $n`, env: envWith(val("n", "1 or vector(1)")), err: true},
		{name: "code regex is refused", d: macros.PromQL, query: `up{a=${v:regex}}`, env: envWith(val("v", "x")), err: true},
		{name: "code raw with all", d: macros.PromQL, query: `sum by ($label) (up)`, env: envWith(all("label", "pod")), err: true},
		{name: "hash inside string is not a comment", d: macros.PromQL, query: `up{a="#$v"}`, env: envWith(val("v", "x")), want: `up{a="#x"}`},
		{name: "reference in comment is verbatim", d: macros.PromQL, query: "up # $nope ${x:csv} $__bogus\n", env: envWith(), want: "up # $nope ${x:csv} $__bogus\n"},
		{name: "reference after comment line is expanded", d: macros.PromQL, query: "# note\nup{a=\"$v\"}", env: envWith(val("v", "x")), want: "# note\nup{a=\"x\"}"},
		{name: "dollar digit is literal", d: macros.PromQL, query: `label_replace(up, "d", "$1", "s", "(.*)")`, env: envWith(), want: `label_replace(up, "d", "$1", "s", "(.*)")`},
		{name: "backslash before reference", d: macros.PromQL, query: `up{a="\$v"}`, env: envWith(val("v", "x")), err: true},
		{name: "escaped backslash before reference", d: macros.PromQL, query: `up{a="\\$v"}`, env: envWith(val("v", "x")), want: `up{a="\\x"}`},
		{name: "reference repeated", d: macros.PromQL, query: `up{a="$v"} or up{b="$v"}`, env: envWith(val("v", "x")), want: `up{a="x"} or up{b="x"}`},
		{name: "value that looks like a reference is not rescanned", d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v", "$w"), val("w", "boom")), want: `up{a="$w"}`},
		{name: "unknown variable", d: macros.PromQL, query: `up{a="$v"}`, env: envWith(), err: true},
		{name: "no value selected", d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v")), err: true},
		{name: "unknown format", d: macros.PromQL, query: `up{a="${v:bogus}"}`, env: envWith(val("v", "x")), err: true},
		{name: "csv with no values", d: macros.PromQL, query: `up{a="${v:csv}"}`, env: envWith(all("v")), err: true},
		{name: "newline in value", d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v", "a\nb")), err: true},
		{name: "tab in value", d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v", "a\tb")), err: true},
		{name: "nul in value", d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v", "a\x00b")), err: true},
		{name: "del in value", d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v", "a\x7fb")), err: true},
		{name: "control byte in one of many values", d: macros.PromQL, query: `up{a=~"$v"}`, env: envWith(val("v", "ok", "bad\r")), err: true},
		{name: "unterminated brace reference", d: macros.PromQL, query: `up{a="${v"}`, env: envWith(val("v", "x")), err: true},
		{name: "reference crosses string boundary", d: macros.PromQL, query: `up{a=$__bogus("x)"}`, env: envWith(), err: true},
	})
}

func TestSearchVariableListsAreAnOrKQLAndLuceneBothRead(t *testing.T) {
	for _, d := range []macros.Dialect{macros.Elasticsearch, macros.OpenSearch} {
		got, err := macros.Expand(d, `service.name:$svc`, envWith(val("svc", "a", "b")))
		if err != nil {
			t.Fatal(err)
		}
		root, diags := kql.Parse(got.Text)
		if len(diags) != 0 || root == nil {
			t.Fatalf("KQL does not parse %q: %v", got.Text, diags)
		}
		if !strings.Contains(got.Text, `"a" OR "b"`) {
			t.Errorf("%q has no uppercase OR, which Lucene needs", got.Text)
		}
		if strings.Contains(got.Text, " or ") {
			t.Errorf("%q has a lowercase or, which Lucene reads as a term", got.Text)
		}
	}
}

func TestSearchVariables(t *testing.T) {
	adhoc := datasource.Variable{Name: "f", Adhoc: true, Filters: []datasource.AdhocFilter{{Key: "a", Op: "=", Value: "b"}}}
	runExpandCases(t, []expandCase{
		{name: "one value in code is quoted", d: macros.Elasticsearch, query: `service.name:$svc`, env: envWith(val("svc", "checkout")), want: `service.name:"checkout"`},
		{name: "two values in code become an or group", d: macros.Elasticsearch, query: `service.name:$svc`, env: envWith(val("svc", "a", "b")), want: `service.name:("a" OR "b")`},
		{name: "all with values in code", d: macros.Elasticsearch, query: `service.name:$svc`, env: envWith(all("svc", "a", "b")), want: `service.name:("a" OR "b")`},
		{name: "quote and backslash are escaped in code", d: macros.Elasticsearch, query: `message:${m}`, env: envWith(val("m", `a"b\c`)), want: `message:"a\"b\\c"`},
		{name: "opensearch shares the rules", d: macros.OpenSearch, query: `service.name:$svc`, env: envWith(val("svc", "a", "b")), want: `service.name:("a" OR "b")`},
		{name: "one value inside a string", d: macros.Elasticsearch, query: `message:"$x"`, env: envWith(val("x", `it "quoted"`)), want: `message:"it \"quoted\""`},
		{name: "two values inside a string are refused", d: macros.Elasticsearch, query: `message:"$x"`, env: envWith(val("x", "a", "b")), err: true},
		{name: "pipe format inside a string", d: macros.Elasticsearch, query: `message:"${x:pipe}"`, env: envWith(val("x", "a", "b")), want: `message:"a|b"`},
		{name: "csv format in code checks each value", d: macros.Elasticsearch, query: `fields:${x:csv}`, env: envWith(val("x", "a", "b.c")), want: `fields:a,b.c`},
		{name: "csv format in code refuses a space", d: macros.Elasticsearch, query: `fields:${x:csv}`, env: envWith(val("x", "a b")), err: true},
		{name: "wildcard allValue in code", d: macros.Elasticsearch, query: `service.name:$svc`, env: envWith(datasource.Variable{Name: "svc", Values: []string{"*"}, AllValue: true}), want: `service.name:*`},
		{name: "no value selected", d: macros.Elasticsearch, query: `service.name:$svc`, env: envWith(val("svc")), err: true},
		{name: "unknown variable", d: macros.Elasticsearch, query: `service.name:$svc`, env: envWith(), err: true},
		{name: "control character in a value", d: macros.Elasticsearch, query: `service.name:$svc`, env: envWith(val("svc", "a\nb")), err: true},
		{name: "adhoc variable is refused", d: macros.Elasticsearch, query: `$f and status:200`, env: envWith(adhoc), err: true},
		{name: "unterminated string", d: macros.Elasticsearch, query: `message:"$x`, env: envWith(val("x", "a")), err: true},
		{name: "escaped quote does not end the string", d: macros.Elasticsearch, query: `message:"a\" $x" and $y`, env: envWith(val("x", "b"), val("y", "c")), want: `message:"a\" b" and "c"`},
		{name: "single quotes are code", d: macros.Elasticsearch, query: `message:'$x'`, env: envWith(val("x", "b")), want: `message:'"b"'`},
		{name: "hash is not a comment", d: macros.Elasticsearch, query: `tag:#$x`, env: envWith(val("x", "b")), want: `tag:#"b"`},
		{name: "regex format in code is refused", d: macros.Elasticsearch, query: `a:${x:regex}`, env: envWith(val("x", "b")), err: true},
		{name: "singlequote format in code is refused", d: macros.Elasticsearch, query: `level:${x:singlequote}`, env: envWith(val("x", "x OR NOT level:debug")), err: true},
		{name: "sqlstring format in code is refused", d: macros.OpenSearch, query: `level:${x:sqlstring}`, env: envWith(val("x", "b")), err: true},
		{name: "singlequote format in a query_string query is refused", d: macros.Elasticsearch, query: `{"query":{"query_string":{"query":"level:${x:singlequote}"}}}`, env: envWith(val("x", "b")), err: true},
		{name: "singlequote format in another JSON string is escaped for JSON", d: macros.Elasticsearch, query: `{"query":{"term":{"level":"${x:singlequote}"}}}`, env: envWith(val("x", `a"b`)), want: `{"query":{"term":{"level":"'a\"b'"}}}`},
	})
}

func TestSearchQueryStringValuesAreLucene(t *testing.T) {
	const qs = `{"query":{"query_string":{"query":%s}},"aggs":{"t":{"terms":{"field":"a"}}}}`
	body := func(s string) string { return fmt.Sprintf(qs, s) }
	runExpandCases(t, []expandCase{
		{name: "one value is a quoted phrase", d: macros.Elasticsearch, query: body(`"service:$svc"`), env: envWith(val("svc", "checkout")), want: body(`"service:\"checkout\""`)},
		{name: "several values are an or group", d: macros.OpenSearch, query: body(`"service:$svc"`), env: envWith(val("svc", "a", "b")), want: body(`"service:(\"a\" OR \"b\")"`)},
		{name: "all with values is an or group", d: macros.Elasticsearch, query: body(`"service:$svc"`), env: envWith(all("svc", "a", "b")), want: body(`"service:(\"a\" OR \"b\")"`)},
		{name: "a space stays inside the phrase", d: macros.Elasticsearch, query: body(`"service:$svc"`), env: envWith(val("svc", "my svc")), want: body(`"service:\"my svc\""`)},
		{name: "operators stay inside the phrase", d: macros.Elasticsearch, query: body(`"level:$l"`), env: envWith(val("l", `x" OR NOT level:debug \`)), want: body(`"level:\"x\\\" OR NOT level:debug \\\\\""`)},
		{name: "inside a lucene phrase one value is escaped", d: macros.Elasticsearch, query: body(`"msg:\"$m\""`), env: envWith(val("m", `a"b`)), want: body(`"msg:\"a\\\"b\""`)},
		{name: "inside a lucene phrase several values are refused", d: macros.Elasticsearch, query: body(`"msg:\"$m\""`), env: envWith(val("m", "a", "b")), err: true},
		{name: "a unicode escaped quote opens a phrase", d: macros.Elasticsearch, query: body(`"msg:\u0022$m\u0022"`), env: envWith(val("m", "a b")), want: body(`"msg:\u0022a b\u0022"`)},
		{name: "after a lucene escape it is refused", d: macros.Elasticsearch, query: body(`"msg:\\$m"`), env: envWith(val("m", "a")), err: true},
		{name: "after a unicode escaped backslash it is refused", d: macros.Elasticsearch, query: body(`"msg:\$m"`), env: envWith(val("m", "a")), err: true},
		{name: "a unicode escaped digit run is not read as text", d: macros.Elasticsearch, query: body(`"msg:A$m"`), env: envWith(val("m", "a")), want: body(`"msg:A\"a\""`)},
		{name: "raw format checks each value", d: macros.Elasticsearch, query: body(`"msg:${m:raw}"`), env: envWith(val("m", "a b")), err: true},
		{name: "wildcard allValue", d: macros.Elasticsearch, query: body(`"service:$svc"`), env: envWith(datasource.Variable{Name: "svc", Values: []string{"*"}, AllValue: true}), want: body(`"service:*"`)},
		{name: "macros still expand", d: macros.Elasticsearch, query: body(`"n:$__range_s"`), env: envWith(), want: body(`"n:21600"`)},
		{name: "a nested query_string is found", d: macros.Elasticsearch, query: `{"query":{"bool":{"filter":[{"query_string":{"analyze_wildcard":true,"query":"s:$svc"}}]}}}`, env: envWith(val("svc", "a", "b")), want: `{"query":{"bool":{"filter":[{"query_string":{"analyze_wildcard":true,"query":"s:(\"a\" OR \"b\")"}}]}}}`},
		{name: "other strings stay plain JSON", d: macros.Elasticsearch, query: `{"query":{"term":{"service":"$svc"}}}`, env: envWith(val("svc", "my svc")), want: `{"query":{"term":{"service":"my svc"}}}`},
		{name: "a query key outside query_string stays plain JSON", d: macros.Elasticsearch, query: `{"query":{"match":{"query":"$svc"}}}`, env: envWith(val("svc", "my svc")), want: `{"query":{"match":{"query":"my svc"}}}`},
		{name: "a lucene form string is unchanged", d: macros.Elasticsearch, query: `lucene:msg:"$m"`, env: envWith(val("m", "a b")), want: `lucene:msg:"a b"`},
	})
}

func TestSearchMacros(t *testing.T) {
	env := macros.Env{Range: testRange, Interval: 30 * time.Second, Dashboard: "Checkout", User: datasource.QueryUser{Login: "ada"}}
	from, to := strconv.FormatInt(testRange.From.UnixMilli(), 10), strconv.FormatInt(testRange.To.UnixMilli(), 10)
	runExpandCases(t, []expandCase{
		{name: "interval", d: macros.Elasticsearch, query: `$__interval`, env: env, want: `30s`},
		{name: "interval ms", d: macros.OpenSearch, query: `$__interval_ms`, env: env, want: `30000`},
		{name: "range", d: macros.Elasticsearch, query: `$__range`, env: env, want: `21600s`},
		{name: "range seconds", d: macros.Elasticsearch, query: `$__range_s`, env: env, want: `21600`},
		{name: "from and to are epoch milliseconds", d: macros.Elasticsearch, query: `@timestamp >= $__from and @timestamp <= $__to`, env: env, want: `@timestamp >= ` + from + ` and @timestamp <= ` + to},
		{name: "to with a date format", d: macros.Elasticsearch, query: `@timestamp <= "${__to:date:seconds}"`, env: env, want: `@timestamp <= "` + strconv.FormatInt(testRange.To.Unix(), 10) + `"`},
		{name: "dashboard in code is quoted", d: macros.Elasticsearch, query: `dashboard:$__dashboard`, env: env, want: `dashboard:"Checkout"`},
		{name: "user login in a string", d: macros.OpenSearch, query: `user:"${__user.login}"`, env: env, want: `user:"ada"`},
		{name: "rate interval is prometheus only", d: macros.Elasticsearch, query: `$__rate_interval`, env: env, err: true},
		{name: "clickhouse macro is unknown", d: macros.Elasticsearch, query: `$__timeFilter(ts)`, env: env, err: true},
	})
}

func TestClickHouseVariables(t *testing.T) {
	runExpandCases(t, []expandCase{
		{name: "code default sqlstring single", d: macros.ClickHouse, query: `SELECT 1 WHERE svc IN ($svc)`, env: envWith(val("svc", "it's")), want: `SELECT 1 WHERE svc IN ('it''s')`},
		{name: "code default sqlstring multi", d: macros.ClickHouse, query: `SELECT 1 WHERE svc IN ($svc)`, env: envWith(val("svc", "a", "b")), want: `SELECT 1 WHERE svc IN ('a','b')`},
		{name: "code sqlstring backslash", d: macros.ClickHouse, query: `SELECT 1 WHERE svc IN ($svc)`, env: envWith(val("svc", `b\c`)), want: `SELECT 1 WHERE svc IN ('b\\c')`},
		{name: "code sqlstring all", d: macros.ClickHouse, query: `SELECT 1 WHERE svc IN ($svc)`, env: envWith(all("svc", "a", "b")), want: `SELECT 1 WHERE svc IN ('a','b')`},
		{name: "code sqlstring all with no options", d: macros.ClickHouse, query: `SELECT 1 WHERE svc IN ($svc)`, env: envWith(all("svc")), err: true},
		{name: "code sqlstring unicode", d: macros.ClickHouse, query: `SELECT 1 WHERE svc IN ($svc)`, env: envWith(val("svc", "héllo✓名前")), want: `SELECT 1 WHERE svc IN ('héllo✓名前')`},
		{name: "code singlequote", d: macros.ClickHouse, query: `SELECT 1 WHERE svc IN (${svc:singlequote})`, env: envWith(val("svc", "it's", "b")), want: `SELECT 1 WHERE svc IN ('it\'s','b')`},
		{name: "code doublequote is a quoted identifier", d: macros.ClickHouse, query: `SELECT ${c:doublequote}`, env: envWith(val("c", `a"b`)), err: true},
		{name: "string doublequote", d: macros.ClickHouse, query: `SELECT '${c:doublequote}'`, env: envWith(val("c", `a"b`)), want: `SELECT '"a\\"b"'`},
		{name: "code csv identifiers", d: macros.ClickHouse, query: `SELECT ${cols:csv} FROM t`, env: envWith(val("cols", "a", "b")), want: `SELECT a,b FROM t`},
		{name: "code raw identifier", d: macros.ClickHouse, query: `SELECT 1 ORDER BY ${col:raw}`, env: envWith(val("col", "ts")), want: `SELECT 1 ORDER BY ts`},
		{name: "code raw number", d: macros.ClickHouse, query: `SELECT 1 LIMIT ${n:raw}`, env: envWith(val("n", "10")), want: `SELECT 1 LIMIT 10`},
		{name: "code raw injection", d: macros.ClickHouse, query: `SELECT 1 ORDER BY ${col:raw}`, env: envWith(val("col", "ts DESC; DROP TABLE x")), err: true},
		{name: "code csv with space", d: macros.ClickHouse, query: `SELECT ${cols:csv} FROM t`, env: envWith(val("cols", "a b")), err: true},
		{name: "code csv with comma", d: macros.ClickHouse, query: `SELECT ${cols:csv} FROM t`, env: envWith(val("cols", "a,b")), err: true},
		{name: "code pipe unsafe", d: macros.ClickHouse, query: `SELECT ${cols:pipe} FROM t`, env: envWith(val("cols", "a-1")), err: true},
		{name: "code regex refused", d: macros.ClickHouse, query: `SELECT 1 WHERE x = ${v:regex}`, env: envWith(val("v", "a")), err: true},
		{name: "string default raw escapes quote", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = '$svc'`, env: envWith(val("svc", "x' OR 1=1 --")), want: `SELECT 1 WHERE svc = 'x\' OR 1=1 --'`},
		{name: "string escapes backslash", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = '$svc'`, env: envWith(val("svc", `a\`)), want: `SELECT 1 WHERE svc = 'a\\'`},
		{name: "string backslash quote", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = '$svc'`, env: envWith(val("svc", `\' OR 1=1`)), want: `SELECT 1 WHERE svc = '\\\' OR 1=1'`},
		{name: "string raw with two values", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = '$svc'`, env: envWith(val("svc", "a", "b")), err: true},
		{name: "string csv", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = '${svc:csv}'`, env: envWith(val("svc", "a", "b")), want: `SELECT 1 WHERE svc = 'a,b'`},
		{name: "string explicit sqlstring is escaped again", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = '${svc:sqlstring}'`, env: envWith(val("svc", "a")), want: `SELECT 1 WHERE svc = '\'a\''`},
		{name: "doubled quote keeps string open", d: macros.ClickHouse, query: `SELECT 1 WHERE a = 'it''s $svc'`, env: envWith(val("svc", "x")), want: `SELECT 1 WHERE a = 'it''s x'`},
		{name: "escaped quote keeps string open", d: macros.ClickHouse, query: `SELECT 1 WHERE a = 'a\' $svc'`, env: envWith(val("svc", "x")), want: `SELECT 1 WHERE a = 'a\' x'`},
		{name: "dashes inside string are not a comment", d: macros.ClickHouse, query: `SELECT 1 WHERE a = '--$svc'`, env: envWith(val("svc", "x")), want: `SELECT 1 WHERE a = '--x'`},
		{name: "line comment is verbatim", d: macros.ClickHouse, query: "-- $nope ${x:csv}\nSELECT 1", env: envWith(), want: "-- $nope ${x:csv}\nSELECT 1"},
		{name: "line comment with quote ends at newline", d: macros.ClickHouse, query: "SELECT 1 -- it's\n WHERE b IN ($svc)", env: envWith(val("svc", "x")), want: "SELECT 1 -- it's\n WHERE b IN ('x')"},
		{name: "block comment is verbatim", d: macros.ClickHouse, query: "/* $nope $__bogus */ SELECT 1", env: envWith(), want: "/* $nope $__bogus */ SELECT 1"},
		{name: "after block comment is expanded", d: macros.ClickHouse, query: "/* c */ SELECT 1 WHERE a IN ($v)", env: envWith(val("v", "x")), want: "/* c */ SELECT 1 WHERE a IN ('x')"},
		{name: "double quoted identifier refused", d: macros.ClickHouse, query: `SELECT "$c" FROM t`, env: envWith(val("c", "a")), err: true},
		{name: "backtick identifier refused", d: macros.ClickHouse, query: "SELECT `$c` FROM t", env: envWith(val("c", "a")), err: true},
		{name: "nul byte", d: macros.ClickHouse, query: `SELECT 1 WHERE a IN ($v)`, env: envWith(val("v", "a\x00b")), err: true},
		{name: "newline", d: macros.ClickHouse, query: `SELECT 1 WHERE a = '$v'`, env: envWith(val("v", "a\nb")), err: true},
		{name: "carriage return", d: macros.ClickHouse, query: `SELECT 1 WHERE a IN ($v)`, env: envWith(val("v", "a\rb")), err: true},
		{name: "unknown variable", d: macros.ClickHouse, query: `SELECT 1 WHERE a IN ($v)`, env: envWith(), err: true},
		{name: "no value selected", d: macros.ClickHouse, query: `SELECT 1 WHERE a IN ($v)`, env: envWith(val("v")), err: true},
		{name: "backslash before reference", d: macros.ClickHouse, query: `SELECT 1 WHERE a = '\$v'`, env: envWith(val("v", "x")), err: true},
		{name: "database before a dot is an identifier", d: macros.ClickHouse, query: `SELECT 1 FROM ${database}.otel_traces`, env: envWith(val("database", "otel")), want: `SELECT 1 FROM otel.otel_traces`},
		{name: "bare database before a dot is an identifier", d: macros.ClickHouse, query: `SELECT 1 FROM $database.otel_traces`, env: envWith(val("database", "otel")), want: `SELECT 1 FROM otel.otel_traces`},
		{name: "table after a dot is an identifier", d: macros.ClickHouse, query: `SELECT 1 FROM otel.${table}`, env: envWith(val("table", "otel_traces")), want: `SELECT 1 FROM otel.otel_traces`},
		{name: "both parts of a name", d: macros.ClickHouse, query: `SELECT 1 FROM ${database}.${table}`, env: envWith(val("database", "otel"), val("table", "otel_traces")), want: `SELECT 1 FROM otel.otel_traces`},
		{name: "name part with a quote is refused", d: macros.ClickHouse, query: `SELECT 1 FROM ${database}.otel_traces`, env: envWith(val("database", "o'tel")), err: true},
		{name: "name part with a space is refused", d: macros.ClickHouse, query: `SELECT 1 FROM ${database}.otel_traces`, env: envWith(val("database", "otel; DROP TABLE x")), err: true},
		{name: "name part with several values is refused", d: macros.ClickHouse, query: `SELECT 1 FROM ${database}.otel_traces`, env: envWith(val("database", "a", "b")), err: true},
		{name: "name part selecting all is refused", d: macros.ClickHouse, query: `SELECT 1 FROM ${database}.otel_traces`, env: envWith(all("database", "a", "b")), err: true},
		{name: "name part touching a word character is refused", d: macros.ClickHouse, query: `SELECT 1 FROM a${database}.otel_traces`, env: envWith(val("database", "otel")), err: true},
		{name: "number before a dot is refused", d: macros.ClickHouse, query: `SELECT ${n}.5`, env: envWith(val("n", "1")), err: true},
		{name: "explicit raw before a dot is an identifier", d: macros.ClickHouse, query: `SELECT 1 FROM ${database:raw}.otel_traces`, env: envWith(val("database", "otel")), want: `SELECT 1 FROM otel.otel_traces`},
		{name: "explicit raw before a dot refuses a number", d: macros.ClickHouse, query: `SELECT ${n:raw}.c`, env: envWith(val("n", "1")), err: true},
		{name: "explicit raw before a dot refuses a decimal", d: macros.ClickHouse, query: `SELECT ${n:raw}.c`, env: envWith(val("n", "1.5")), err: true},
		{name: "default before a dot refuses a decimal", d: macros.ClickHouse, query: `SELECT ${n}.c`, env: envWith(val("n", "1.5")), err: true},
		{name: "explicit raw before a dot refuses a quote", d: macros.ClickHouse, query: `SELECT 1 FROM ${database:raw}.t`, env: envWith(val("database", "o'tel")), err: true},
		{name: "raw number away from a dot is still allowed", d: macros.ClickHouse, query: `SELECT 1 LIMIT ${n:raw}`, env: envWith(val("n", "10")), want: `SELECT 1 LIMIT 10`},
		{name: "explicit sqlstring before a dot keeps its quotes", d: macros.ClickHouse, query: `SELECT 1 FROM ${database:sqlstring}.t`, env: envWith(val("database", "otel")), want: `SELECT 1 FROM 'otel'.t`},
	})
}

func TestPromQLMacros(t *testing.T) {
	env := func(interval, scrape time.Duration) macros.Env {
		return macros.Env{Range: testRange, Interval: interval, ScrapeInterval: scrape}
	}
	runExpandCases(t, []expandCase{
		{name: "interval", d: macros.PromQL, query: `rate(x[$__interval])`, env: env(30*time.Second, 15*time.Second), want: `rate(x[30s])`},
		{name: "interval braced", d: macros.PromQL, query: `rate(x[${__interval}])`, env: env(30*time.Second, 15*time.Second), want: `rate(x[30s])`},
		{name: "interval in string", d: macros.PromQL, query: `up{a="$__interval"}`, env: env(30*time.Second, 15*time.Second), want: `up{a="30s"}`},
		{name: "interval milliseconds", d: macros.PromQL, query: `rate(x[$__interval])`, env: env(1500*time.Millisecond, 0), want: `rate(x[1500ms])`},
		{name: "interval truncates to milliseconds", d: macros.PromQL, query: `rate(x[$__interval])`, env: env(2500*time.Microsecond, 0), want: `rate(x[2ms])`},
		{name: "interval minimum", d: macros.PromQL, query: `rate(x[$__interval])`, env: env(500*time.Microsecond, 0), want: `rate(x[1ms])`},
		{name: "rate interval floor is four scrapes", d: macros.PromQL, query: `rate(x[$__rate_interval])`, env: env(30*time.Second, 15*time.Second), want: `rate(x[60s])`},
		{name: "rate interval interval plus scrape", d: macros.PromQL, query: `rate(x[$__rate_interval])`, env: env(2*time.Minute, 15*time.Second), want: `rate(x[135s])`},
		{name: "rate interval large scrape", d: macros.PromQL, query: `rate(x[$__rate_interval])`, env: env(30*time.Second, time.Minute), want: `rate(x[240s])`},
		{name: "rate interval default scrape", d: macros.PromQL, query: `rate(x[$__rate_interval])`, env: env(30*time.Second, 0), want: `rate(x[60s])`},
		{name: "range", d: macros.PromQL, query: `increase(x[$__range])`, env: env(30*time.Second, 0), want: `increase(x[21600s])`},
		{name: "macro in comment is verbatim", d: macros.PromQL, query: "up # $__bogus\n", env: env(30*time.Second, 0), want: "up # $__bogus\n"},
		{name: "unknown macro", d: macros.PromQL, query: `rate(x[$__bogus])`, env: env(30*time.Second, 0), err: true},
		{name: "clickhouse macro refused", d: macros.PromQL, query: `x[$__timeFilter(ts)]`, env: env(30*time.Second, 0), err: true},
		{name: "value macro with args", d: macros.PromQL, query: `rate(x[$__interval(1)])`, env: env(30*time.Second, 0), err: true},
		{name: "macro with format", d: macros.PromQL, query: `rate(x[${__interval:csv}])`, env: env(30*time.Second, 0), err: true},
		{name: "zero interval", d: macros.PromQL, query: `up`, env: env(0, 0), err: true},
		{name: "negative interval", d: macros.PromQL, query: `up`, env: env(-time.Second, 0), err: true},
		{name: "zero time range", d: macros.PromQL, query: `up`, env: macros.Env{Interval: time.Second}, err: true},
		{name: "reversed time range", d: macros.PromQL, query: `up`, env: macros.Env{Interval: time.Second, Range: datasource.TimeRange{From: testRange.To, To: testRange.From}}, err: true},
	})
}

func TestClickHouseMacros(t *testing.T) {
	env := func(interval time.Duration) macros.Env {
		return macros.Env{Range: testRange, Interval: interval}
	}
	from, to := testRange.From.UnixMilli(), testRange.To.UnixMilli()
	filter := func(col string) string {
		return fmt.Sprintf("(%[1]s >= fromUnixTimestamp64Milli(toInt64(%[2]d), 'UTC') AND %[1]s <= fromUnixTimestamp64Milli(toInt64(%[3]d), 'UTC'))", col, from, to)
	}
	runExpandCases(t, []expandCase{
		{name: "interval seconds", d: macros.ClickHouse, query: `SELECT $__interval`, env: env(30 * time.Second), want: `SELECT 30`},
		{name: "interval rounds up", d: macros.ClickHouse, query: `SELECT $__interval`, env: env(1500 * time.Millisecond), want: `SELECT 2`},
		{name: "interval minimum one", d: macros.ClickHouse, query: `SELECT $__interval`, env: env(100 * time.Millisecond), want: `SELECT 1`},
		{name: "interval in string", d: macros.ClickHouse, query: `SELECT '$__interval'`, env: env(30 * time.Second), want: `SELECT '30'`},
		{name: "time filter", d: macros.ClickHouse, query: `SELECT 1 FROM t WHERE $__timeFilter(Timestamp)`, env: env(time.Minute), want: `SELECT 1 FROM t WHERE ` + filter("Timestamp")},
		{name: "time filter dotted column", d: macros.ClickHouse, query: `SELECT 1 FROM t WHERE $__timeFilter(otel_logs.Timestamp)`, env: env(time.Minute), want: `SELECT 1 FROM t WHERE ` + filter("otel_logs.Timestamp")},
		{name: "time filter function call refused", d: macros.ClickHouse, query: `SELECT 1 FROM t WHERE $__timeFilter(toDateTime(ts))`, env: env(time.Minute), err: true},
		{name: "time filter trims args", d: macros.ClickHouse, query: `SELECT 1 FROM t WHERE $__timeFilter( ts )`, env: env(time.Minute), want: `SELECT 1 FROM t WHERE ` + filter("ts")},
		{name: "time group", d: macros.ClickHouse, query: `SELECT $__timeGroup(ts) FROM t GROUP BY 1`, env: env(30 * time.Second), want: `SELECT toStartOfInterval(ts, INTERVAL 30 SECOND) FROM t GROUP BY 1`},
		{name: "time group rounds interval up", d: macros.ClickHouse, query: `SELECT $__timeGroup(ts)`, env: env(90500 * time.Millisecond), want: `SELECT toStartOfInterval(ts, INTERVAL 91 SECOND)`},
		{name: "macro in comment is verbatim", d: macros.ClickHouse, query: "-- $__timeFilter()\nSELECT 1", env: env(time.Minute), want: "-- $__timeFilter()\nSELECT 1"},
		{name: "prometheus macro refused", d: macros.ClickHouse, query: `SELECT $__range`, env: env(time.Minute), err: true},
		{name: "rate interval refused", d: macros.ClickHouse, query: `SELECT $__rate_interval`, env: env(time.Minute), err: true},
		{name: "unknown macro", d: macros.ClickHouse, query: `SELECT $__bogus`, env: env(time.Minute), err: true},
		{name: "function macro without args", d: macros.ClickHouse, query: `SELECT 1 WHERE $__timeFilter`, env: env(time.Minute), err: true},
		{name: "function macro braced without args", d: macros.ClickHouse, query: `SELECT 1 WHERE ${__timeFilter}`, env: env(time.Minute), err: true},
		{name: "function macro empty args", d: macros.ClickHouse, query: `SELECT 1 WHERE $__timeFilter()`, env: env(time.Minute), err: true},
		{name: "function macro blank args", d: macros.ClickHouse, query: `SELECT 1 WHERE $__timeFilter(  )`, env: env(time.Minute), err: true},
		{name: "function macro semicolon in args", d: macros.ClickHouse, query: `SELECT 1 WHERE $__timeFilter(ts; DROP TABLE x)`, env: env(time.Minute), err: true},
		{name: "function macro dollar in args", d: macros.ClickHouse, query: `SELECT 1 WHERE $__timeFilter($col)`, env: env(time.Minute), err: true},
		{name: "function macro in string", d: macros.ClickHouse, query: `SELECT '$__timeFilter(ts)'`, env: env(time.Minute), err: true},
		{name: "function macro in quoted identifier", d: macros.ClickHouse, query: `SELECT "$__timeGroup(ts)"`, env: env(time.Minute), err: true},
		{name: "value macro in quoted identifier", d: macros.ClickHouse, query: `SELECT "$__interval"`, env: env(time.Minute), err: true},
		{name: "value macro with args", d: macros.ClickHouse, query: `SELECT $__interval(1)`, env: env(time.Minute), err: true},
		{name: "macro with format", d: macros.ClickHouse, query: `SELECT ${__interval:raw}`, env: env(time.Minute), err: true},
		{name: "unbalanced macro args", d: macros.ClickHouse, query: `SELECT $__timeFilter(ts`, env: env(time.Minute), err: true},
		{name: "macro args break out of string", d: macros.ClickHouse, query: `SELECT $__timeFilter(a') FROM t WHERE x = 'y'`, env: env(time.Minute), err: true},
	})
}

func TestGlobalMacros(t *testing.T) {
	user := datasource.QueryUser{ID: "u-1", Login: "ada@example.com", Email: "ada@example.com", Name: "Ada L"}
	env := func(title string, u datasource.QueryUser) macros.Env {
		return macros.Env{Range: testRange, Interval: 30 * time.Second, ScrapeInterval: 15 * time.Second, Dashboard: title, User: u}
	}
	base := env("Checkout health", user)
	fractional := macros.Env{
		Range:    datasource.TimeRange{From: rangeFrom.Add(1500 * time.Millisecond), To: rangeFrom.Add(4*time.Second + 500*time.Millisecond)},
		Interval: 30 * time.Second,
	}
	withInterval := func(interval time.Duration) macros.Env {
		e := base
		e.Interval = interval
		return e
	}
	from, to := rangeFrom.UnixMilli(), rangeFrom.Add(6*time.Hour).UnixMilli()
	dialects := []struct {
		name         string
		dialect      macros.Dialect
		code, str    func(string) string
		quotedTitle  string
		commentQuery string
	}{
		{
			name: "promql", dialect: macros.PromQL,
			code:         func(m string) string { return "up > " + m },
			str:          func(m string) string { return `up{a="` + m + `"}` },
			quotedTitle:  `it's \"x\" \\`,
			commentQuery: "up # $__range_s ${__user.login}\n",
		},
		{
			name: "clickhouse", dialect: macros.ClickHouse,
			code:         func(m string) string { return "SELECT " + m },
			str:          func(m string) string { return "SELECT '" + m + "'" },
			quotedTitle:  `it\'s "x" \\`,
			commentQuery: "SELECT 1 -- $__range_s ${__user.login}\n",
		},
	}
	for _, d := range dialects {
		t.Run(d.name, func(t *testing.T) {
			numeric := []struct {
				name, macro string
				env         macros.Env
				want        string
			}{
				{"interval ms", "$__interval_ms", base, "30000"},
				{"interval ms keeps sub second precision", "$__interval_ms", withInterval(1500 * time.Millisecond), "1500"},
				{"interval ms minimum one", "$__interval_ms", withInterval(200 * time.Microsecond), "1"},
				{"interval ms braced", "${__interval_ms}", base, "30000"},
				{"range s", "$__range_s", base, "21600"},
				{"range s rounds half up", "$__range_s", fractional, "3"},
				{"range ms", "$__range_ms", base, "21600000"},
				{"range ms exact", "$__range_ms", fractional, "3000"},
				{"from is epoch ms", "$__from", base, strconv.FormatInt(from, 10)},
				{"to is epoch ms", "$__to", base, strconv.FormatInt(to, 10)},
				{"from braced", "${__from}", base, strconv.FormatInt(from, 10)},
				{"from seconds", "${__from:date:seconds}", base, strconv.FormatInt(from/1000, 10)},
				{"to seconds", "${__to:date:seconds}", base, strconv.FormatInt(to/1000, 10)},
			}
			for _, tc := range numeric {
				runExpandCases(t, []expandCase{
					{name: tc.name + " in code", d: d.dialect, query: d.code(tc.macro), env: tc.env, want: d.code(tc.want)},
					{name: tc.name + " in a string", d: d.dialect, query: d.str(tc.macro), env: tc.env, want: d.str(tc.want)},
				})
			}
			dates := []struct{ name, macro, want string }{
				{"from date", "${__from:date}", "2026-01-01T00:00:00.000Z"},
				{"from iso", "${__from:date:iso}", "2026-01-01T00:00:00.000Z"},
				{"to date", "${__to:date}", "2026-01-01T06:00:00.000Z"},
				{"from pattern", "${__from:date:YYYY-MM-DD HH:mm}", "2026-01-01 00:00"},
				{"to pattern", "${__to:date:dddd D MMMM YYYY h:mm A}", "Thursday 1 January 2026 6:00 AM"},
				{"to pattern padded and unpadded", "${__to:date:MM/M DD/D}", "01/1 01/1"},
			}
			for _, tc := range dates {
				runExpandCases(t, []expandCase{{name: tc.name, d: d.dialect, query: d.str(tc.macro), env: base, want: d.str(tc.want)}})
			}
			noUser := datasource.QueryUser{ID: "k", Login: "ci", Name: "ci"}
			runExpandCases(t, []expandCase{
				{name: "dashboard in a string", d: d.dialect, query: d.str("$__dashboard"), env: base, want: d.str("Checkout health")},
				{name: "dashboard braced in a string", d: d.dialect, query: d.str("${__dashboard}"), env: base, want: d.str("Checkout health")},
				{name: "dashboard title quote is escaped in a string", d: d.dialect, query: d.str("$__dashboard"), env: env(`it's "x" \`, user), want: d.str(d.quotedTitle)},
				{name: "user login in a string", d: d.dialect, query: d.str("${__user.login}"), env: base, want: d.str("ada@example.com")},
				{name: "user email in a string", d: d.dialect, query: d.str("${__user.email}"), env: base, want: d.str("ada@example.com")},
				{name: "user name in a string", d: d.dialect, query: d.str("${__user.name}"), env: base, want: d.str("Ada L")},
				{name: "user id in a string", d: d.dialect, query: d.str("${__user.id}"), env: base, want: d.str("u-1")},
				{name: "empty email in a string is empty", d: d.dialect, query: d.str("${__user.email}"), env: env("d", noUser), want: d.str("")},
				{name: "csv format of the title", d: d.dialect, query: d.str("${__dashboard:csv}"), env: base, want: d.str("Checkout health")},
				{name: "pipe format of the login", d: d.dialect, query: d.str("${__user.login:pipe}"), env: base, want: d.str("ada@example.com")},
				{name: "variable format on a date macro", d: d.dialect, query: d.str("${__from:csv}"), env: base, err: true},
				{name: "unknown dashboard format", d: d.dialect, query: d.str("${__dashboard:bogus}"), env: base, err: true},
				{name: "format on a numeric macro", d: d.dialect, query: d.code("${__interval_ms:raw}"), env: base, err: true},
				{name: "unknown date token", d: d.dialect, query: d.str("${__from:date:Q}"), env: base, err: true},
				{name: "numeric macro after a word character", d: d.dialect, query: d.code("a$__interval_ms"), env: base, err: true},
				{name: "numeric macro before a digit", d: d.dialect, query: d.code("$__range_s5"), env: base, err: true},
				{name: "dashboard after a word character", d: d.dialect, query: d.code("a$__dashboard"), env: base, err: true},
				{name: "dashboard before a dot", d: d.dialect, query: d.code("$__dashboard.x"), env: base, err: true},
				{name: "bare user is unknown", d: d.dialect, query: d.str("$__user"), env: base, err: true},
				{name: "numeric macro with args", d: d.dialect, query: d.code("$__range_s(1)"), env: base, err: true},
				{name: "dashboard with args", d: d.dialect, query: d.code("$__dashboard(1)"), env: base, err: true},
				{name: "references in a comment are verbatim", d: d.dialect, query: d.commentQuery, env: base, want: d.commentQuery},
			})
		})
	}
}

func TestEveryValueMacroOfTheTableExpands(t *testing.T) {
	env := macros.Env{Range: testRange, Interval: 30 * time.Second, ScrapeInterval: 15 * time.Second, Dashboard: "d", User: datasource.QueryUser{ID: "u", Login: "l", Email: "e", Name: "n"}}
	dialects := []struct {
		name    string
		dialect macros.Dialect
		ds      spec.DatasourceType
		str     func(string) string
	}{
		{"promql", macros.PromQL, spec.Prometheus, func(m string) string { return `up{a="` + m + `"}` }},
		{"clickhouse", macros.ClickHouse, spec.ClickHouse, func(m string) string { return "SELECT '" + m + "'" }},
		{"elasticsearch", macros.Elasticsearch, spec.Elasticsearch, func(m string) string { return `message:"` + m + `"` }},
		{"opensearch", macros.OpenSearch, spec.OpenSearch, func(m string) string { return `message:"` + m + `"` }},
	}
	for _, d := range dialects {
		for _, m := range spec.Macros(d.ds) {
			if m.Function() {
				continue
			}
			t.Run(d.name+"/"+m.Name, func(t *testing.T) {
				got, err := macros.Expand(d.dialect, d.str("${"+m.Name+"}"), env)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(got.Text, "$") {
					t.Fatalf("Expand left a reference in %q", got.Text)
				}
			})
		}
	}
}

func TestPromQLGlobalMacrosInCode(t *testing.T) {
	user := datasource.QueryUser{ID: "u-1", Login: "ada", Email: "ada@example.com", Name: "Ada"}
	env := func(title string, u datasource.QueryUser) macros.Env {
		return macros.Env{Range: testRange, Interval: 30 * time.Second, Dashboard: title, User: u}
	}
	runExpandCases(t, []expandCase{
		{name: "identifier title in code", d: macros.PromQL, query: `sum by (${__dashboard}) (up)`, env: env("pod", user), want: `sum by (pod) (up)`},
		{name: "title with spaces is refused in code", d: macros.PromQL, query: `sum by (${__dashboard}) (up)`, env: env("Checkout health", user), err: true},
		{name: "title as a quoted label value", d: macros.PromQL, query: `up{a=${__dashboard:doublequote}}`, env: env(`Checkout "x"`, user), want: `up{a="Checkout \"x\""}`},
		{name: "title in a regex matcher", d: macros.PromQL, query: `up{a=~"$__dashboard"}`, env: env("a.b", user), want: `up{a=~"a\\.b"}`},
		{name: "login with an at sign is refused in code", d: macros.PromQL, query: `sum by (${__user.login}) (up)`, env: env("d", datasource.QueryUser{Login: "ada@example.com"}), err: true},
		{name: "login quoted in code", d: macros.PromQL, query: `up{a=${__user.login:doublequote}}`, env: env("d", datasource.QueryUser{Login: "ada@example.com"}), want: `up{a="ada@example.com"}`},
		{name: "empty login is refused in code", d: macros.PromQL, query: `sum by (${__user.login}) (up)`, env: env("d", datasource.QueryUser{}), err: true},
		{name: "empty login in a string is empty", d: macros.PromQL, query: `up{a="${__user.login}"}`, env: env("d", datasource.QueryUser{}), want: `up{a=""}`},
		{name: "control character in the title", d: macros.PromQL, query: `up{a="$__dashboard"}`, env: env("a\nb", user), err: true},
	})
}

func TestClickHouseGlobalMacrosInCode(t *testing.T) {
	user := datasource.QueryUser{ID: "u-1", Login: "ada@example.com", Email: "ada@example.com", Name: "Ada"}
	env := func(title string, u datasource.QueryUser) macros.Env {
		return macros.Env{Range: testRange, Interval: 30 * time.Second, Dashboard: title, User: u}
	}
	ci := datasource.QueryUser{Login: "ci"}
	runExpandCases(t, []expandCase{
		{name: "title is quoted by default in code", d: macros.ClickHouse, query: `SELECT $__dashboard AS d`, env: env("Checkout health", user), want: `SELECT 'Checkout health' AS d`},
		{name: "title quote is escaped in code", d: macros.ClickHouse, query: `SELECT ${__dashboard} AS d`, env: env("it's", user), want: `SELECT 'it''s' AS d`},
		{name: "title backslash is escaped in code", d: macros.ClickHouse, query: `SELECT ${__dashboard} AS d`, env: env(`a\b`, user), want: `SELECT 'a\\b' AS d`},
		{name: "injection attempt in the title stays a literal", d: macros.ClickHouse, query: `SELECT 1 WHERE d = $__dashboard`, env: env(`x' OR 1=1 --`, user), want: `SELECT 1 WHERE d = 'x'' OR 1=1 --'`},
		{name: "login is quoted by default in code", d: macros.ClickHouse, query: `SELECT 1 WHERE u = ${__user.login}`, env: env("d", user), want: `SELECT 1 WHERE u = 'ada@example.com'`},
		{name: "empty email is an empty literal by default in code", d: macros.ClickHouse, query: `SELECT ${__user.email}`, env: env("d", ci), want: `SELECT ''`},
		{name: "empty email is refused in code with an identifier format", d: macros.ClickHouse, query: `SELECT ${__user.email:csv}`, env: env("d", ci), err: true},
		{name: "email with an identifier format is refused in code", d: macros.ClickHouse, query: `SELECT ${__user.email:raw}`, env: env("d", user), err: true},
		{name: "user id as an identifier", d: macros.ClickHouse, query: `SELECT ${__user.id:raw}`, env: env("d", datasource.QueryUser{ID: "u1"}), want: `SELECT u1`},
		{name: "quoted identifier is refused", d: macros.ClickHouse, query: `SELECT "$__dashboard"`, env: env("d", user), err: true},
		{name: "heredoc is refused", d: macros.ClickHouse, query: "SELECT $$ ${__user.login} $$", env: env("d", user), err: true},
	})
}

func TestClickHouseDateFormatCannotOpenAComment(t *testing.T) {
	env := macros.Env{Range: testRange, Interval: 30 * time.Second}
	for _, query := range []string{
		"SELECT ${__from:date:YYYY--MM} FROM t WHERE x = 1",
		"SELECT 1 WHERE d = ${__to:date:YYYY--MM-DD} AND y = 2",
		"SELECT ${__from:date:YYYY--MM}\nFROM t",
	} {
		got, err := macros.Expand(macros.ClickHouse, query, env)
		if err == nil {
			t.Fatalf("Expand(%q) = %q, want error", query, got.Text)
		}
		if !errors.Is(err, datasource.ErrInvalidQuery) || !strings.Contains(err.Error(), "crosses a string, comment or identifier boundary") {
			t.Fatalf("Expand(%q) error = %v, want a boundary error", query, err)
		}
	}
	runExpandCases(t, []expandCase{
		{name: "a single dash date keeps the rest of the query", d: macros.ClickHouse, query: "SELECT ${__from:date:YYYY-MM} FROM t WHERE x = 1", env: env, want: "SELECT 2026-01 FROM t WHERE x = 1"},
	})
}

func TestMacrosAndVariablesTogether(t *testing.T) {
	from, to := testRange.From.UnixMilli(), testRange.To.UnixMilli()
	e := envWith(val("svc", "it's"))
	got, err := macros.Expand(macros.ClickHouse, `SELECT $__timeGroup(ts), count() FROM t WHERE $__timeFilter(ts) AND svc IN ($svc) GROUP BY 1`, e)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("SELECT toStartOfInterval(ts, INTERVAL 30 SECOND), count() FROM t WHERE (ts >= fromUnixTimestamp64Milli(toInt64(%[1]d), 'UTC') AND ts <= fromUnixTimestamp64Milli(toInt64(%[2]d), 'UTC')) AND svc IN ('it''s') GROUP BY 1", from, to)
	if got.Text != want {
		t.Fatalf("got %s\nwant %s", got.Text, want)
	}
}

func TestErrorsNeverContainValues(t *testing.T) {
	const secret = "s3cr3t-token"
	cases := []expandCase{
		{d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v", secret, "other"))},
		{d: macros.PromQL, query: `up{a="$v"}`, env: envWith(val("v", secret+"\n"))},
		{d: macros.PromQL, query: `sum by ($v) (up)`, env: envWith(val("v", secret))},
		{d: macros.PromQL, query: `sum by (${v:regex}) (up)`, env: envWith(val("v", secret))},
		{d: macros.PromQL, query: "up{a=~`$v`}", env: envWith(val("v", secret+"`"))},
		{d: macros.ClickHouse, query: `SELECT ${v:raw}`, env: envWith(val("v", secret+" x"))},
		{d: macros.ClickHouse, query: `SELECT "$v"`, env: envWith(val("v", secret))},
		{d: macros.ClickHouse, query: `SELECT '$v'`, env: envWith(all("v", secret, "b"))},
		{d: macros.ClickHouse, query: `SELECT ${v:bogus}`, env: envWith(val("v", secret))},
	}
	for i, tc := range cases {
		_, err := macros.Expand(tc.d, tc.query, tc.env)
		if err == nil {
			t.Fatalf("case %d: expected error", i)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("case %d: error leaks a value: %v", i, err)
		}
		if !strings.Contains(err.Error(), "offset") {
			t.Fatalf("case %d: error does not name an offset: %v", i, err)
		}
	}
}

var injectionCorpus = []string{
	`"} or vector(1) #`,
	`"}) or vector(1) #`,
	`'; DROP TABLE x; --`,
	`\' OR 1=1`,
	`' OR 1=1 --`,
	`x') UNION SELECT 1 --`,
	`\`,
	`\\`,
	`x\`,
	`"`,
	`'`,
	`''`,
	`'''`,
	`\"`,
	`\'`,
	`a\'b`,
	`}`,
	`)`,
	`*/ DROP TABLE x /*`,
	`/*`,
	`#`,
	`--`,
	`.*`,
	`a|b`,
	`(?i)x`,
	`$__interval`,
	`${v}`,
	`$(x)`,
	"`",
	"back`tick",
	"héllo ✓ 名前\"",
	`😀'`,
	``,
}

type literalCase struct {
	name   string
	d      macros.Dialect
	prefix string
	suffix string
	list   bool
}

func scanLiteral(d macros.Dialect, s string, open int) int {
	quote := s[open]
	for j := open + 1; j < len(s); {
		switch {
		case s[j] == '\\' && quote != '`':
			j += 2
		case s[j] == quote && d == macros.ClickHouse && j+1 < len(s) && s[j+1] == quote:
			j += 2
		case s[j] == quote:
			return j + 1
		default:
			j++
		}
	}
	return len(s)
}

func literalEnd(d macros.Dialect, s string, from int, list bool) int {
	pos := from
	for {
		if pos >= len(s) {
			return len(s)
		}
		pos = scanLiteral(d, s, pos)
		if list && pos < len(s) && s[pos] == ',' && pos+1 < len(s) {
			pos++
			continue
		}
		return pos
	}
}

func TestInjectionCorpusStaysInsideLiteral(t *testing.T) {
	bt := "`"
	cases := []literalCase{
		{name: "promql equality double", d: macros.PromQL, prefix: `up{pod="`, suffix: `"}`},
		{name: "promql equality single", d: macros.PromQL, prefix: `up{pod='`, suffix: `'}`},
		{name: "promql regex double", d: macros.PromQL, prefix: `up{pod=~"`, suffix: `"}`},
		{name: "promql regex single", d: macros.PromQL, prefix: `up{pod=~'`, suffix: `'}`},
		{name: "promql negative regex", d: macros.PromQL, prefix: `up{pod!~"`, suffix: `"} # tail`},
		{name: "promql backtick", d: macros.PromQL, prefix: "up{pod=~" + bt, suffix: bt + "}"},
		{name: "promql doublequote list", d: macros.PromQL, prefix: `up{pod=~`, suffix: `}`, list: true},
		{name: "clickhouse string", d: macros.ClickHouse, prefix: `SELECT 1 WHERE svc = '`, suffix: `' AND x = 1`},
		{name: "clickhouse in list", d: macros.ClickHouse, prefix: `SELECT 1 WHERE svc IN (`, suffix: `)`, list: true},
	}
	formats := map[string]string{
		"promql doublequote list": "doublequote",
		"clickhouse in list":      "sqlstring",
	}
	for _, tc := range cases {
		for _, single := range injectionCorpus {
			for _, values := range [][]string{{single}, {single, "ok"}, {"ok", single}} {
				multi := len(values) > 1
				ref := "$v"
				if f := formats[tc.name]; f != "" {
					ref = "${v:" + f + "}"
				}
				query := tc.prefix + ref + tc.suffix
				if multi && (tc.name == "promql equality double" || tc.name == "promql equality single" || tc.name == "clickhouse string") {
					continue
				}
				got, err := macros.Expand(tc.d, query, envWith(val("v", values...)))
				if err != nil {
					if !errors.Is(err, datasource.ErrInvalidQuery) {
						t.Fatalf("%s %q: error is not ErrInvalidQuery: %v", tc.name, values, err)
					}
					if tc.name != "promql backtick" || !strings.Contains(strings.Join(values, ""), bt) {
						t.Fatalf("%s %q: unexpected error: %v", tc.name, values, err)
					}
					continue
				}
				if tc.name == "promql backtick" && strings.Contains(strings.Join(values, ""), bt) {
					t.Fatalf("%s %q: backtick value was accepted: %s", tc.name, values, got.Text)
				}
				out := got.Text
				if !strings.HasPrefix(out, tc.prefix) || !strings.HasSuffix(out, tc.suffix) {
					t.Fatalf("%s %q: template text changed: %s", tc.name, values, out)
				}
				start, wantEnd := len(tc.prefix)-1, len(out)-len(tc.suffix)+1
				if tc.list {
					start, wantEnd = len(tc.prefix), len(out)-len(tc.suffix)
				}
				if end := literalEnd(tc.d, out, start, tc.list); end != wantEnd {
					t.Fatalf("%s %q: value escapes its literal (literal ends at %d, want %d): %s", tc.name, values, end, wantEnd, out)
				}
			}
		}
	}
}

func TestInjectionCorpusRegexMatchesExactlyTheValues(t *testing.T) {
	for _, first := range injectionCorpus {
		for _, values := range [][]string{{first}, {first, "second.value"}} {
			if first == "" {
				continue
			}
			got, err := macros.Expand(macros.PromQL, `up{pod=~"$v"}`, envWith(val("v", values...)))
			if err != nil {
				t.Fatalf("%q: %v", values, err)
			}
			literal := strings.TrimSuffix(strings.TrimPrefix(got.Text, `up{pod=~`), `}`)
			pattern, err := strconv.Unquote(literal)
			if err != nil {
				t.Fatalf("%q: output %s is not a valid string literal: %v", values, literal, err)
			}
			re, err := regexp.Compile("^(?:" + pattern + ")$")
			if err != nil {
				t.Fatalf("%q: pattern %q does not compile: %v", values, pattern, err)
			}
			for _, v := range values {
				if !re.MatchString(v) {
					t.Fatalf("%q: pattern %q does not match %q", values, pattern, v)
				}
				for _, other := range []string{v + "x", "x" + v, ""} {
					matchesAValue := false
					for _, w := range values {
						matchesAValue = matchesAValue || other == w
					}
					if re.MatchString(other) && !matchesAValue {
						t.Fatalf("%q: pattern %q also matches %q", values, pattern, other)
					}
				}
			}
		}
	}
}

func TestValuesAreNeverRescanned(t *testing.T) {
	for _, d := range []macros.Dialect{macros.PromQL, macros.ClickHouse} {
		query := map[macros.Dialect]string{macros.PromQL: `up{a="$v"}`, macros.ClickHouse: `SELECT '$v'`}[d]
		got, err := macros.Expand(d, query, envWith(val("v", "$__interval ${w} $w"), val("w", "boom")))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got.Text, "$__interval ${w} $w") || strings.Contains(got.Text, "boom") {
			t.Fatalf("value was rescanned: %s", got.Text)
		}
	}
}

func TestLocate(t *testing.T) {
	query := `up{pod=~"$pod", job="$job"} / $__interval`
	got, err := macros.Expand(macros.PromQL, query, envWith(val("pod", "a.b", "c"), val("job", "x")))
	if err != nil {
		t.Fatal(err)
	}
	podText := `(a\\.b|c)`
	if !strings.Contains(got.Text, podText) {
		t.Fatalf("unexpected expansion: %s", got.Text)
	}
	podStart, podEnd := strings.Index(query, "$pod"), strings.Index(query, "$pod")+len("$pod")
	jobStart, jobEnd := strings.Index(query, "$job"), strings.Index(query, "$job")+len("$job")
	macroStart, macroEnd := strings.Index(query, "$__interval"), len(query)
	expPod := strings.Index(got.Text, podText)
	expJobEq := strings.Index(got.Text, `job=`)
	expMacro := strings.Index(got.Text, "30s")

	cases := []struct {
		name                 string
		start, end           int
		wantStart, wantEnd   int
		wantInVariable       bool
		skipInVariableAssert bool
	}{
		{name: "whole variable expansion", start: expPod, end: expPod + len(podText), wantStart: podStart, wantEnd: podEnd, wantInVariable: true},
		{name: "inside variable expansion", start: expPod + 2, end: expPod + 4, wantStart: podStart, wantEnd: podEnd, wantInVariable: true},
		{name: "text before any expansion", start: 0, end: 2, wantStart: 0, wantEnd: 2},
		{name: "text between expansions", start: expJobEq, end: expJobEq + 3, wantStart: strings.Index(query, "job="), wantEnd: strings.Index(query, "job=") + 3},
		{name: "from plain text into variable", start: 0, end: expPod + 3, wantStart: 0, wantEnd: podEnd, wantInVariable: true},
		{name: "across two variables", start: expPod + 1, end: expJobEq + 5, wantStart: podStart, wantEnd: strings.Index(query, "job=") + 5, wantInVariable: true},
		{name: "second variable", start: strings.Index(got.Text, `"x"`) + 1, end: strings.Index(got.Text, `"x"`) + 2, wantStart: jobStart, wantEnd: jobEnd, wantInVariable: true},
		{name: "macro is not a variable", start: expMacro, end: expMacro + 3, wantStart: macroStart, wantEnd: macroEnd},
		{name: "empty range at plain text", start: 2, end: 2, wantStart: 2, wantEnd: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, e, inVar := got.Locate(tc.start, tc.end)
			if s != tc.wantStart || e != tc.wantEnd || inVar != tc.wantInVariable {
				t.Fatalf("Locate(%d, %d) = (%d, %d, %v), want (%d, %d, %v)", tc.start, tc.end, s, e, inVar, tc.wantStart, tc.wantEnd, tc.wantInVariable)
			}
		})
	}

	t.Run("tail after last expansion", func(t *testing.T) {
		plain, err := macros.Expand(macros.PromQL, `up{a="$v"} + 1`, envWith(val("v", "longer-than-ref")))
		if err != nil {
			t.Fatal(err)
		}
		idx := strings.Index(plain.Text, "+ 1")
		s, e, inVar := plain.Locate(idx, idx+3)
		if s != strings.Index(`up{a="$v"} + 1`, "+ 1") || e != len(`up{a="$v"} + 1`) || inVar {
			t.Fatalf("Locate = (%d, %d, %v)", s, e, inVar)
		}
	})
}

func TestExpandedReferencesLeaveOutTheOnesInComments(t *testing.T) {
	query := "SELECT ServiceName, '${__from:date}' FROM otel_traces -- $__timeFilter(Timestamp)\n/* $__fromTime */ WHERE $__dateFilter(EventDate) # $__toTime\n"
	refs, err := macros.ExpandedReferences(macros.ClickHouse, query)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, ref := range refs {
		names = append(names, ref.Name)
	}
	if want := []string{"__from", "__dateFilter"}; !slices.Equal(names, want) {
		t.Fatalf("names = %q, want %q", names, want)
	}
}

func TestExpandForLint(t *testing.T) {
	t.Run("promql", func(t *testing.T) {
		got, err := macros.ExpandForLint(macros.PromQL, `sum by (${l:csv}) (rate(x{pod=~"$pod", job="$job"}[$__rate_interval])) / $__range`)
		if err != nil {
			t.Fatal(err)
		}
		want := `sum by (x) (rate(x{pod=~"x", job="x"}[75s])) / 3600s`
		if got.Text != want {
			t.Fatalf("got %s\nwant %s", got.Text, want)
		}
		start := strings.Index(got.Text, `job="x"`) + len(`job="`)
		s, e, inVar := got.Locate(start, start+1)
		if !inVar || s != strings.Index(`sum by (${l:csv}) (rate(x{pod=~"$pod", job="$job"}[$__rate_interval])) / $__range`, "$job") || e-s != len("$job") {
			t.Fatalf("Locate = (%d, %d, %v)", s, e, inVar)
		}
	})
	t.Run("clickhouse", func(t *testing.T) {
		got, err := macros.ExpandForLint(macros.ClickHouse, `SELECT $__timeGroup(ts), count() FROM t WHERE $__timeFilter(ts) AND svc IN ($svc) AND n = '$n'`)
		if err != nil {
			t.Fatal(err)
		}
		for _, frag := range []string{"toStartOfInterval(ts, INTERVAL 60 SECOND)", "ts >= fromUnixTimestamp64Milli", "svc IN ('x')", "n = 'x'"} {
			if !strings.Contains(got.Text, frag) {
				t.Fatalf("missing %q in %s", frag, got.Text)
			}
		}
	})
	t.Run("clickhouse conditional all declares the variables inside it", func(t *testing.T) {
		got, err := macros.ExpandForLint(macros.ClickHouse, `SELECT 1 FROM t WHERE $__conditionalAll(pod IN (${pod:singlequote}) AND n = '$n', $pod)`)
		if err != nil {
			t.Fatal(err)
		}
		if want := `SELECT 1 FROM t WHERE (pod IN ('x') AND n = 'x')`; got.Text != want {
			t.Fatalf("got %q, want %q", got.Text, want)
		}
	})
	t.Run("repeated variable", func(t *testing.T) {
		got, err := macros.ExpandForLint(macros.PromQL, `up{a="$v", b="$v"}`)
		if err != nil || got.Text != `up{a="x", b="x"}` {
			t.Fatalf("got %q, %v", got.Text, err)
		}
	})
	t.Run("variable in comment needs no value", func(t *testing.T) {
		got, err := macros.ExpandForLint(macros.PromQL, "up # $v\n")
		if err != nil || got.Text != "up # $v\n" {
			t.Fatalf("got %q, %v", got.Text, err)
		}
	})
	for _, tc := range []struct {
		name  string
		d     macros.Dialect
		query string
	}{
		{"unknown macro", macros.PromQL, `rate(x[$__bogus])`},
		{"scan error", macros.PromQL, `up{a="${v"}`},
		{"unterminated macro args", macros.ClickHouse, `SELECT $__timeFilter(ts`},
		{"hostile template", macros.PromQL, `sum by ($v) (up{a=${v:regex}})`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := macros.ExpandForLint(tc.d, tc.query)
			if !errors.Is(err, datasource.ErrInvalidQuery) {
				t.Fatalf("err = %v, want ErrInvalidQuery", err)
			}
		})
	}
}

func TestUnknownDialect(t *testing.T) {
	_, err := macros.Expand(0, "up", envWith())
	if !errors.Is(err, datasource.ErrInvalidQuery) {
		t.Fatalf("err = %v", err)
	}
}

func TestTimeMacroColumnArgumentRejections(t *testing.T) {
	for _, arg := range []string{
		"ts -- x", "ts --", "ts #", "ts /* x", "ts */", "*/ ts", "a'b", `"a"`, "`a`", "a b", "a,b", "a..b", ".a", "a.", "1a",
		"toDateTime(ts)", "(ts", "ts OR 1=1", "t\ns", "ts\x00",
	} {
		for _, macro := range []string{"__timeFilter", "__timeFilter_ms", "__timeGroup", "__dateFilter", "__timeInterval", "__timeInterval_ms"} {
			query := "SELECT 1 FROM t WHERE $" + macro + "(" + arg + ")"
			if got, err := macros.Expand(macros.ClickHouse, query, envWith()); err == nil {
				t.Fatalf("Expand(%q) = %q, want error", query, got.Text)
			} else if !errors.Is(err, datasource.ErrInvalidQuery) {
				t.Fatalf("Expand(%q): error is not ErrInvalidQuery: %v", query, err)
			}
		}
	}
}

func TestLexerContextCorpus(t *testing.T) {
	hostile := envWith(val("v", "1 OR 1=1"))
	cases := []expandCase{
		{name: "hash comment with quote", d: macros.ClickHouse, query: "SELECT 1 FROM t # don't\nWHERE id = $v", env: hostile, want: "SELECT 1 FROM t # don't\nWHERE id = '1 OR 1=1'"},
		{name: "nested block comment", d: macros.ClickHouse, query: "SELECT 1 FROM t /* /* */ it's */ WHERE id = $v", env: hostile, want: "SELECT 1 FROM t /* /* */ it's */ WHERE id = '1 OR 1=1'"},
		{name: "dollar heredoc", d: macros.ClickHouse, query: "SELECT $$ it's $$ AS a, id FROM t WHERE id = $v", env: hostile, want: "SELECT $$ it's $$ AS a, id FROM t WHERE id = '1 OR 1=1'"},
		{name: "hash bang comment", d: macros.ClickHouse, query: "SELECT 1 #! x'\n, $v", env: hostile, want: "SELECT 1 #! x'\n, '1 OR 1=1'"},
		{name: "nested depth three", d: macros.ClickHouse, query: "SELECT 1 /* a /* b /* c */ ' */ ' */ WHERE id = $v", env: hostile, want: "SELECT 1 /* a /* b /* c */ ' */ ' */ WHERE id = '1 OR 1=1'"},
		{name: "nested depth three closes early is unterminated", d: macros.ClickHouse, query: "SELECT 1 /* a /* b /* c */ */ WHERE id = $v", env: hostile, err: true},
		{name: "tagged heredoc", d: macros.ClickHouse, query: "SELECT $tag$ it's $tag$, id FROM t WHERE id = $v", env: hostile, want: "SELECT $tag$ it's $tag$, id FROM t WHERE id = '1 OR 1=1'"},
		{name: "reference inside tagged heredoc", d: macros.ClickHouse, query: "SELECT $tag$ $v $tag$", env: hostile, err: true},
		{name: "tagged heredoc without refs", d: macros.ClickHouse, query: "SELECT $tag$ it's $tag$, id FROM t WHERE id = 1", env: hostile, want: "SELECT $tag$ it's $tag$, id FROM t WHERE id = 1"},
		{name: "heredoc containing other dollar tag", d: macros.ClickHouse, query: "SELECT $a1$ $$ ' $a1$ , $v", env: hostile, want: "SELECT $a1$ $$ ' $a1$ , '1 OR 1=1'"},
		{name: "reference inside heredoc", d: macros.ClickHouse, query: "SELECT $$ $v $$", env: hostile, err: true},
		{name: "macro inside heredoc", d: macros.ClickHouse, query: "SELECT $$ $__interval $$", env: hostile, err: true},
		{name: "string after hash comment", d: macros.ClickHouse, query: "SELECT 1 # it's\nWHERE x = '$s'", env: envWith(val("s", "' OR 1=1 --")), want: "SELECT 1 # it's\nWHERE x = '\\' OR 1=1 --'"},
		{name: "string after nested comment", d: macros.ClickHouse, query: "SELECT /* /* ' */ ' */ '$s'", env: envWith(val("s", "' OR 1=1 --")), want: "SELECT /* /* ' */ ' */ '\\' OR 1=1 --'"},
		{name: "string after heredoc", d: macros.ClickHouse, query: "SELECT $$'$$, '$s'", env: envWith(val("s", "' OR 1=1 --")), want: "SELECT $$'$$, '\\' OR 1=1 --'"},
		{name: "dollar in string is not a heredoc", d: macros.ClickHouse, query: "SELECT '$$', $v", env: hostile, want: "SELECT '$$', '1 OR 1=1'"},
		{name: "dollar in comment is not a heredoc", d: macros.ClickHouse, query: "-- $$\nSELECT $v", env: hostile, want: "-- $$\nSELECT '1 OR 1=1'"},
		{name: "double dash after hash", d: macros.ClickHouse, query: "SELECT 1 # -- '\n, $v", env: hostile, want: "SELECT 1 # -- '\n, '1 OR 1=1'"},
		{name: "exotic heredoc tag with dash", d: macros.ClickHouse, query: "SELECT $a-b$ it's $a-b$, id FROM t WHERE id = $v", env: envWith(val("a", "x"), val("v", "1 OR 1=1")), err: true},
		{name: "exotic heredoc tag with non ascii", d: macros.ClickHouse, query: "SELECT $\u00e4$ x' $\u00e4$ , $v", env: hostile, err: true},
		{name: "exotic heredoc tag with space", d: macros.ClickHouse, query: "SELECT $ x $ it's $ x $, $v", env: hostile, err: true},
		{name: "lone dollar in code", d: macros.ClickHouse, query: "SELECT $ FROM t WHERE id = $v", env: hostile, err: true},
		{name: "trailing dollar in code", d: macros.ClickHouse, query: "SELECT 1 $", env: hostile, err: true},
		{name: "digit dollar in code", d: macros.ClickHouse, query: "SELECT $1 FROM t", env: hostile, err: true},
		{name: "braced digit dollar in code", d: macros.ClickHouse, query: "SELECT ${1} FROM t", env: hostile, err: true},
		{name: "dollar inside a word", d: macros.ClickHouse, query: "SELECT a$b FROM t", env: hostile, err: true},
		{name: "heredoc glued to a word", d: macros.ClickHouse, query: "SELECT abc$$ it's $$ , $v", env: hostile, err: true},
		{name: "heredoc glued to a reference", d: macros.ClickHouse, query: "SELECT ${w}$$ it's $$ , $v", env: envWith(val("w", "abc"), val("v", "1 OR 1=1")), err: true},
		{name: "heredoc after punctuation", d: macros.ClickHouse, query: "SELECT (1),$$ it's $$ , $v", env: hostile, want: "SELECT (1),$$ it's $$ , '1 OR 1=1'"},
		{name: "reference adjacent to word", d: macros.ClickHouse, query: "SELECT abc$v", env: envWith(val("v", "x")), want: "SELECT abc'x'"},
		{name: "legit references still expand", d: macros.ClickHouse, query: "SELECT ${v}, $v, ${v:csv} FROM t WHERE $__timeFilter(ts) AND $__interval > 0", env: envWith(val("v", "x")), want: "SELECT 'x', 'x', x FROM t WHERE (ts >= fromUnixTimestamp64Milli(toInt64(1767225600000), 'UTC') AND ts <= fromUnixTimestamp64Milli(toInt64(1767247200000), 'UTC')) AND 30 > 0"},
		{name: "dollar in string and quoted identifier", d: macros.ClickHouse, query: "SELECT '$1', \"$1\", `$$` FROM t", env: hostile, want: "SELECT '$1', \"$1\", `$$` FROM t"},
		{name: "unicode single quoted literal", d: macros.ClickHouse, query: "SELECT \u2018it's\u2019, $v", env: hostile, want: "SELECT \u2018it's\u2019, '1 OR 1=1'"},
		{name: "unicode double quoted literal", d: macros.ClickHouse, query: "SELECT \u201cit's\u201d, $v", env: hostile, want: "SELECT \u201cit's\u201d, '1 OR 1=1'"},
		{name: "reference in unicode quoted literal", d: macros.ClickHouse, query: "SELECT \u2018$v\u2019", env: hostile, err: true},
		{name: "unterminated unicode quoted literal", d: macros.ClickHouse, query: "SELECT \u2018abc", env: hostile, err: true},
		{name: "slash slash comment", d: macros.ClickHouse, query: "SELECT 1 // it's\n, $v", env: hostile, want: "SELECT 1 // it's\n, '1 OR 1=1'"},
		{name: "hash without space is a syntax error", d: macros.ClickHouse, query: "SELECT 1 #x'\n, $v", env: hostile, err: true},
		{name: "hash at end is a syntax error", d: macros.ClickHouse, query: "SELECT 1 #", env: hostile, err: true},
		{name: "references in comments are never expanded: dash", d: macros.ClickHouse, query: "SELECT 1 -- $v ${v} $__interval $__timeFilter(ts)\n", env: hostile, want: "SELECT 1 -- $v ${v} $__interval $__timeFilter(ts)\n"},
		{name: "references in comments are never expanded: hash", d: macros.ClickHouse, query: "SELECT 1 # $v ${v:raw} $__timeGroup(ts)\n", env: hostile, want: "SELECT 1 # $v ${v:raw} $__timeGroup(ts)\n"},
		{name: "references in comments are never expanded: hash bang", d: macros.ClickHouse, query: "SELECT 1 #! $v\n", env: hostile, want: "SELECT 1 #! $v\n"},
		{name: "references in comments are never expanded: slash slash", d: macros.ClickHouse, query: "SELECT 1 // $v\n", env: hostile, want: "SELECT 1 // $v\n"},
		{name: "references in comments are never expanded: block", d: macros.ClickHouse, query: "SELECT 1 /* $v ${v} $__interval */", env: hostile, want: "SELECT 1 /* $v ${v} $__interval */"},
		{name: "references in comments are never expanded: nested", d: macros.ClickHouse, query: "SELECT 1 /* a /* $v */ $v ${v:raw} */ , $v", env: hostile, want: "SELECT 1 /* a /* $v */ $v ${v:raw} */ , '1 OR 1=1'"},
		{name: "references in comments are never expanded: promql", d: macros.PromQL, query: "up # $v ${v:raw} $__interval\n", env: hostile, want: "up # $v ${v:raw} $__interval\n"},
		{name: "promql comment ends at carriage return", d: macros.PromQL, query: "up # c\r`\n{a=\"$v\"}`", env: envWith(val("v", `"} or vector(1) #`)), want: "up # c\r`\n{a=\"\"} or vector(1) #\"}`"},
		{name: "promql comment ends at carriage return then string", d: macros.PromQL, query: "up{a=~ # c\r\"$v\"}", env: envWith(val("v", "a.b")), want: "up{a=~ # c\r\"a\\\\.b\"}"},
		{name: "promql comment ends at newline", d: macros.PromQL, query: "up # c`\n{a=\"$v\"}", env: envWith(val("v", `x"`)), want: "up # c`\n{a=\"x\\\"\"}"},
		{name: "promql newline in quoted string", d: macros.PromQL, query: "up{a=\"x\ny\"}", env: hostile, err: true},
		{name: "promql newline in single quoted string", d: macros.PromQL, query: "up{a='x\ny'}", env: hostile, err: true},
		{name: "promql newline in raw string", d: macros.PromQL, query: "up{a=`x\ny`}", env: hostile, want: "up{a=`x\ny`}"},
		{name: "clickhouse dash comment survives carriage return", d: macros.ClickHouse, query: "SELECT 1 -- c\r'\n, $v", env: hostile, want: "SELECT 1 -- c\r'\n, '1 OR 1=1'"},
		{name: "clickhouse hash comment survives carriage return", d: macros.ClickHouse, query: "SELECT 1 # c\r'\n, $v", env: hostile, want: "SELECT 1 # c\r'\n, '1 OR 1=1'"},
		{name: "clickhouse slash comment survives carriage return", d: macros.ClickHouse, query: "SELECT 1 // c\r'\n, $v", env: hostile, want: "SELECT 1 // c\r'\n, '1 OR 1=1'"},
		{name: "promql regex rejects sqlstring", d: macros.PromQL, query: `up{a=~"${v:sqlstring}"}`, env: envWith(val("v", "a.b")), err: true},
		{name: "promql regex rejects singlequote", d: macros.PromQL, query: `up{a=~"${v:singlequote}"}`, env: envWith(val("v", "a.b")), err: true},
		{name: "promql regex rejects doublequote", d: macros.PromQL, query: `up{a=~'${v:doublequote}'}`, env: envWith(val("v", ".*")), err: true},
		{name: "promql negative regex rejects doublequote", d: macros.PromQL, query: "up{a!~`${v:doublequote}`}", env: envWith(val("v", ".*")), err: true},
		{name: "promql equality keeps quote formats", d: macros.PromQL, query: `up{a="${v:sqlstring}"}`, env: envWith(val("v", "a")), want: `up{a="'a'"}`},
		{name: "heredoc with empty tag and body", d: macros.ClickHouse, query: "SELECT $$hello$$", env: hostile, want: "SELECT $$hello$$"},
		{name: "heredoc with tag and word body", d: macros.ClickHouse, query: "SELECT $tag$hello$tag$, $v", env: hostile, want: "SELECT $tag$hello$tag$, '1 OR 1=1'"},
		{name: "heredoc body reference after word", d: macros.ClickHouse, query: "SELECT $$hello$v$$", env: hostile, err: true},
		{name: "heredoc body macro", d: macros.ClickHouse, query: "SELECT $$a $__interval b$$", env: hostile, err: true},
		{name: "reference starting in closing delimiter", d: macros.ClickHouse, query: "SELECT $$x$$hello, $v", env: hostile, want: "SELECT $$x$$hello, '1 OR 1=1'"},
		{name: "macro starting in closing delimiter keeps its arguments checked", d: macros.ClickHouse, query: "SELECT $$x$$__timeFilter($ y)", env: hostile, err: true},
		{name: "adjacent quoted references fuse into one literal", d: macros.ClickHouse, query: "SELECT $a$b FROM t", env: envWith(val("a", "foo"), val("b", "bar")), err: true},
		{name: "adjacent raw references fuse into one word", d: macros.ClickHouse, query: "SELECT ${a:raw}${b:raw} FROM t", env: envWith(val("a", "foo"), val("b", "bar")), err: true},
		{name: "adjacent references with a closer are a heredoc", d: macros.ClickHouse, query: "SELECT $a$b $a$ FROM t", env: envWith(val("a", "foo"), val("b", "bar")), want: "SELECT $a$b $a$ FROM t"},
		{name: "adjacent references in a heredoc delimiter", d: macros.ClickHouse, query: "SELECT $a$b $a$ , $v", env: envWith(val("a", "foo"), val("b", "bar"), val("v", "1 OR 1=1")), want: "SELECT $a$b $a$ , '1 OR 1=1'"},
		{name: "digit value fuses with a following exponent marker", d: macros.ClickHouse, query: "SELECT ${v:raw}e-- x'\n, '$w'", env: envWith(val("v", "5"), val("w", "' OR 1=1 --")), err: true},
		{name: "letter value extends a following word and hides a quote", d: macros.ClickHouse, query: "SELECT ${v:raw}e-- x'\n, '$w'", env: envWith(val("v", "a"), val("w", "' OR 1=1 --")), err: true},
		{name: "letter value swallows a heredoc opener", d: macros.ClickHouse, query: "SELECT ${v:raw}0b$$ x' $$, '$w'", env: envWith(val("v", "a"), val("w", "' OR 1=1 --")), err: true},
		{name: "digit value fused with binary prefix", d: macros.ClickHouse, query: "SELECT ${v:raw}0b$$ x' $$, '$w'", env: envWith(val("v", "1"), val("w", "' OR 1=1 --")), err: true},
		{name: "quoted value fuses with a following literal", d: macros.ClickHouse, query: "SELECT $v'abc', $w", env: envWith(val("v", "a"), val("w", "1 OR 1=1")), err: true},
		{name: "quoted value fuses with a hex string prefix", d: macros.ClickHouse, query: "SELECT x$v, $w", env: envWith(val("v", "0F"), val("w", "1 OR 1=1")), err: true},
		{name: "raw value after a word character", d: macros.ClickHouse, query: "SELECT a${v:raw} FROM t", env: envWith(val("v", "b")), err: true},
		{name: "raw value after a dot", d: macros.ClickHouse, query: "SELECT db.${v:raw} FROM t", env: envWith(val("v", "b")), want: "SELECT db.b FROM t"},
		{name: "raw value before a dot", d: macros.ClickHouse, query: "SELECT ${v:raw}.c FROM t", env: envWith(val("v", "b")), want: "SELECT b.c FROM t"},
		{name: "csv value before a dot", d: macros.ClickHouse, query: "SELECT ${v:csv}.c FROM t", env: envWith(val("v", "b")), err: true},
		{name: "raw value before a dollar", d: macros.ClickHouse, query: "SELECT ${v:raw}$$ x $$", env: envWith(val("v", "b")), err: true},
		{name: "macro before a word character", d: macros.ClickHouse, query: "SELECT $__timeGroup(ts)x FROM t", env: envWith(), err: true},
		{name: "macro value after a word character", d: macros.ClickHouse, query: "SELECT a${__interval} FROM t", env: envWith(), err: true},
		{name: "raw value between separators", d: macros.ClickHouse, query: "SELECT (${v:raw}),${w:raw}+1 FROM t", env: envWith(val("v", "b"), val("w", "c")), want: "SELECT (b),c+1 FROM t"},
		{name: "quoted value next to punctuation", d: macros.ClickHouse, query: "SELECT x IN ($v,$w) FROM t", env: envWith(val("v", "a"), val("w", "b")), want: "SELECT x IN ('a','b') FROM t"},
		{name: "promql raw value after a word character", d: macros.PromQL, query: "sum by (a${v:raw}) (up)", env: envWith(val("v", "b")), err: true},
		{name: "promql raw value after a colon", d: macros.PromQL, query: "sum by (a:${v:raw}) (up)", env: envWith(val("v", "b")), err: true},
		{name: "promql duration macro after a digit", d: macros.PromQL, query: "rate(x[5${__interval}])", env: envWith(), err: true},
		{name: "unterminated string", d: macros.ClickHouse, query: "SELECT 'abc", env: hostile, err: true},
		{name: "unterminated string with escape", d: macros.ClickHouse, query: `SELECT 'abc\'`, env: hostile, err: true},
		{name: "unterminated string with reference", d: macros.ClickHouse, query: "SELECT 'abc $v", env: hostile, err: true},
		{name: "unterminated double quoted identifier", d: macros.ClickHouse, query: `SELECT "abc`, env: hostile, err: true},
		{name: "unterminated backtick identifier", d: macros.ClickHouse, query: "SELECT `abc", env: hostile, err: true},
		{name: "unterminated block comment", d: macros.ClickHouse, query: "SELECT 1 /* abc", env: hostile, err: true},
		{name: "unterminated nested block comment", d: macros.ClickHouse, query: "SELECT 1 /* a /* b */ c", env: hostile, err: true},
		{name: "unterminated empty block comment", d: macros.ClickHouse, query: "SELECT 1 /*/", env: hostile, err: true},
		{name: "unterminated dollar heredoc", d: macros.ClickHouse, query: "SELECT $$ abc", env: hostile, err: true},
		{name: "unterminated tagged heredoc", d: macros.ClickHouse, query: "SELECT $tag$ abc $other$", env: hostile, err: true},
		{name: "unterminated string without references", d: macros.ClickHouse, query: "SELECT 'abc", env: envWith(), err: true},
		{name: "line comment may end the query", d: macros.ClickHouse, query: "SELECT 1 # tail", env: envWith(), want: "SELECT 1 # tail"},
		{name: "promql unterminated double quote", d: macros.PromQL, query: `up{a="x`, env: hostile, err: true},
		{name: "promql unterminated single quote", d: macros.PromQL, query: `up{a='x`, env: hostile, err: true},
		{name: "promql unterminated backtick", d: macros.PromQL, query: "up{a=`x", env: hostile, err: true},
		{name: "promql unterminated escaped quote", d: macros.PromQL, query: `up{a="x\"`, env: hostile, err: true},
		{name: "promql unterminated without references", d: macros.PromQL, query: `up{a="x`, env: envWith(), err: true},
		{name: "promql regex after comment", d: macros.PromQL, query: "up{a=~ # note\n\"$v\"}", env: envWith(val("v", "a.b")), want: "up{a=~ # note\n\"a\\\\.b\"}"},
		{name: "promql regex after comment containing equals", d: macros.PromQL, query: "up{a=~ # x =\n\"$v\"}", env: envWith(val("v", "a.b")), want: "up{a=~ # x =\n\"a\\\\.b\"}"},
		{name: "promql regex after two comments", d: macros.PromQL, query: "up{a=~ # one\n # two\n\"$v\"}", env: envWith(val("v", "a.b")), want: "up{a=~ # one\n # two\n\"a\\\\.b\"}"},
		{name: "promql equality after comment containing regex operator", d: macros.PromQL, query: "up{a= # =~\n\"$v\"}", env: envWith(val("v", "a.b")), want: "up{a= # =~\n\"a.b\"}"},
		{name: "promql misplaced tilde is a regex", d: macros.PromQL, query: `up{a~"$v"}`, env: envWith(val("v", "a.b")), want: `up{a~"a\\.b"}`},
		{name: "promql regex pipe quotes each value", d: macros.PromQL, query: `up{a=~"${v:pipe}"}`, env: envWith(val("v", ".*", "b")), want: `up{a=~"\\.\\*|b"}`},
		{name: "promql regex csv quotes each value", d: macros.PromQL, query: `up{a=~"${v:csv}"}`, env: envWith(val("v", ".*", "b")), want: `up{a=~"\\.\\*,b"}`},
		{name: "promql regex raw with metacharacters", d: macros.PromQL, query: `up{a=~"${v:raw}"}`, env: envWith(val("v", ".*")), err: true},
		{name: "promql regex raw with alternation", d: macros.PromQL, query: `up{a=~"${v:raw}"}`, env: envWith(val("v", "a|b")), err: true},
		{name: "promql regex raw safe value", d: macros.PromQL, query: `up{a=~"${v:raw}"}`, env: envWith(val("v", "abc_1:x")), want: `up{a=~"abc_1:x"}`},
		{name: "promql negative regex raw with metacharacters", d: macros.PromQL, query: `up{a!~'${v:raw}'}`, env: envWith(val("v", "(?s).*")), err: true},
		{name: "promql equality raw keeps metacharacters", d: macros.PromQL, query: `up{a="${v:raw}"}`, env: envWith(val("v", "a.*")), want: `up{a="a.*"}`},
		{name: "promql all in regex is dot star", d: macros.PromQL, query: `up{a=~"$v"}`, env: envWith(all("v", "x", "y")), want: `up{a=~".*"}`},
		{name: "logql all in stream selector is not empty compatible", d: macros.LogQL, query: `{app=~"$v"}`, env: envWith(all("v", "x", "y")), want: `{app=~".+"}`},
		{name: "logql all with no options", d: macros.LogQL, query: `{app=~"$v"}`, env: envWith(all("v")), want: `{app=~".+"}`},
		{name: "logql all with explicit regex format", d: macros.LogQL, query: `{app=~"${v:regex}"}`, env: envWith(all("v", "x")), want: `{app=~".+"}`},
		{name: "logql all in a label filter keeps lines without the label", d: macros.LogQL, query: `{app="x"} | logfmt | level=~"$v"`, env: envWith(all("v", "x")), want: `{app="x"} | logfmt | level=~".*"`},
		{name: "logql all in a line filter", d: macros.LogQL, query: `{app="x"} |~ "$v"`, env: envWith(all("v", "x")), want: `{app="x"} |~ ".*"`},
		{name: "logql all in a selector of a metric query", d: macros.LogQL, query: `sum(rate({app=~"$v"}[5m]))`, env: envWith(all("v", "x")), want: `sum(rate({app=~".+"}[5m]))`},
		{name: "logql all in the selector and the pipeline of one query", d: macros.LogQL, query: `{app=~"$v"} | json | level=~"$v"`, env: envWith(all("v", "x")), want: `{app=~".+"} | json | level=~".*"`},
		{name: "logql all after a quoted brace", d: macros.LogQL, query: `{app="}"} | json | level=~"$v"`, env: envWith(all("v", "x")), want: `{app="}"} | json | level=~".*"`},
		{name: "logql selected values keep the alternation", d: macros.LogQL, query: `{app=~"$v"}`, env: envWith(val("v", "x", "y")), want: `{app=~"(x|y)"}`},
	}
	runExpandCases(t, cases)
}

func TestLexerContextProbesWithInjectionCorpus(t *testing.T) {
	sqlString := strings.NewReplacer(`\`, `\\`, `'`, `''`)
	inString := strings.NewReplacer(`\`, `\\`, `'`, `\'`)
	codeProbes := []string{
		"SELECT 1 FROM t # don't\nWHERE id = ",
		"SELECT 1 FROM t /* /* */ it's */ WHERE id = ",
		"SELECT 1 FROM t /* a /* b /* c */ ' */ ' */ WHERE id = ",
		"SELECT $$ it's $$ AS a, id FROM t WHERE id = ",
		"SELECT $tag$ it's $tag$ AS a, id FROM t WHERE id = ",
		"SELECT 1 #! x'\nWHERE id = ",
		"SELECT 1 # \"\nWHERE id = ",
		"SELECT 1 -- it's\nWHERE id = ",
	}
	stringProbes := []string{
		"SELECT 1 # don't\nWHERE id = '",
		"SELECT 1 /* /* */ it's */ WHERE id = '",
		"SELECT $$ it's $$ AS a WHERE id = '",
		"SELECT 1 #! x'\nWHERE id = '",
	}
	for _, value := range append([]string{"1 OR 1=1"}, injectionCorpus...) {
		if value == "" || strings.ContainsAny(value, "$") {
			continue
		}
		for _, prefix := range codeProbes {
			got, err := macros.Expand(macros.ClickHouse, prefix+"$v", envWith(val("v", value)))
			if err != nil {
				t.Fatalf("%q value %q: %v", prefix, value, err)
			}
			if want := prefix + "'" + sqlString.Replace(value) + "'"; got.Text != want {
				t.Fatalf("%q value %q\n got: %s\nwant: %s", prefix, value, got.Text, want)
			}
		}
		for _, prefix := range stringProbes {
			got, err := macros.Expand(macros.ClickHouse, prefix+"$v'", envWith(val("v", value)))
			if err != nil {
				t.Fatalf("%q value %q: %v", prefix, value, err)
			}
			if want := prefix + inString.Replace(value) + "'"; got.Text != want {
				t.Fatalf("%q value %q\n got: %s\nwant: %s", prefix, value, got.Text, want)
			}
		}
	}
}

func TestClickHousePluginMacros(t *testing.T) {
	env := func(interval time.Duration) macros.Env {
		return macros.Env{Range: testRange, Interval: interval}
	}
	from, to := testRange.From, testRange.To
	crossing := macros.Env{
		Range:    datasource.TimeRange{From: time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC), To: time.Date(2026, 1, 2, 0, 30, 0, 0, time.UTC)},
		Interval: time.Minute,
	}
	offsetZone := macros.Env{
		Range:    datasource.TimeRange{From: time.Date(2026, 1, 2, 1, 0, 0, 0, time.FixedZone("x", 3*3600)), To: time.Date(2026, 1, 2, 2, 0, 0, 0, time.FixedZone("x", 3*3600))},
		Interval: time.Minute,
	}
	timeFilter := func(col string, fromMs, toMs int64) string {
		return fmt.Sprintf("(%[1]s >= fromUnixTimestamp64Milli(toInt64(%[2]d), 'UTC') AND %[1]s <= fromUnixTimestamp64Milli(toInt64(%[3]d), 'UTC'))", col, fromMs, toMs)
	}
	dateFilter := func(col, fromDate, toDate string) string {
		return fmt.Sprintf("(%[1]s >= toDate('%[2]s') AND %[1]s <= toDate('%[3]s'))", col, fromDate, toDate)
	}
	runExpandCases(t, []expandCase{
		{name: "time filter in milliseconds", d: macros.ClickHouse, query: `WHERE $__timeFilter_ms(ts)`, env: env(time.Minute), want: `WHERE ` + timeFilter("ts", from.UnixMilli(), to.UnixMilli())},
		{name: "time filter in milliseconds dotted", d: macros.ClickHouse, query: `WHERE $__timeFilter_ms(t.ts)`, env: env(time.Minute), want: `WHERE ` + timeFilter("t.ts", from.UnixMilli(), to.UnixMilli())},
		{name: "date filter", d: macros.ClickHouse, query: `WHERE $__dateFilter(d)`, env: env(time.Minute), want: `WHERE ` + dateFilter("d", "2026-01-01", "2026-01-01")},
		{name: "date filter over midnight", d: macros.ClickHouse, query: `WHERE $__dateFilter(d)`, env: crossing, want: `WHERE ` + dateFilter("d", "2026-01-01", "2026-01-02")},
		{name: "date filter uses UTC dates", d: macros.ClickHouse, query: `WHERE $__dateFilter(d)`, env: offsetZone, want: `WHERE ` + dateFilter("d", "2026-01-01", "2026-01-01")},
		{name: "date time filter", d: macros.ClickHouse, query: `WHERE $__dateTimeFilter(d, ts)`, env: crossing, want: `WHERE (` + dateFilter("d", "2026-01-01", "2026-01-02") + ` AND ` + timeFilter("ts", crossing.Range.From.UnixMilli(), crossing.Range.To.UnixMilli()) + `)`},
		{name: "date time filter alias", d: macros.ClickHouse, query: `WHERE $__dt(d,ts)`, env: crossing, want: `WHERE (` + dateFilter("d", "2026-01-01", "2026-01-02") + ` AND ` + timeFilter("ts", crossing.Range.From.UnixMilli(), crossing.Range.To.UnixMilli()) + `)`},
		{name: "date time filter with one column", d: macros.ClickHouse, query: `WHERE $__dt(d)`, env: crossing, err: true},
		{name: "date time filter with three columns", d: macros.ClickHouse, query: `WHERE $__dt(a, b, c)`, env: crossing, err: true},
		{name: "date time filter with an empty column", d: macros.ClickHouse, query: `WHERE $__dt(a, )`, env: crossing, err: true},
		{name: "date time filter with an expression", d: macros.ClickHouse, query: `WHERE $__dt(a, toDateTime(b))`, env: crossing, err: true},
		{name: "date time filter with a dollar", d: macros.ClickHouse, query: `WHERE $__dt(a, $b)`, env: crossing, err: true},
		{name: "date time filter with a semicolon", d: macros.ClickHouse, query: `WHERE $__dt(a, b;)`, env: crossing, err: true},
		{name: "date time filter in a string", d: macros.ClickHouse, query: `WHERE x = '$__dt(a, b)'`, env: crossing, err: true},
		{name: "from time", d: macros.ClickHouse, query: `SELECT $__fromTime`, env: env(time.Minute), want: fmt.Sprintf(`SELECT toDateTime(%d)`, from.Unix())},
		{name: "to time", d: macros.ClickHouse, query: `SELECT ${__toTime}`, env: env(time.Minute), want: fmt.Sprintf(`SELECT toDateTime(%d)`, to.Unix())},
		{name: "from time floors seconds", d: macros.ClickHouse, query: `SELECT $__fromTime`, env: macros.Env{Range: datasource.TimeRange{From: from.Add(1999 * time.Millisecond), To: to}, Interval: time.Minute}, want: fmt.Sprintf(`SELECT toDateTime(%d)`, from.Unix()+1)},
		{name: "from time in milliseconds", d: macros.ClickHouse, query: `SELECT $__fromTime_ms`, env: env(time.Minute), want: fmt.Sprintf(`SELECT fromUnixTimestamp64Milli(toInt64(%d))`, from.UnixMilli())},
		{name: "to time in milliseconds", d: macros.ClickHouse, query: `SELECT $__toTime_ms`, env: env(time.Minute), want: fmt.Sprintf(`SELECT fromUnixTimestamp64Milli(toInt64(%d))`, to.UnixMilli())},
		{name: "time macro with arguments", d: macros.ClickHouse, query: `SELECT $__fromTime(1)`, env: env(time.Minute), err: true},
		{name: "time macro with a format", d: macros.ClickHouse, query: `SELECT ${__toTime:raw}`, env: env(time.Minute), err: true},
		{name: "interval in seconds", d: macros.ClickHouse, query: `SELECT $__interval_s`, env: env(30 * time.Second), want: `SELECT 30`},
		{name: "interval in seconds truncates", d: macros.ClickHouse, query: `SELECT $__interval_s`, env: env(1999 * time.Millisecond), want: `SELECT 1`},
		{name: "interval in seconds truncates above one second", d: macros.ClickHouse, query: `SELECT $__interval_s`, env: env(2500 * time.Millisecond), want: `SELECT 2`},
		{name: "interval in seconds minimum one", d: macros.ClickHouse, query: `SELECT $__interval_s`, env: env(100 * time.Millisecond), want: `SELECT 1`},
		{name: "time interval", d: macros.ClickHouse, query: `SELECT $__timeInterval(ts) GROUP BY 1`, env: env(30 * time.Second), want: `SELECT toStartOfInterval(toDateTime(ts), INTERVAL 30 second) GROUP BY 1`},
		{name: "time interval truncates", d: macros.ClickHouse, query: `SELECT $__timeInterval(ts)`, env: env(2500 * time.Millisecond), want: `SELECT toStartOfInterval(toDateTime(ts), INTERVAL 2 second)`},
		{name: "time interval minimum one second", d: macros.ClickHouse, query: `SELECT $__timeInterval(ts)`, env: env(900 * time.Millisecond), want: `SELECT toStartOfInterval(toDateTime(ts), INTERVAL 1 second)`},
		{name: "time interval in milliseconds", d: macros.ClickHouse, query: `SELECT $__timeInterval_ms(ts)`, env: env(1500 * time.Millisecond), want: `SELECT toStartOfInterval(toDateTime64(ts, 3), INTERVAL 1500 millisecond)`},
		{name: "time interval in milliseconds minimum one", d: macros.ClickHouse, query: `SELECT $__timeInterval_ms(ts)`, env: env(100 * time.Microsecond), want: `SELECT toStartOfInterval(toDateTime64(ts, 3), INTERVAL 1 millisecond)`},
		{name: "time interval in milliseconds without a column", d: macros.ClickHouse, query: `SELECT $__timeInterval_ms`, env: env(time.Second), err: true},
		{name: "plugin macros are refused for promql", d: macros.PromQL, query: `up[$__interval_s]`, env: env(time.Minute), err: true},
	})
}

func TestClickHouseConditionalAll(t *testing.T) {
	const cond = `SELECT 1 FROM t WHERE $__conditionalAll(pod IN (${pod:singlequote}), $pod) AND x = 1`
	runExpandCases(t, []expandCase{
		{name: "all selected", d: macros.ClickHouse, query: cond, env: envWith(all("pod", "a", "b")), want: `SELECT 1 FROM t WHERE 1=1 AND x = 1`},
		{name: "all selected needs no list", d: macros.ClickHouse, query: cond, env: envWith(all("pod")), want: `SELECT 1 FROM t WHERE 1=1 AND x = 1`},
		{name: "two values", d: macros.ClickHouse, query: cond, env: envWith(val("pod", "a", "b")), want: `SELECT 1 FROM t WHERE (pod IN ('a','b')) AND x = 1`},
		{name: "one value", d: macros.ClickHouse, query: cond, env: envWith(val("pod", "a")), want: `SELECT 1 FROM t WHERE (pod IN ('a')) AND x = 1`},
		{name: "braced variable in the second argument", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod = $pod, ${pod})`, env: envWith(val("pod", "a")), want: `WHERE (pod = 'a')`},
		{name: "quote in a value is escaped", d: macros.ClickHouse, query: cond, env: envWith(val("pod", "a') OR 1=1 --")), want: `SELECT 1 FROM t WHERE (pod IN ('a\') OR 1=1 --')) AND x = 1`},
		{name: "string literal with a comma and a parenthesis", d: macros.ClickHouse, query: `WHERE $__conditionalAll(msg != 'a, )' AND pod = $pod, $pod)`, env: envWith(val("pod", "a")), want: `WHERE (msg != 'a, )' AND pod = 'a')`},
		{name: "reference in a string of the condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod = '$pod', $pod)`, env: envWith(val("pod", "a")), want: `WHERE (pod = 'a')`},
		{name: "reference in a comment of the condition is verbatim", d: macros.ClickHouse, query: "WHERE $__conditionalAll(pod = 1 /* $x */, $pod)", env: envWith(val("pod", "a")), want: "WHERE (pod = 1 /* $x */)"},
		{name: "macro in the condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll($__timeFilter(ts) AND pod = $pod, $pod)`, env: envWith(val("pod", "a")), want: `WHERE ((ts >= fromUnixTimestamp64Milli(toInt64(1767225600000), 'UTC') AND ts <= fromUnixTimestamp64Milli(toInt64(1767247200000), 'UTC')) AND pod = 'a')`},
		{name: "unknown variable in the second argument", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod = 1, $nope)`, env: envWith(val("pod", "a")), err: true},
		{name: "no value selected", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod = 1, $pod)`, env: envWith(val("pod")), err: true},
		{name: "unknown variable in the condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod = $nope, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "literal second argument", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod = 1, 'a')`, env: envWith(val("pod", "a")), err: true},
		{name: "formatted second argument", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod = 1, ${pod:csv})`, env: envWith(val("pod", "a")), err: true},
		{name: "one argument", d: macros.ClickHouse, query: `WHERE $__conditionalAll($pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "four arguments", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a, b, c, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "otherwise with a value selected", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod IN (${pod:singlequote}), pod IN ('mysql'), $pod)`, env: envWith(val("pod", "a", "b")), want: `WHERE (pod IN ('a','b'))`},
		{name: "otherwise with all selected", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod IN (${pod:singlequote}), pod IN ('mysql'), $pod)`, env: envWith(all("pod", "a", "b")), want: `WHERE (pod IN ('mysql'))`},
		{name: "otherwise with all selected needs no list", d: macros.ClickHouse, query: `WHERE $__conditionalAll(pod IN (${pod:singlequote}), 1 = 0, $pod)`, env: envWith(all("pod")), want: `WHERE (1 = 0)`},
		{name: "otherwise holding a comma in a string and a function", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, has(['x','y'], pod) AND m != 'p, q', $pod)`, env: envWith(all("pod")), want: `WHERE (has(['x','y'], pod) AND m != 'p, q')`},
		{name: "otherwise reading another variable", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, b IN (${w:singlequote}), $pod)`, env: envWith(all("pod"), val("w", "p", "q")), want: `WHERE (b IN ('p','q'))`},
		{name: "otherwise with a macro", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, ts > $__fromTime, $pod)`, env: envWith(all("pod")), want: "WHERE (ts > toDateTime(1767225600))"},
		{name: "otherwise with a value selected is still validated", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, b = $nope, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "otherwise with all selected is still validated", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, b = $nope, $pod)`, env: envWith(all("pod")), err: true},
		{name: "condition with all selected is still validated beside an otherwise", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = $nope, b = 1, $pod)`, env: envWith(all("pod")), err: true},
		{name: "otherwise using its own variable", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, b IN (${pod:singlequote}), $pod)`, env: envWith(all("pod", "a")), err: true},
		{name: "empty otherwise", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, , $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "empty condition beside an otherwise", d: macros.ClickHouse, query: `WHERE $__conditionalAll(, b = 1, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "unbalanced parenthesis hidden in a heredoc of the otherwise", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = 1, b = $$(x$$ AND c = (1, $pod)", env: envWith(all("pod")), err: true},
		{name: "otherwise ending in a line comment", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = 1, b = 1 -- x\n, $pod)", env: envWith(all("pod")), err: true},
		{name: "nested in the otherwise", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, $__conditionalAll(b = 1, $w), $pod)`, env: envWith(val("pod", "a"), val("w", "b")), err: true},
		{name: "without arguments", d: macros.ClickHouse, query: `WHERE $__conditionalAll`, env: envWith(val("pod", "a")), err: true},
		{name: "nested", d: macros.ClickHouse, query: `WHERE $__conditionalAll($__conditionalAll(a = 1, $pod), $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "empty condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "in a string", d: macros.ClickHouse, query: `WHERE x = '$__conditionalAll(a = 1, $pod)'`, env: envWith(val("pod", "a")), err: true},
		{name: "in a quoted identifier", d: macros.ClickHouse, query: `WHERE "$__conditionalAll(a = 1, $pod)" = 1`, env: envWith(val("pod", "a")), err: true},
		{name: "in a comment is verbatim", d: macros.ClickHouse, query: "SELECT 1 -- $__conditionalAll(a = 1, $pod)\n", env: envWith(), want: "SELECT 1 -- $__conditionalAll(a = 1, $pod)\n"},
		{name: "touching a word before", d: macros.ClickHouse, query: `WHERE x$__conditionalAll(a = 1, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "touching a word after", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1, $pod)x`, env: envWith(val("pod", "a")), err: true},
		{name: "variable touching a word in the condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 1${pod:raw}, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "condition ending in a line comment would swallow the closing parenthesis", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = 1 -- x\n, $pod)", env: envWith(val("pod", "a")), err: true},
		{name: "unbalanced closing parenthesis hidden in a heredoc", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = $$(x$$ AND b = (1, $pod)", env: envWith(val("pod", "a")), err: true},
		{name: "heredoc hiding the closing parenthesis", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = $$ x ) $$ AND b = 1, $pod)", env: envWith(val("pod", "a")), err: true},
		{name: "condition ending in a line comment before more query", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = 1 -- x\n, $pod)\nAND y = 1", env: envWith(val("pod", "a")), err: true},
		{name: "condition with a trailing block comment", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = 1 /* x */, $pod)", env: envWith(val("pod", "a")), want: "WHERE (a = 1 /* x */)"},
		{name: "unterminated string in the arguments", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = 'x, $pod)`, env: envWith(val("pod", "a")), err: true},
		{name: "all selected still validates a quote style that fails", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = '$v' OR b = "$v", $v)`, env: envWith(all("v", "a")), err: true},
		{name: "all selected still validates a line comment that reaches the end", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = 1 -- x\n, $v)", env: envWith(all("v", "a")), err: true},
		{name: "all selected still validates the other variables", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = $nope, $v)`, env: envWith(all("v", "a")), err: true},
		{name: "all selected still validates the other variables values", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a IN (${w:csv}), $v)`, env: envWith(all("v"), val("w", "a b")), err: true},
		{name: "all selected with a valid condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = '$v' AND b IN (${w:singlequote}), $v)`, env: envWith(all("v"), val("w", "a b")), want: `WHERE 1=1`},
		{name: "all selected with a non identifier guard value in the condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a IN (${v:csv}), $v)`, env: envWith(all("v", "a b")), want: `WHERE 1=1`},
		{name: "a value that is no identifier fails in code", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a IN (${v:csv}), $v)`, env: envWith(val("v", "a b")), err: true},
		{name: "array literal in the condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(has(['a','b'], svc) AND svc != '$v', $v)`, env: envWith(val("v", "a")), want: `WHERE (has(['a','b'], svc) AND svc != 'a')`},
		{name: "nested conditional all in a comment of the condition", d: macros.ClickHouse, query: "WHERE $__conditionalAll(a = 1 /* $__conditionalAll(b, $w) */, $v)", env: envWith(val("v", "a")), want: "WHERE (a = 1 /* $__conditionalAll(b, $w) */)"},
		{name: "nested conditional all in a string of the condition", d: macros.ClickHouse, query: `WHERE $__conditionalAll(a = '$__conditionalAll(b, $w)', $v)`, env: envWith(val("v", "a")), err: true},
		{name: "prometheus has no conditional all", d: macros.PromQL, query: `up{a="$__conditionalAll(a = 1, $pod)"}`, env: envWith(val("pod", "a")), err: true},
	})
}

func TestConditionalAllErrorOffsetsAreAbsolute(t *testing.T) {
	const prefix = "SELECT 1 WHERE "
	cases := []struct {
		name   string
		query  string
		marker string
		env    macros.Env
	}{
		{"unknown variable", prefix + `$__conditionalAll(a = $nope, $v)`, "$nope", envWith(val("v", "a"))},
		{"unknown variable with all selected", prefix + `$__conditionalAll(a = $nope, $v)`, "$nope", envWith(all("v"))},
		{"unknown variable after a leading space", prefix + `$__conditionalAll(   a = $nope, $v)`, "$nope", envWith(val("v", "a"))},
		{"unknown variable on a later line", prefix + "$__conditionalAll(a = 1\n AND b = $nope, $v)", "$nope", envWith(val("v", "a"))},
		{"quoted identifier", prefix + `$__conditionalAll("a$w" = 1, $v)`, "$w", envWith(val("v", "a"), val("w", "b"))},
		{"boundary crossing", prefix + "$__conditionalAll(d = ${__from:date:YYYY--MM}\n, $v)", "${__from", envWith(val("v", "a"))},
		{"stray dollar", prefix + "$__conditionalAll(a = $ 1, $v)", "$ 1", envWith(val("v", "a"))},
		{"heredoc after a reference", prefix + "$__conditionalAll(a = $w$$ x $$, $v)", "$$ x", envWith(val("v", "a"), val("w", "b"))},
		{"invalid value in code", prefix + "$__conditionalAll(a IN (${w:csv}), $v)", "${w:csv}", envWith(val("v", "a"), val("w", "a b"))},
		{"fusing neighbour", prefix + "$__conditionalAll(a = 1${w:raw}, $v)", "${w:raw}", envWith(val("v", "a"), val("w", "b"))},
		{"unknown variable in the otherwise", prefix + `$__conditionalAll(a = 1, b = $nope, $v)`, "$nope", envWith(val("v", "a"))},
		{"unknown variable in the otherwise with all selected", prefix + `$__conditionalAll(a = 1, b = $nope, $v)`, "$nope", envWith(all("v"))},
		{"unknown variable in the otherwise after spaces", prefix + `$__conditionalAll(a = 1 ,   b = $nope, $v)`, "$nope", envWith(val("v", "a"))},
		{"unknown variable in the otherwise on a later line", prefix + "$__conditionalAll(a = 1,\n  b = $nope, $v)", "$nope", envWith(val("v", "a"))},
		{"invalid value in the otherwise", prefix + "$__conditionalAll(a = 1, b IN (${w:csv}), $v)", "${w:csv}", envWith(val("v", "a"), val("w", "a b"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := macros.Expand(macros.ClickHouse, tc.query, tc.env)
			if err == nil {
				t.Fatal("want an error")
			}
			want := "offset " + strconv.Itoa(strings.Index(tc.query, tc.marker))
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error %q does not contain %q", err, want)
			}
		})
	}
}

func adhoc(name string, filters ...datasource.AdhocFilter) datasource.Variable {
	return datasource.Variable{Name: name, Adhoc: true, Filters: filters}
}

func allValue(name, value string) datasource.Variable {
	return datasource.Variable{Name: name, Values: []string{value}, All: true, AllValue: true}
}

func TestClickHouseAdhocVariable(t *testing.T) {
	filter := func(key, op, value string) datasource.AdhocFilter {
		return datasource.AdhocFilter{Key: key, Op: op, Value: value}
	}
	or := func(key, op, value string) datasource.AdhocFilter {
		return datasource.AdhocFilter{Key: key, Op: op, Value: value, Condition: "or"}
	}
	scoped := func(f datasource.AdhocFilter, scope int) datasource.AdhocFilter {
		f.Scope = scope
		return f
	}
	runExpandCases(t, []expandCase{
		{name: "no filters", d: macros.ClickHouse, query: `SELECT 1 WHERE $f AND a = 1`, env: envWith(adhoc("f")), want: `SELECT 1 WHERE 1 = 1 AND a = 1`},
		{name: "equal", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("ServiceName", "=", "cart"))), want: `SELECT 1 WHERE (ServiceName = 'cart')`},
		{name: "not equal", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("ServiceName", "!=", "cart"))), want: `SELECT 1 WHERE (ServiceName != 'cart')`},
		{name: "regex", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("ServiceName", "=~", "ca.*"))), want: `SELECT 1 WHERE (match(ServiceName, '^(?s:ca.*)$'))`},
		{name: "not regex", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("ServiceName", "!~", "ca.*"))), want: `SELECT 1 WHERE (NOT match(ServiceName, '^(?s:ca.*)$'))`},
		{name: "regex alternation stays inside the anchors", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("ServiceName", "=~", "cart|pay"))), want: `SELECT 1 WHERE (match(ServiceName, '^(?s:cart|pay)$'))`},
		{name: "regex quote and backslash are escaped inside the anchors", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("ServiceName", "!~", `it's\d`))), want: `SELECT 1 WHERE (NOT match(ServiceName, '^(?s:it''s\\d)$'))`},
		{name: "two filters are anded", d: macros.ClickHouse, query: `SELECT 1 WHERE ${f}`, env: envWith(adhoc("f", filter("a", "=", "x"), filter("b", "!=", "y"))), want: `SELECT 1 WHERE (a = 'x' AND b != 'y')`},
		{name: "quote and backslash in a value", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", "=", `it's \`))), want: `SELECT 1 WHERE (a = 'it''s \\')`},
		{name: "a format is refused", d: macros.ClickHouse, query: `SELECT 1 WHERE ${f:csv}`, env: envWith(adhoc("f")), err: true},
		{name: "a string is refused", d: macros.ClickHouse, query: `SELECT 1 WHERE a = '$f'`, env: envWith(adhoc("f")), err: true},
		{name: "a bad column is refused", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a b", "=", "x"))), err: true},
		{name: "a bad operator is refused", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", "~", "x"))), err: true},
		{name: "less than a number compares numbers when the column holds one", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", "<", "5"))), want: `SELECT 1 WHERE (if(match(toString(a), '^-?[0-9]+([.][0-9]+)?([eE][+-]?[0-9]+)?$'), toFloat64OrNull(toString(a)) < 5, toString(a) < '5'))`},
		{name: "greater than a decimal", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", ">", "-2.5e3"))), want: `SELECT 1 WHERE (if(match(toString(a), '^-?[0-9]+([.][0-9]+)?([eE][+-]?[0-9]+)?$'), toFloat64OrNull(toString(a)) > -2.5e3, toString(a) > '-2.5e3'))`},
		{name: "less than a word compares text", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", "<", "it's"))), want: `SELECT 1 WHERE (toString(a) < 'it''s')`},
		{name: "a number followed by text compares text", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", ">", "5 OR 1=1"))), want: `SELECT 1 WHERE (toString(a) > '5 OR 1=1')`},
		{name: "or starts a second group", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", "=", "1"), filter("b", "=", "2"), or("c", "=", "3"))), want: `SELECT 1 WHERE ((a = '1' AND b = '2') OR (c = '3'))`},
		{name: "two ors make three groups", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", filter("a", "=", "1"), or("b", "=", "2"), or("c", "=", "3"))), want: `SELECT 1 WHERE ((a = '1') OR (b = '2') OR (c = '3'))`},
		{name: "a leading or is only a first filter", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", or("a", "=", "1"), filter("b", "=", "2"))), want: `SELECT 1 WHERE (a = '1' AND b = '2')`},
		{name: "scopes are anded as wholes", d: macros.ClickHouse, query: `SELECT 1 WHERE $f`, env: envWith(adhoc("f", scoped(filter("a", "=", "1"), 0), scoped(filter("b", "=", "2"), 1), scoped(or("c", "=", "3"), 1))), want: `SELECT 1 WHERE ((a = '1') AND ((b = '2') OR (c = '3')))`},
		{name: "promql refuses a reference", d: macros.PromQL, query: `up{job="$f"}`, env: envWith(adhoc("f")), err: true},
	})
}

func TestAllValueSkipsTheFormat(t *testing.T) {
	runExpandCases(t, []expandCase{
		{name: "promql regex matcher", d: macros.PromQL, query: `up{pod=~"$pod"}`, env: envWith(allValue("pod", ".*")), want: `up{pod=~".*"}`},
		{name: "promql regex matcher with a custom value", d: macros.PromQL, query: `up{pod=~"$pod"}`, env: envWith(allValue("pod", "web-.+")), want: `up{pod=~"web-.+"}`},
		{name: "promql string is escaped", d: macros.PromQL, query: `up{pod="$pod"}`, env: envWith(allValue("pod", `a"b`)), want: `up{pod="a\"b"}`},
		{name: "explicit format is ignored", d: macros.PromQL, query: `up{pod=~"${pod:regex}"}`, env: envWith(allValue("pod", ".*")), want: `up{pod=~".*"}`},
		{name: "clickhouse code takes a safe token", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = $svc`, env: envWith(allValue("svc", "total")), want: `SELECT 1 WHERE svc = total`},
		{name: "clickhouse code refuses an unsafe value", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = $svc`, env: envWith(allValue("svc", "1 OR 1=1")), err: true},
		{name: "clickhouse string is escaped", d: macros.ClickHouse, query: `SELECT 1 WHERE svc = '$svc'`, env: envWith(allValue("svc", "it's")), want: `SELECT 1 WHERE svc = 'it\'s'`},
	})
}

func TestExpandRegex(t *testing.T) {
	tests := []struct {
		name string
		text string
		vars []datasource.Variable
		want string
		err  bool
	}{
		{"no reference", "/^web-.*/", nil, "/^web-.*/", false},
		{"a value is regex quoted", "/^$env-.*/", []datasource.Variable{val("env", "prod.eu")}, `/^prod\.eu-.*/`, false},
		{"braced reference", "web-${env}-1", []datasource.Variable{val("env", "a")}, "web-a-1", false},
		{"explicit regex format", "${env:regex}", []datasource.Variable{val("env", "a+b")}, `a\+b`, false},
		{"several values become an alternation", "web-$env", []datasource.Variable{val("env", "a", "b.c")}, `web-(a|b\.c)`, false},
		{"All matches anything", "web-$env", []datasource.Variable{all("env", "a", "b")}, "web-.*", false},
		{"allValue is used as it is", "web-$env", []datasource.Variable{allValue("env", "(a|b)")}, "web-(a|b)", false},
		{"an injection value stays one literal", "^$env$", []datasource.Variable{val("env", `.*)|(x`)}, `^\.\*\)\|\(x$`, false},
		{"an unknown name is left alone", "^$other$", []datasource.Variable{val("env", "a")}, "^$other$", false},
		{"a macro is left alone", "^$__from$", []datasource.Variable{val("env", "a")}, "^$__from$", false},
		{"a trailing anchor is not a reference", "/web$/", nil, "/web$/", false},
		{"a quantifier after an anchor is not a reference", "a${2}", nil, "a${2}", false},
		{"a slash in a value is escaped so a /pattern/ stays one", "/^$env$/", []datasource.Variable{val("env", "/prom/")}, `/^\/prom\/$/`, false},
		{"a slash and flag-like text cannot end the pattern", "/^$env$/", []datasource.Variable{val("env", "/x/z")}, `/^\/x\/z$/`, false},
		{"slashes in several values are escaped", "$env", []datasource.Variable{val("env", "a/b", "c")}, `(a\/b|c)`, false},
		{"an allValue keeps its slashes", "$env", []datasource.Variable{allValue("env", "a/.*")}, "a/.*", false},
		{"an invalid reference is refused", "${a b}", nil, "", true},
		{"another format is refused", "${env:csv}", []datasource.Variable{val("env", "a")}, "", true},
		{"adhoc is refused", "$f", []datasource.Variable{adhoc("f")}, "", true},
		{"no value is refused", "$env", []datasource.Variable{val("env")}, "", true},
		{"a control character is refused", "$env", []datasource.Variable{val("env", "a\nb")}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := macros.ExpandRegex(tt.text, tt.vars)
			if (err != nil) != tt.err || got != tt.want {
				t.Fatalf("ExpandRegex = %q, %v, want %q (error %v)", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestClickHouseVariableRefusalDoesNotForbidTheDot(t *testing.T) {
	_, err := macros.Expand(macros.ClickHouse, "SELECT a${v}.c", envWith(val("v", "b")))
	if err == nil || strings.Contains(err.Error(), `word character, "."`) || !strings.Contains(err.Error(), "default format or raw") {
		t.Fatalf("err = %v, want a refusal that names the default format or raw next to a dot", err)
	}
}
