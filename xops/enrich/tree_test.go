package enrich

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PopGreenTh/OpenXOps/record"
	"github.com/PopGreenTh/OpenXOps/record/taxonomy"
	"github.com/PopGreenTh/OpenXOps/record/urn"
	"github.com/PopGreenTh/OpenXOps/xops/report/tree"
	"github.com/PopGreenTh/OpenXOps/xops/sense"
	"github.com/spf13/cobra"
)

const (
	demoTaxonomy = "testdata/demo-taxonomy.yaml"
	demoTreeFile = "testdata/demo-tree.jsonl"
)

func ou(id, name, parent, path string) record.Record {
	return record.Record{"kind": "ou", "csp": "aws", "org_id": "o-main", "management_account": "111111111111",
		"id": id, "name": name, "parent_id": parent, "path": path, "id_path": id, "has_children": true, "tenant": "testtnt"}
}

func account(id, name, parent, ouPath string) record.Record {
	return record.Record{"kind": "account", "csp": "aws", "org_id": "o-main", "management_account": "111111111111",
		"id": id, "name": name, "email": name + "@example.com", "status": "ACTIVE", "parent_id": parent,
		"ou_path": ouPath, "ou_id_path": parent, "tenant": "testtnt"}
}

var testLZ = LZ{Code: "main", Name: "Main", CSP: "aws", ManagementAccount: "111111111111"}

func inventory() []record.Record {
	return []record.Record{
		ou("r-1", "Root", "", "/"),
		ou("ou-1", "Workloads", "r-1", "/Workloads"),
		ou("ou-2", "Checkout", "ou-1", "/Workloads/Checkout"),
		ou("ou-3", "NonProd", "ou-2", "/Workloads/Checkout/NonProd"),
		account("111111111111", "management", "r-1", "/"),
		account("200000000003", "chk-nonprod", "ou-3", "/Workloads/Checkout/NonProd"),
	}
}

func byURN(nodes []record.Record) map[string]record.Record {
	m := map[string]record.Record{}
	for _, n := range nodes {
		m[str(n, "urn")] = n
	}
	return m
}

func TestLZTreeNodes(t *testing.T) {
	nodes := LZTree("testtnt", testLZ, inventory())
	if len(nodes) != 7 {
		t.Fatalf("got %d nodes, want 7 (LZ, 4 OUs, 2 accounts)", len(nodes))
	}
	m := byURN(nodes)
	cases := []struct {
		name, urn string
		want      map[string]string
	}{
		{"the LZ", "urn:tnt:testtnt:lzc:main", map[string]string{
			"type": "lzc", "parent_urn": "", "code": "main", "name": "Main", "ref_id": "111111111111", "path": "", "status": "", "csp": "aws"}},
		{"the root OU", "urn:tnt:testtnt:lzc:main:org:root", map[string]string{
			"type": "org", "parent_urn": "urn:tnt:testtnt:lzc:main", "code": "root", "name": "Root", "ref_id": "r-1", "path": "/", "status": ""}},
		{"a nested OU", "urn:tnt:testtnt:lzc:main:org:checkout", map[string]string{
			"type": "org", "parent_urn": "urn:tnt:testtnt:lzc:main:org:workloads", "code": "checkout", "name": "Checkout",
			"ref_id": "ou-2", "path": "/Workloads/Checkout"}},
		{"an account in the root OU", "urn:tnt:testtnt:lzc:main:org:root:acc:management", map[string]string{
			"type": "acc", "parent_urn": "urn:tnt:testtnt:lzc:main:org:root", "code": "management", "name": "management",
			"ref_id": "111111111111", "path": "/", "status": "ACTIVE"}},
		{"an account in a CamelCase OU", "urn:tnt:testtnt:lzc:main:org:non-prod:acc:chk-nonprod", map[string]string{
			"type": "acc", "parent_urn": "urn:tnt:testtnt:lzc:main:org:non-prod", "code": "chk-nonprod",
			"name": "chk-nonprod", "path": "/Workloads/Checkout/NonProd"}},
		{"the CamelCase OU", "urn:tnt:testtnt:lzc:main:org:non-prod", map[string]string{
			"type": "org", "code": "non-prod", "name": "NonProd", "ref_id": "ou-3"}},
	}
	for _, tc := range cases {
		n, ok := m[tc.urn]
		if !ok {
			t.Errorf("%s: no node with urn %s", tc.name, tc.urn)
			continue
		}
		for k, want := range tc.want {
			if got := str(n, k); got != want {
				t.Errorf("%s: %s = %q, want %q", tc.name, k, got, want)
			}
		}
		if n["kind"] != "node" || n["tenant"] != "testtnt" {
			t.Errorf("%s: kind/tenant = %v/%v", tc.name, n["kind"], n["tenant"])
		}
	}
}

func TestLZTreeOrder(t *testing.T) {
	in := inventory()
	// Shuffle the input: the output order must not depend on it.
	in[0], in[len(in)-1] = in[len(in)-1], in[0]
	nodes := LZTree("testtnt", testLZ, in)
	var types []string
	var lastOU, lastAcc string
	for _, n := range nodes {
		types = append(types, str(n, "type"))
		switch str(n, "type") {
		case "org":
			if u := str(n, "urn"); u < lastOU {
				t.Errorf("OU %s sorts before %s", u, lastOU)
			} else {
				lastOU = u
			}
		case "acc":
			if u := str(n, "urn"); u < lastAcc {
				t.Errorf("account %s sorts before %s", u, lastAcc)
			} else {
				lastAcc = u
			}
		}
	}
	if got, want := strings.Join(types, ","), "lzc,org,org,org,org,acc,acc"; got != want {
		t.Fatalf("types = %s, want %s (LZ, then OUs, then accounts)", got, want)
	}
}

func TestLZTreeIgnoresOtherKinds(t *testing.T) {
	in := append(inventory(), record.Finding("warning", "ou-path-ambiguous", "/x", "m", "xops sense aws-accounts"), record.Record{"kind": "cost"})
	nodes := LZTree("testtnt", testLZ, in)
	if len(nodes) != 7 {
		t.Fatalf("got %d nodes, want 7", len(nodes))
	}
	for _, n := range nodes {
		if n.Kind() != "node" {
			t.Fatalf("output has a %q record, want only node records", n.Kind())
		}
	}
}

func TestCheckManagement(t *testing.T) {
	in := inventory()
	if err := CheckManagement("accounts.jsonl", in, testLZ); err != nil {
		t.Fatal(err)
	}
	in[4]["management_account"] = "999999999999"
	err := CheckManagement("accounts.jsonl", in, testLZ)
	if err == nil {
		t.Fatal("expected an error for another management account")
	}
	for _, w := range []string{"accounts.jsonl:5:", `"999999999999"`, `"111111111111"`} {
		if !strings.Contains(err.Error(), w) {
			t.Fatalf("error %q should contain %q", err, w)
		}
	}
}

func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := record.Root("xops", "")
	root.AddCommand(sense.Commands()...)
	root.AddCommand(Commands()...)
	return executeOn(t, root, args...)
}

func executeOn(t *testing.T, root *cobra.Command, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	root.SilenceUsage = true
	root.SilenceErrors = true
	root.SetContext(context.Background())
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		if out.Len() != 0 {
			t.Fatalf("command failed but wrote %q", out.String())
		}
		return "", err
	}
	return out.String(), nil
}

func writeFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// mockAccounts runs aws-accounts --mock and returns its output in a file.
func mockAccounts(t *testing.T) string {
	t.Helper()
	out, err := execute(t, "sense", "aws-accounts", "--tenant", "testtnt", "--mock")
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, "accounts.jsonl", out)
}

func TestDemoTreeGolden(t *testing.T) {
	want, err := os.ReadFile(demoTreeFile)
	if err != nil {
		t.Fatal(err)
	}
	accounts := mockAccounts(t)
	for run := 1; run <= 2; run++ {
		got, err := execute(t, "enrich", "lz-tree", "--tenant", "testtnt", "--taxonomy", demoTaxonomy, "--from-accounts", accounts)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Fatalf("run %d: output differs from %s", run, demoTreeFile)
		}
	}
}

func TestDemoTreeCoversEveryInputRecord(t *testing.T) {
	accounts := mockAccounts(t)
	in, err := record.ReadFile(accounts, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := record.ReadFile(demoTreeFile, map[string]struct{}{"node": {}})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, n := range out {
		counts[str(n, "type")]++
		if n["tenant"] != "testtnt" || n.Kind() != "node" {
			t.Fatalf("bad node %v", n)
		}
	}
	var ous, accs int
	for _, r := range in {
		switch r.Kind() {
		case "ou":
			ous++
		case "account":
			accs++
		}
	}
	if counts["lzc"] != 1 || counts["org"] != ous || counts["acc"] != accs {
		t.Fatalf("nodes %v for %d OUs and %d accounts", counts, ous, accs)
	}
}

func TestLZTreeCommandErrors(t *testing.T) {
	accounts := mockAccounts(t)
	otherTenant := writeFile(t, "other.yaml", strings.Replace(mustRead(t, demoTaxonomy), "tenant: { code: testtnt,", "tenant: { code: othertnt,", 1))
	twoLZs := writeFile(t, "two.yaml", mustRead(t, demoTaxonomy)+"  - code: other\n    name: Other\n    csp: aws\n    currency: USD\n    management_account: \"222222222222\"\n")
	otherLZ := writeFile(t, "otherlz.yaml", strings.Replace(mustRead(t, demoTaxonomy), `"111111111111"`, `"999999999999"`, 1))
	missing := filepath.Join(t.TempDir(), "missing.jsonl")

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"no tenant", []string{"--taxonomy", missing, "--from-accounts", missing}, []string{"tenant"}},
		{"malformed tenant", []string{"--tenant", "ab", "--taxonomy", missing, "--from-accounts", missing}, []string{"invalid --tenant"}},
		{"taxonomy for another tenant", []string{"--tenant", "testtnt", "--taxonomy", otherTenant, "--from-accounts", accounts}, []string{otherTenant, `"othertnt"`, `"testtnt"`}},
		{"taxonomy with two LZs", []string{"--tenant", "testtnt", "--taxonomy", twoLZs, "--from-accounts", accounts}, []string{"2 LZs", "exactly one"}},
		{"records of another management account", []string{"--tenant", "testtnt", "--taxonomy", otherLZ, "--from-accounts", accounts}, []string{accounts + ":1:", `"999999999999"`, `"111111111111"`}},
		{"no input", []string{"--tenant", "testtnt", "--taxonomy", demoTaxonomy, "--from-accounts", writeFile(t, "empty.jsonl", `{"kind":"note","tenant":"testtnt"}`+"\n")}, []string{"ou and account records"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := execute(t, append([]string{"enrich", "lz-tree"}, tc.args...)...)
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Fatalf("error %q should contain %q", err, w)
				}
			}
			if strings.Contains(err.Error(), "missing.jsonl") {
				t.Fatalf("command read a file before checking --tenant: %v", err)
			}
		})
	}
}

func TestLZTreeRejectsRecordFromOtherTenant(t *testing.T) {
	accounts := mustRead(t, "../sense/testdata/aws-accounts.jsonl")
	lines := strings.Split(strings.TrimSuffix(accounts, "\n"), "\n")
	lines[3] = strings.Replace(lines[3], `"tenant":"testtnt"`, `"tenant":"othertnt"`, 1)
	path := writeFile(t, "accounts.jsonl", strings.Join(lines, "\n")+"\n")
	_, err := execute(t, "enrich", "lz-tree", "--tenant", "testtnt", "--taxonomy", demoTaxonomy, "--from-accounts", path)
	if err == nil {
		t.Fatal("expected a tenant error")
	}
	for _, w := range []string{path + ":4:", `"othertnt"`, `"testtnt"`} {
		if !strings.Contains(err.Error(), w) {
			t.Fatalf("error %q should contain %q", err, w)
		}
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLZTreeJoined(t *testing.T) {
	with := account("200000000003", "chk-nonprod", "ou-3", "/Workloads/Checkout/NonProd")
	with["joined_at"] = "2020-01-15T08:22:07Z"
	with["joined_method"] = "INVITED"
	without := account("111111111111", "management", "r-1", "/") // no joined_at, no joined_method
	in := []record.Record{ou("r-1", "Root", "", "/"), ou("ou-1", "Workloads", "r-1", "/Workloads"), without, with}
	m := byURN(LZTree("testtnt", testLZ, in))

	n := m["urn:tnt:testtnt:lzc:main:org:root:acc:management"]
	if str(n, "joined_at") != "" || str(n, "joined_method") != "" {
		t.Errorf("an account record without the fields: joined_at = %q, joined_method = %q, want both empty", n["joined_at"], n["joined_method"])
	}
	for _, k := range []string{"joined_at", "joined_method"} {
		if v, ok := n[k]; !ok || v != "" {
			t.Errorf("node.%s = %v (present: %v), want an empty string", k, v, ok)
		}
	}
	n = m["urn:tnt:testtnt:lzc:main:org:non-prod:acc:chk-nonprod"]
	if str(n, "joined_at") != "2020-01-15T08:22:07Z" || str(n, "joined_method") != "INVITED" {
		t.Errorf("account node joined = %q %q, want the account record's", n["joined_at"], n["joined_method"])
	}
	for u, n := range m {
		if str(n, "type") != "acc" && (n["joined_at"] != "" || n["joined_method"] != "") {
			t.Errorf("%s node %s has joined_at/joined_method %q/%q, want empty", str(n, "type"), u, n["joined_at"], n["joined_method"])
		}
	}
}

func TestDemoAccountNodesCarryNameAndJoined(t *testing.T) {
	in, err := record.ReadFile(mockAccounts(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := record.ReadFile(demoTreeFile, map[string]struct{}{"node": {}})
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]record.Record{}
	for _, n := range out {
		if str(n, "type") == "acc" {
			nodes[str(n, "ref_id")] = n
		}
	}
	checked := 0
	for _, r := range in {
		if r.Kind() != "account" {
			continue
		}
		n, ok := nodes[str(r, "id")]
		if !ok {
			t.Fatalf("no acc node for account %s", str(r, "id"))
		}
		for _, f := range []string{"name", "joined_at", "joined_method"} {
			if str(n, f) == "" || str(n, f) != str(r, f) {
				t.Errorf("account %s: node %s = %q, account record %q", str(r, "id"), f, str(n, f), str(r, f))
			}
		}
		checked++
	}
	if checked != len(nodes) || checked == 0 {
		t.Fatalf("checked %d accounts, %d acc nodes", checked, len(nodes))
	}
	for _, n := range out {
		if str(n, "type") != "acc" && (str(n, "joined_at") != "" || str(n, "joined_method") != "") {
			t.Errorf("%s node %s has join fields", str(n, "type"), str(n, "urn"))
		}
	}
}

// shortOUInventory has an OU named IT, whose slug `it` is shorter than a code may be.
func shortOUInventory() []record.Record {
	return []record.Record{
		ou("r-1", "Root", "", "/"),
		ou("ou-it", "IT", "r-1", "/IT"),
		account("111111111111", "management", "r-1", "/"),
	}
}

func TestOUNamedITKeepsItsShortCodeAndWarns(t *testing.T) {
	nodes := LZTree("testtnt", testLZ, shortOUInventory())
	n := byURN(nodes)["urn:tnt:testtnt:lzc:main:org:it"]
	if n == nil {
		t.Fatalf("no node for the IT OU in %v", nodes)
	}
	if str(n, "code") != "it" || str(n, "name") != "IT" || str(n, "ref_id") != "ou-it" || str(n, "path") != "/IT" {
		t.Fatalf("IT node = %v", n)
	}
	warnings, err := CheckNodes(nodes)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "urn:tnt:testtnt:lzc:main:org:it") || !strings.Contains(warnings[0], `"it"`) {
		t.Fatalf("warnings = %v, want exactly one naming the IT node and its code", warnings)
	}
}

func TestLZTreeCommandWarnsOnStderrOnce(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(old) })

	var lines []string
	for _, r := range shortOUInventory() {
		var b bytes.Buffer
		if err := record.Write(&b, []record.Record{r}); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, strings.TrimSuffix(b.String(), "\n"))
	}
	accounts := writeFile(t, "accounts.jsonl", strings.Join(lines, "\n")+"\n")

	var out bytes.Buffer
	cmd := lzTreeCommand()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--tenant", "testtnt", "--taxonomy", demoTaxonomy, "--from-accounts", accounts})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(logs.String(), "level=WARN"); n != 1 {
		t.Fatalf("%d warnings, want 1:\n%s", n, logs.String())
	}
	if !strings.Contains(logs.String(), "urn:tnt:testtnt:lzc:main:org:it") {
		t.Fatalf("the warning does not name the node:\n%s", logs.String())
	}
	if !strings.Contains(out.String(), `"code":"it"`) || !strings.Contains(out.String(), "urn:tnt:testtnt:lzc:main:org:it") {
		t.Fatalf("the IT node was not written:\n%s", out.String())
	}
}

func TestCheckNodesStopsOnABadURN(t *testing.T) {
	long := strings.Repeat("x", 300)
	cases := []struct {
		name string
		lz   LZ
		inv  []record.Record
		want []string
	}{
		{"a space in the LZ code", LZ{Code: "my lz", Name: "Main", CSP: "aws", ManagementAccount: "111111111111"}, inventory(),
			[]string{"lzc node", "urn:tnt:testtnt:lzc:my lz", "URN rule"}},
		{"a URN over 250 characters", testLZ, []record.Record{ou("r-1", "Root", "", "/"), ou("ou-x", long, "r-1", "/"+long)},
			[]string{"org node", "URN rule"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CheckNodes(LZTree("testtnt", tc.lz, tc.inv))
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Fatalf("error %q should contain %q", err, w)
				}
			}
		})
	}

	// And the command stops without writing anything.
	taxonomy := writeFile(t, "tax.yaml", strings.Replace(mustRead(t, demoTaxonomy), "code: main", "code: my lz", 1))
	accounts := mockAccounts(t)
	_, err := execute(t, "enrich", "lz-tree", "--tenant", "testtnt", "--taxonomy", taxonomy, "--from-accounts", accounts)
	if err == nil || !strings.Contains(err.Error(), "URN rule") || !strings.Contains(err.Error(), "my lz") {
		t.Fatalf("error = %v, want the URN rule error naming the node", err)
	}
}

func TestCheckNodesEmptyNameStops(t *testing.T) {
	nodes := LZTree("testtnt", testLZ, inventory())
	for _, n := range nodes {
		if str(n, "type") == "acc" {
			n["name"] = ""
			break
		}
	}
	_, err := CheckNodes(nodes)
	if err == nil || !strings.Contains(err.Error(), "empty name") || !strings.Contains(err.Error(), "acc node") {
		t.Fatalf("error = %v, want an empty name error naming the account node", err)
	}
}

// twelveDigits finds an AWS account id in a URN.
var twelveDigits = regexp.MustCompile(`[0-9]{12}`)

func TestEveryDemoNodeHasCodeURNAndName(t *testing.T) {
	out, err := record.ReadFile(demoTreeFile, map[string]struct{}{"node": {}})
	if err != nil {
		t.Fatal(err)
	}
	longest := ""
	for _, n := range out {
		for _, f := range []string{"code", "urn", "name", "ref_id"} {
			if str(n, f) == "" {
				t.Errorf("node %v has an empty %s", n["urn"], f)
			}
		}
		if _, has := n["id"]; has {
			t.Errorf("node %s still has id", str(n, "urn"))
		}
		if _, has := n["source_id"]; has {
			t.Errorf("node %s still has source_id", str(n, "urn"))
		}
		if !urn.ValidURN(str(n, "urn")) || !urn.ValidCode(str(n, "code")) {
			t.Errorf("node %s breaks the URN or code rule", str(n, "urn"))
		}
		// A code is the one the demo taxonomy lists or the slug of the name (D-059), and it ends the URN.
		if typ := str(n, "type"); typ == "org" || typ == "acc" {
			if !strings.HasSuffix(str(n, "urn"), ":"+typ+":"+strings.ToLower(str(n, "code"))) {
				t.Errorf("%s node %s does not end in its code %q", typ, str(n, "urn"), str(n, "code"))
			}
			if str(n, "code") != urn.Slug(str(n, "name")) && !strings.Contains(str(n, "code"), "-") {
				t.Errorf("%s node %s: code %q is neither listed nor the slug of %q", typ, str(n, "urn"), str(n, "code"), str(n, "name"))
			}
		}
		if twelveDigits.MatchString(str(n, "urn")) && str(n, "type") != "lzc" {
			t.Errorf("node %s holds an account id", str(n, "urn"))
		}
		if len(str(n, "urn")) > len(longest) {
			longest = str(n, "urn")
		}
	}
	if len(longest) < 40 {
		t.Fatalf("longest demo URN %q looks too short", longest)
	}
}

// TestAliasesComeFromOUAndAccountEntries checks that an alias is found by an OU entry's ref_id,
// else its path, and by an account entry's ref_id, and never by a name (D-061).
func TestAliasesComeFromOUAndAccountEntries(t *testing.T) {
	tax := writeFile(t, "alias.yaml", `tenant: { code: testtnt, name: Test tenant }
lzs:
  - code: main
    name: Main
    csp: aws
    currency: USD
    management_account: "111111111111"
    alias: the-lz
    ou_paths:
      - { code: by-id, name: By id, ref_id: ou-1, alias: ou-by-id }
      - code: by-path
        name: By path
        path: /Two
        alias: ou-by-path
        accounts:
          - { code: acct-one, name: One, ref_id: "200000000001", alias: acct-by-id }
      - { code: Three, name: Three, path: /Three }
`)
	lz, err := loadLZ(tax, "testtnt")
	if err != nil {
		t.Fatal(err)
	}
	ou := func(id, name, path string) record.Record {
		return record.Record{"kind": "ou", "csp": "aws", "id": id, "name": name, "path": path, "parent_id": "r-1"}
	}
	recs := []record.Record{
		{"kind": "ou", "csp": "aws", "id": "r-1", "name": "Root", "path": "/", "parent_id": ""},
		ou("ou-1", "One", "/One"),
		ou("ou-2", "Two", "/Two"),
		ou("ou-3", "By id", "/Three"), // named like an entry, matched by neither its id nor its path
		{"kind": "account", "csp": "aws", "id": "200000000001", "name": "Two", "ou_path": "/Two", "status": "ACTIVE"},
		{"kind": "account", "csp": "aws", "id": "200000000002", "name": "One", "ou_path": "/Two", "status": "ACTIVE"},
	}
	got := map[string]string{}
	for _, n := range LZTree("testtnt", lz, recs) {
		got[str(n, "ref_id")] = str(n, "alias")
	}
	want := map[string]string{
		"111111111111": "the-lz", "r-1": "", "ou-1": "ou-by-id", "ou-2": "ou-by-path", "ou-3": "",
		"200000000001": "acct-by-id", "200000000002": "",
	}
	for id, alias := range want {
		if got[id] != alias {
			t.Errorf("node %s has alias %q, want %q", id, got[id], alias)
		}
	}
}

func TestLZTreeStopsOnTwoOUsWithOneURN(t *testing.T) {
	in := []record.Record{
		ou("r-1", "Root", "", "/"),
		ou("ou-a", "Checkout", "r-1", "/Checkout"),
		ou("ou-b", "Payments", "r-1", "/Payments"),
		ou("ou-ap", "Prod", "ou-a", "/Checkout/Prod"),
		ou("ou-bp", "Prod", "ou-b", "/Payments/Prod"),
	}
	_, err := CheckNodes(LZTree("testtnt", testLZ, in))
	if err == nil {
		t.Fatal("two OUs named Prod under different parents should stop lz-tree")
	}
	for _, want := range []string{"/Checkout/Prod", "/Payments/Prod", "urn:tnt:testtnt:lzc:main:org:prod"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should contain %q", err, want)
		}
	}
}

func TestLZTreeStopsOnTwoAccountsWithOneURN(t *testing.T) {
	in := []record.Record{
		ou("r-1", "Root", "", "/"),
		account("200000000001", "chk-prod", "r-1", "/"),
		account("200000000002", "Chk Prod", "r-1", "/"), // slugs to chk-prod
	}
	_, err := CheckNodes(LZTree("testtnt", testLZ, in))
	if err == nil {
		t.Fatal("two accounts named alike in one OU should stop lz-tree")
	}
	for _, want := range []string{"200000000001", "200000000002", "org:root:acc:chk-prod"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should contain %q", err, want)
		}
	}
}

func TestListingBreaksTheTieInLZTree(t *testing.T) {
	lz := testLZ
	lz.Cloud = taxonomyCloud(t, `tenant: { code: testtnt, name: T }
lzs:
  - code: main
    name: Main
    csp: aws
    currency: USD
    management_account: "111111111111"
    ou_paths:
      - { code: payments-prod, name: Prod, path: /Payments/Prod }
      - code: root
        name: Root
        path: /
        accounts:
          - { code: chk-prod-two, name: second, ref_id: "200000000002" }
`)
	in := []record.Record{
		ou("r-1", "Root", "", "/"),
		ou("ou-a", "Checkout", "r-1", "/Checkout"),
		ou("ou-b", "Payments", "r-1", "/Payments"),
		ou("ou-ap", "Prod", "ou-a", "/Checkout/Prod"),
		ou("ou-bp", "Prod", "ou-b", "/Payments/Prod"),
		account("200000000001", "chk-prod", "r-1", "/"),
		account("200000000002", "chk-prod", "r-1", "/"),
	}
	nodes := LZTree("testtnt", lz, in)
	if _, err := CheckNodes(nodes); err != nil {
		t.Fatal(err)
	}
	m := byURN(nodes)
	for _, u := range []string{
		"urn:tnt:testtnt:lzc:main:org:prod", "urn:tnt:testtnt:lzc:main:org:payments-prod",
		"urn:tnt:testtnt:lzc:main:org:root:acc:chk-prod", "urn:tnt:testtnt:lzc:main:org:root:acc:chk-prod-two",
	} {
		if _, ok := m[u]; !ok {
			t.Errorf("no node %s", u)
		}
	}
}

// taxonomyCloud parses a taxonomy and returns the codes it lists for its LZ main.
func taxonomyCloud(t *testing.T, body string) taxonomy.Cloud {
	t.Helper()
	tax, err := taxonomy.Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return tax.Cloud("main")
}

// refNameTaxonomy lists an OU and three accounts with the ref_name cases of D-070.
const refNameTaxonomy = `tenant: { code: testtnt, name: Test tenant }
lzs:
  - code: main
    name: Main landing zone
    ref_name: management-old
    csp: aws
    currency: USD
    management_account: "111111111111"
    ou_paths:
      - { code: checkout-nonprod, name: Checkout non-production, ref_name: Old OU name, path: /Workloads/Checkout/NonProd }
      - code: root
        name: Root
        path: /
        accounts:
          - { code: chk-nonprod, name: Checkout non-prod account, ref_id: "200000000003", ref_name: chk-nonprod-old }
          - { code: management, name: Management account, ref_id: "111111111111", ref_name: management }
`

func TestLZTreeNamesAndRefNames(t *testing.T) {
	lz := testLZ
	lz.Cloud = taxonomyCloud(t, refNameTaxonomy)
	lz.Name = "Main landing zone"
	in := append(inventory(), account("200000000009", "loose", "r-1", "/"))
	nodes := LZTree("testtnt", lz, in)
	m := byURN(nodes)

	cases := []struct {
		name, urn, wantName, wantRefName string
	}{
		{"the LZ: taxonomy ref_name kept", "urn:tnt:testtnt:lzc:main", "Main landing zone", "management-old"},
		{"a listed OU, ref_name differs", "urn:tnt:testtnt:lzc:main:org:checkout-nonprod", "Checkout non-production", "Old OU name"},
		{"an unlisted OU", "urn:tnt:testtnt:lzc:main:org:checkout", "Checkout", "Checkout"},
		{"the root, listed", "urn:tnt:testtnt:lzc:main:org:root", "Root", "Root"},
		{"a listed account, ref_name differs", "urn:tnt:testtnt:lzc:main:org:checkout-nonprod:acc:chk-nonprod", "Checkout non-prod account", "chk-nonprod-old"},
		{"a listed account, ref_name matches", "urn:tnt:testtnt:lzc:main:org:root:acc:management", "Management account", "management"},
		{"an unlisted account", "urn:tnt:testtnt:lzc:main:org:root:acc:loose", "loose", "loose"},
	}
	for _, tc := range cases {
		n, ok := m[tc.urn]
		if !ok {
			t.Errorf("%s: no node %s", tc.name, tc.urn)
			continue
		}
		if str(n, "name") != tc.wantName || str(n, "ref_name") != tc.wantRefName {
			t.Errorf("%s: name %q ref_name %q, want %q and %q", tc.name, str(n, "name"), str(n, "ref_name"), tc.wantName, tc.wantRefName)
		}
		if _, has := n["ref_name"]; !has {
			t.Errorf("%s: no ref_name field", tc.name)
		}
	}

	// One finding per mismatching node, after the nodes, with the node's ref_id as its subject.
	subjects := map[string]string{}
	var seenFinding bool
	for _, r := range nodes {
		if r.Kind() == "finding" {
			seenFinding = true
			if r["code"] != "ref-name-mismatch" || r["severity"] != "warning" || r["tenant"] != "testtnt" || r["command"] != "xops enrich lz-tree" {
				t.Errorf("finding = %v", r)
			}
			subjects[str(r, "subject")] = str(r, "message")
		} else if seenFinding {
			t.Errorf("node %s follows a finding", str(r, "urn"))
		}
	}
	// The LZ is checked against its management account (record name "management").
	for _, want := range []string{"111111111111", "ou-3", "200000000003"} {
		if subjects[want] == "" {
			t.Errorf("no ref-name-mismatch for %s: %v", want, subjects)
		}
	}
	if len(subjects) != 3 {
		t.Errorf("findings = %v, want exactly 3", subjects)
	}
	if m := subjects["200000000003"]; !strings.Contains(m, "chk-nonprod-old") || !strings.Contains(m, `"chk-nonprod"`) ||
		strings.Index(m, "chk-nonprod-old") > strings.Index(m, `"chk-nonprod"`) {
		t.Errorf("message %q should name both names, the taxonomy's first", m)
	}
	if _, err := CheckNodes(nodes); err != nil {
		t.Errorf("CheckNodes must accept the findings after the nodes: %v", err)
	}
}

func TestLZTreeRefNameWithNothingDiscovered(t *testing.T) {
	lz := testLZ
	lz.Cloud = taxonomyCloud(t, refNameTaxonomy)
	// The management account is not in the input, and the account entry has no discovered name.
	in := []record.Record{ou("r-1", "Root", "", "/"), account("200000000003", "", "r-1", "/")}
	m := byURN(LZTree("testtnt", lz, in))

	n := m["urn:tnt:testtnt:lzc:main"]
	if str(n, "ref_name") != "management-old" {
		t.Errorf("LZ ref_name = %q, want the taxonomy's", str(n, "ref_name"))
	}
	acct := m["urn:tnt:testtnt:lzc:main:org:root:acc:chk-nonprod"]
	if acct == nil || str(acct, "ref_name") != "chk-nonprod-old" || str(acct, "name") != "Checkout non-prod account" {
		t.Errorf("account node = %v", acct)
	}
	for _, r := range LZTree("testtnt", lz, in) {
		if r.Kind() == "finding" {
			t.Errorf("nothing was discovered to differ from, got %v", r)
		}
	}

	// No taxonomy at all and nothing discovered: the LZ's ref_name is "".
	bare := byURN(LZTree("testtnt", testLZ, []record.Record{ou("r-1", "Root", "", "/")}))
	if v, has := bare["urn:tnt:testtnt:lzc:main"]["ref_name"]; !has || v != "" {
		t.Errorf("LZ ref_name = %v (present %v), want an empty string", v, has)
	}
}

// TestRefNameMatchesTheAccountRecord checks the mock pipeline of D-070: every account node's
// ref_name is the name of its account record, and lz-tree writes no finding.
func TestRefNameMatchesTheAccountRecord(t *testing.T) {
	accounts := mockAccounts(t)
	out, err := execute(t, "enrich", "lz-tree", "--tenant", "testtnt", "--taxonomy", demoTaxonomy, "--from-accounts", accounts)
	if err != nil {
		t.Fatal(err)
	}
	in, err := record.ReadFile(accounts, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, r := range in {
		if r.Kind() == "account" {
			names[str(r, "id")] = str(r, "name")
		}
	}
	got, err := record.ReadFile(writeFile(t, "tree.jsonl", out), nil)
	if err != nil {
		t.Fatal(err)
	}
	var accs int
	for _, n := range got {
		switch n.Kind() {
		case "finding":
			t.Errorf("unexpected finding %v", n)
		case "node":
			if _, has := n["ref_name"]; !has {
				t.Errorf("node %s has no ref_name", str(n, "urn"))
			}
			if str(n, "type") == "acc" {
				accs++
				if want := names[str(n, "ref_id")]; str(n, "ref_name") != want || want == "" {
					t.Errorf("account %s: ref_name %q, want the record's name %q", str(n, "ref_id"), str(n, "ref_name"), want)
				}
			}
		}
	}
	if accs != len(names) || accs == 0 {
		t.Fatalf("%d account nodes, %d account records", accs, len(names))
	}
}

// TestScaffoldReadsBackWithTheSameNodes checks D-070: the taxonomy scaffold of the demo tree,
// used as the taxonomy of a second lz-tree run over the same accounts, gives the same urn, name
// and ref_name on every node, and no ref-name-mismatch.
func TestScaffoldReadsBackWithTheSameNodes(t *testing.T) {
	accounts := mockAccounts(t)
	first, err := execute(t, "enrich", "lz-tree", "--tenant", "testtnt", "--taxonomy", demoTaxonomy, "--from-accounts", accounts)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := record.ReadFile(writeFile(t, "first.jsonl", first), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := tree.BuildTaxonomy("testtnt", "first.jsonl", nodes)
	if err != nil {
		t.Fatal(err)
	}
	scaffold, err := tree.MarshalTaxonomy(doc)
	if err != nil {
		t.Fatal(err)
	}
	second, err := execute(t, "enrich", "lz-tree", "--tenant", "testtnt", "--taxonomy", writeFile(t, "scaffold.yaml", string(scaffold)), "--from-accounts", accounts)
	if err != nil {
		t.Fatalf("lz-tree over the scaffold: %v", err)
	}
	again, err := record.ReadFile(writeFile(t, "second.jsonl", second), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(nodes) {
		t.Fatalf("%d records after the scaffold, %d before", len(again), len(nodes))
	}
	for i := range nodes {
		if again[i].Kind() == "finding" {
			t.Errorf("unexpected finding %v", again[i])
			continue
		}
		for _, f := range []string{"urn", "name", "ref_name"} {
			if str(again[i], f) != str(nodes[i], f) {
				t.Errorf("node %s: %s = %q after the scaffold, %q before", str(nodes[i], "urn"), f, str(again[i], f), str(nodes[i], f))
			}
		}
	}
}
