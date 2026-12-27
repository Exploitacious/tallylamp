package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modelGo = `// Package model is for this test.
package model

import "time"

// Word names something: "a", "b".
type Word string

const (
	WordA Word = "a" // the first
	WordB Word = "b"
)

// Flags of a Thing.
const (
	FlagOne uint8 = 1 << iota
	FlagTwo // costs $5
)

// Inner is flattened.
type Inner struct {
	ID    int       ` + "`json:\"id\"`" + `
	Added time.Time ` + "`json:\"added\"`" + `
	ref   string
	Ref   string    ` + "`json:\"-\"`" + `
}

// Secret never crosses the wire.
type Secret struct{ Addr string }
`

const typesGo = `package api

import (
	"encoding/json"

	"example.test/mod/internal/model"
)

// Thing has one of everything.
//
// A path such as /api/*/x must not open a comment.
type Thing struct {
	model.Inner
	Rules
	Word   model.Word        ` + "`json:\"word\"`" + ` // which one
	This   bool              ` + "`json:\"this,omitempty\"`" + `
	At     *float64          ` + "`json:\"at,omitempty\"`" + `
	On     *Thing            ` + "`json:\"on\"`" + ` // null when nothing is
	List   []string          ` + "`json:\"list\"`" + `
	Rows   [][]model.Word    ` + "`json:\"rows,omitempty\"`" + `
	Parts  [][2]float64      ` + "`json:\"parts,omitempty\"`" + `
	Names  map[string]int64  ` + "`json:\"names,omitempty\"`" + `
	Bytes  int64             ` + "`json:\"bytes,omitempty\"`" + `
	Flags  uint8             ` + "`json:\"f,omitempty\"`" + `
	// Rate is
	// in two lines.
	Rate   float32           ` + "`json:\"rate,omitempty\"`" + `
	Say    string            ` + "`json:\"say,omitempty\"`" + `
	Must   string            ` + "`json:\"must\"`" + `
	Theirs json.RawMessage   ` + "`json:\"theirs\"`" + `
	Maybe  json.RawMessage   ` + "`json:\"maybe,omitempty\"`" + `
}

// Rules come after what holds them.
type Rules struct {
	Ask bool ` + "`json:\"ask\"`" + `
}
`

const want = `
/**
 * Thing has one of everything.
 *
 * A path such as /api/&#42;/x must not open a comment.
 */
@Serializable
data class Thing(
    val id: Int,
    val added: String,
    val ask: Boolean,
    /** which one */
    val word: Word,
    val ` + "`this`" + `: Boolean = false,
    val at: Double? = null,
    /** null when nothing is */
    @EncodeDefault val on: Thing? = null,
    @EncodeDefault val list: List<String> = emptyList(),
    val rows: List<List<Word>> = emptyList(),
    val parts: List<List<Double>> = emptyList(),
    val names: Map<String, Long> = emptyMap(),
    val bytes: Long = 0L,
    val f: Int = 0,
    /**
     * Rate is
     * in two lines.
     */
    val rate: Double = 0.0,
    val say: String = "",
    val must: String,
    val theirs: JsonElement,
    val maybe: JsonElement? = null,
)

/** Rules come after what holds them. */
@Serializable
data class Rules(
    val ask: Boolean,
)
`

// module writes a small module and returns where its list of files is.
func module(t *testing.T, model, api string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":                  "module example.test/mod\n",
		"internal/model/model.go": model,
		"internal/api/types.go":   api,
		"tygo.yaml": `packages:
  - path: example.test/mod/internal/model
    output_path: web/model.ts
    include_files: [model.go]
    type_mappings: { time.Time: "string" }
  - path: example.test/mod/internal/api
    output_path: web/types.ts
    include_files: [types.go]
    frontmatter: |
      import * as model from "./model";
`,
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "tygo.yaml")
}

func TestEverythingAFieldCanBe(t *testing.T) {
	out := t.TempDir()
	if err := run(module(t, modelGo, typesGo), out, "a.b"); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("Types.kt"); !strings.HasSuffix(got, want) {
		t.Errorf("Types.kt:\n%s\nwant it to end in:\n%s", got, want)
	}
	model := read("Model.kt")
	for _, part := range []string{
		"\npackage a.b\n",
		"/** Word names something: \"a\", \"b\". */\ntypealias Word = String\n",
		"/** the first */\nconst val WordA: Word = \"a\"\nconst val WordB: Word = \"b\"\n",
		"// Flags of a Thing.\nconst val FlagOne: Int = 1\n/** costs $5 */\nconst val FlagTwo: Int = 2\n",
	} {
		if !strings.Contains(model, part) {
			t.Errorf("Model.kt lacks %q:\n%s", part, model)
		}
	}
	if strings.Contains(model, "Secret") || strings.Contains(model, "ref") {
		t.Errorf("Model.kt says what never crosses the wire:\n%s", model)
	}
}

// Whatever cannot be written down is an error here, not a surprise on the TV.
func TestWhatHasNoKotlin(t *testing.T) {
	const thing = "package api\n\nimport \"example.test/mod/internal/model\"\n\nvar _ model.Word\n\ntype Thing struct {\n"
	for name, c := range map[string]struct{ types, want string }{
		"a name in both packages": {strings.Replace(thing, "Thing", "Inner", 1) + "A int `json:\"a\"`\n}\n", "Inner is in example.test/mod/internal/model too"},
		"a field without a name":  {thing + "A int `json:\"a\"`\nB int\n}\n", "B has no JSON name"},
		"an unknown type":         {thing + "A any `json:\"a\"`\n}\n", "there is no Kotlin for"},
		"the same name twice":     {thing + "model.Inner\nID int `json:\"id\"`\n}\n", `"id" comes twice`},
	} {
		err := run(module(t, modelGo, c.types), t.TempDir(), "a.b")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// The list is tygo's. An entry this cannot read must not be passed over.
func TestTheListOfFiles(t *testing.T) {
	config := module(t, modelGo, typesGo)
	if err := os.WriteFile(config, []byte("packages:\n  - path: example.test/mod/internal/model\n    include_files:\n      - model.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(config, t.TempDir(), "a.b"); err == nil {
		t.Error("an entry it did not understand went by")
	}
}
