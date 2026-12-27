// Command genwire writes the Kotlin types of the TV app (android/core) from the same Go files
// that tygo makes the TypeScript ones from: tygo.yaml names them, so there is one list. It uses
// nothing outside the standard library.
//
// A field that may be absent gets a default, because absent means unknown (internal/api/types.go).
// Words of an enumeration stay text, and what is unknown is the decoder's to pass over: a server
// that learned something new must not break a TV that did not.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode"
)

func main() {
	config := flag.String("config", "tygo.yaml", "the list of Go files, shared with tygo")
	out := flag.String("out", "android/core/src/main/kotlin/tallylamp/core/wire", "directory for the Kotlin files")
	pkg := flag.String("package", "tallylamp.core.wire", "their Kotlin package")
	flag.Parse()
	if err := run(*config, *out, *pkg); err != nil {
		fmt.Fprintln(os.Stderr, "genwire:", err)
		os.Exit(1)
	}
}

func run(config, out, pkg string) error {
	list, err := sources(config)
	if err != nil {
		return err
	}
	root := filepath.Dir(config)
	module, err := moduleOf(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	files, err := generate(root, module, pkg, list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(out, name), text, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// source is one entry of tygo.yaml.
type source struct {
	path  string   // import path
	dir   string   // where that is, from the top of the repo
	files []string // of that package
	kt    string   // Model.kt for model.ts
}

// sources reads the three lines per package that matter from tygo.yaml. It is no YAML reader: what
// it does not recognize as one of them it must not need, and an entry without all three is an error.
func sources(config string) ([]source, error) {
	b, err := os.ReadFile(config)
	if err != nil {
		return nil, err
	}
	var out []source
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "- path:"); ok {
			out = append(out, source{path: strings.TrimSpace(v)})
			continue
		}
		if len(out) == 0 {
			continue
		}
		s := &out[len(out)-1]
		if v, ok := strings.CutPrefix(line, "output_path:"); ok {
			name := strings.TrimSuffix(filepath.Base(strings.TrimSpace(v)), ".ts")
			s.kt = strings.ToUpper(name[:1]) + name[1:] + ".kt"
		}
		if v, ok := strings.CutPrefix(line, "include_files:"); ok {
			for f := range strings.SplitSeq(strings.Trim(strings.TrimSpace(v), "[]"), ",") {
				if f = strings.TrimSpace(f); f != "" {
					s.files = append(s.files, f)
				}
			}
		}
	}
	for _, s := range out {
		if s.path == "" || s.kt == "" || len(s.files) == 0 {
			return nil, fmt.Errorf("%s: the entry %q has no output_path or no include_files in one line", config, s.path)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s names no package", config)
	}
	return out, nil
}

func moduleOf(gomod string) (string, error) {
	b, err := os.ReadFile(gomod)
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(v), nil
		}
	}
	return "", fmt.Errorf("%s names no module", gomod)
}

// known finds the packages already read, and everything else in the standard library.
type known struct {
	ours map[string]*types.Package
	std  types.Importer
}

func (k known) Import(path string) (*types.Package, error) {
	if p := k.ours[path]; p != nil {
		return p, nil
	}
	return k.std.Import(path)
}

// generate returns the Kotlin files by name. The packages are read in the order of the list, so one
// that uses another comes after it.
func generate(root, module, pkg string, list []source) (map[string][]byte, error) {
	fset := token.NewFileSet()
	k := known{map[string]*types.Package{}, importer.ForCompiler(fset, "source", nil)}
	g := &generator{taken: map[string]string{}, structs: map[*types.TypeName]*ast.StructType{}}
	out := map[string][]byte{}
	for _, s := range list {
		var ok bool
		if s.dir, ok = strings.CutPrefix(s.path, module+"/"); !ok {
			return nil, fmt.Errorf("%s is not in the module %s", s.path, module)
		}
		var files []*ast.File
		for _, name := range s.files {
			f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(s.dir), name), nil, parser.ParseComments)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
		}
		g.info = &types.Info{Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
		conf := types.Config{Importer: k}
		p, err := conf.Check(s.path, fset, files, g.info)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.path, err)
		}
		for _, f := range files { // all of them first: one can be embedded above its own place
			ast.Inspect(f, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok {
					if st, ok := spec.Type.(*ast.StructType); ok {
						g.structs[g.info.Defs[spec.Name].(*types.TypeName)] = st
					}
				}
				return true
			})
		}
		k.ours[s.path] = p
		text, err := g.file(pkg, s, files)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.path, err)
		}
		out[s.kt] = text
	}
	return out, nil
}

type generator struct {
	info    *types.Info
	taken   map[string]string // Kotlin name to where it came from: both packages end up in one
	structs map[*types.TypeName]*ast.StructType
	b       bytes.Buffer
}

func (g *generator) file(pkg string, s source, files []*ast.File) ([]byte, error) {
	g.b.Reset()
	names := make([]string, len(s.files))
	for i, f := range s.files {
		names[i] = path.Join(s.dir, f)
	}
	fmt.Fprintf(&g.b, `// Code generated by cmd/genwire from %s. DO NOT EDIT: run "make types".
@file:OptIn(ExperimentalSerializationApi::class)
@file:Suppress("PropertyName", "ConstPropertyName")

package %s

import kotlinx.serialization.EncodeDefault
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
`, strings.Join(names, " and "), pkg)
	var errs []error
	for _, f := range files {
		for _, d := range f.Decls {
			d, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			switch d.Tok {
			case token.TYPE:
				for _, spec := range d.Specs {
					spec := spec.(*ast.TypeSpec)
					doc := spec.Doc
					if doc == nil && len(d.Specs) == 1 {
						doc = d.Doc
					}
					errs = append(errs, g.typ(s.path, spec, doc))
				}
			case token.CONST:
				errs = append(errs, g.consts(s.path, d))
			}
		}
	}
	return bytes.Clone(g.b.Bytes()), errors.Join(errs...)
}

func (g *generator) name(from, name string) error {
	if had, ok := g.taken[name]; ok {
		return fmt.Errorf("%s is in %s too, and Kotlin has one package for both", name, had)
	}
	g.taken[name] = from
	return nil
}

func (g *generator) typ(from string, spec *ast.TypeSpec, doc *ast.CommentGroup) error {
	if !spec.Name.IsExported() {
		return nil
	}
	name := spec.Name.Name
	obj := g.info.Defs[spec.Name].(*types.TypeName)
	st, isStruct := spec.Type.(*ast.StructType)
	if !isStruct {
		kt, _, err := kotlin(obj.Type().Underlying())
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := g.name(from, name); err != nil {
			return err
		}
		g.b.WriteString("\n")
		g.doc("", text(doc), text(spec.Comment))
		fmt.Fprintf(&g.b, "typealias %s = %s\n", name, kt)
		return nil
	}
	fields, err := g.fields(st, obj.Type().Underlying().(*types.Struct))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if len(fields) == 0 {
		return nil // it never crosses the wire
	}
	if err := g.name(from, name); err != nil {
		return err
	}
	g.b.WriteString("\n")
	g.doc("", text(doc), text(spec.Comment))
	fmt.Fprintf(&g.b, "@Serializable\ndata class %s(\n", name)
	for _, f := range fields {
		g.doc("    ", f.doc)
		g.b.WriteString("    ")
		if f.def != "" && !f.optional {
			g.b.WriteString("@EncodeDefault ") // Go writes it empty or not, and so must we: a PUT takes a missing one for "leave it"
		}
		fmt.Fprintf(&g.b, "val %s: %s", ident(f.json), f.kt)
		if f.def != "" {
			g.b.WriteString(" = " + f.def)
		}
		g.b.WriteString(",\n")
	}
	g.b.WriteString(")\n")
	return nil
}

type field struct {
	json, kt, def string
	optional      bool // omitempty
	doc           string
}

// fields lists what of a struct is in its JSON, embedded structs in place of themselves.
func (g *generator) fields(st *ast.StructType, t *types.Struct) ([]field, error) {
	var out []field
	i := 0 // of t, which has one entry for each name
	for _, f := range st.Fields.List {
		names := max(1, len(f.Names))
		for range names {
			v, tag := t.Field(i), reflect.StructTag(t.Tag(i))
			i++
			name, rest, _ := strings.Cut(tag.Get("json"), ",")
			if v.Embedded() && name == "" {
				in, ok := v.Type().(*types.Named)
				if !ok || g.structs[in.Obj()] == nil {
					return nil, fmt.Errorf("%s is embedded and not one of the types here", v.Name())
				}
				inner, err := g.fields(g.structs[in.Obj()], in.Underlying().(*types.Struct))
				if err != nil {
					return nil, fmt.Errorf("%s: %w", v.Name(), err)
				}
				out = append(out, inner...)
				continue
			}
			if !v.Exported() || name == "-" {
				continue
			}
			if name == "" {
				if tag.Get("json") == "" && len(out) == 0 && !tagged(st) {
					return nil, nil // a type of the server's own
				}
				return nil, fmt.Errorf("%s has no JSON name", v.Name())
			}
			kt, def, err := kotlin(v.Type())
			if err != nil {
				return nil, fmt.Errorf("%s: %w", v.Name(), err)
			}
			omit := slices.Contains(strings.Split(rest, ","), "omitempty")
			if omit && def == "" {
				def = zero(kt, v.Type())
			}
			if omit && kt == "JsonElement" {
				kt, def = "JsonElement?", "null"
			}
			out = append(out, field{name, kt, def, omit, strings.TrimSpace(text(f.Doc) + "\n" + text(f.Comment))})
		}
	}
	seen := map[string]bool{}
	for _, f := range out {
		if seen[f.json] {
			return nil, fmt.Errorf("%q comes twice", f.json)
		}
		seen[f.json] = true
	}
	return out, nil
}

func tagged(st *ast.StructType) bool {
	return slices.ContainsFunc(st.Fields.List, func(f *ast.Field) bool { return f.Tag != nil && strings.Contains(f.Tag.Value, `json:"`) })
}

// kotlin names the Kotlin type of a Go type, and the default it needs even without omitempty: Go
// writes a slice or a map that was never made as null, and a pointer to nothing too.
func kotlin(t types.Type) (kt, def string, err error) {
	switch t := t.(type) {
	case *types.Alias:
		return kotlin(types.Unalias(t))
	case *types.Named:
		o := t.Obj()
		// json.RawMessage, under the name it has since Go 1.27: what somebody else reads, passed on as it is.
		if o.Pkg() != nil && (o.Pkg().Path() == "encoding/json" || o.Pkg().Path() == "encoding/json/jsontext") {
			if o.Name() == "RawMessage" || o.Name() == "Value" {
				return "JsonElement", "", nil
			}
		}
		if o.Pkg() != nil && o.Pkg().Path() == "time" {
			switch o.Name() {
			case "Time":
				return "String", "", nil // RFC 3339, as it comes
			case "Duration":
				return "Long", "", nil
			}
		}
		if !o.Exported() {
			return "", "", fmt.Errorf("%s has no name outside its package", o.Name())
		}
		return o.Name(), "", nil
	case *types.Pointer:
		kt, _, err = kotlin(t.Elem())
		return kt + "?", "null", err
	case *types.Slice:
		kt, _, err = kotlin(t.Elem())
		return "List<" + kt + ">", "emptyList()", err
	case *types.Array:
		kt, _, err = kotlin(t.Elem())
		return "List<" + kt + ">", "", err
	case *types.Map:
		key, _, err := kotlin(t.Key())
		if err != nil {
			return "", "", err
		}
		kt, _, err = kotlin(t.Elem())
		return "Map<" + key + ", " + kt + ">", "emptyMap()", err
	case *types.Basic:
		switch info := t.Info(); {
		case info&types.IsString != 0:
			return "String", "", nil
		case info&types.IsBoolean != 0:
			return "Boolean", "", nil
		case info&types.IsFloat != 0:
			return "Double", "", nil
		case t.Kind() == types.Int64 || t.Kind() == types.Uint32:
			return "Long", "", nil
		case info&types.IsInteger != 0 && t.Kind() != types.Uint64 && t.Kind() != types.Uintptr:
			return "Int", "", nil
		}
	}
	return "", "", fmt.Errorf("there is no Kotlin for %s", t)
}

// zero is what a field that omitempty left out had.
func zero(kt string, t types.Type) string {
	if b, ok := t.Underlying().(*types.Basic); ok {
		switch info := b.Info(); {
		case info&types.IsString != 0:
			return `""`
		case info&types.IsBoolean != 0:
			return "false"
		case info&types.IsFloat != 0:
			return "0.0"
		case kt == "Long" || b.Kind() == types.Int64:
			return "0L"
		case info&types.IsInteger != 0:
			return "0"
		}
	}
	return "" // omitempty leaves no struct out, nor an array
}

func (g *generator) consts(from string, d *ast.GenDecl) error {
	var errs []error
	first := true
	for _, spec := range d.Specs {
		spec := spec.(*ast.ValueSpec)
		for _, id := range spec.Names {
			if !id.IsExported() {
				continue
			}
			c := g.info.Defs[id].(*types.Const)
			if err := g.name(from, id.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			var kt, val string
			switch c.Val().Kind() {
			case constant.String:
				kt, val = "String", quote(constant.StringVal(c.Val()))
			case constant.Int:
				kt, val = "Int", c.Val().ExactString()
			default:
				errs = append(errs, fmt.Errorf("%s: no Kotlin for this constant", id.Name))
				continue
			}
			if n, ok := c.Type().(*types.Named); ok {
				kt = n.Obj().Name()
			}
			if first {
				g.b.WriteString("\n")
				if len(d.Specs) > 1 && d.Doc != nil {
					for line := range strings.Lines(text(d.Doc)) {
						fmt.Fprintf(&g.b, "// %s\n", strings.TrimSpace(line))
					}
				}
				first = false
			}
			g.doc("", text(spec.Doc), text(spec.Comment))
			fmt.Fprintf(&g.b, "const val %s: %s = %s\n", id.Name, kt, val)
		}
	}
	return errors.Join(errs...)
}

func text(c *ast.CommentGroup) string {
	if c == nil {
		return ""
	}
	return strings.TrimSpace(c.Text())
}

// doc writes Go comments as KDoc.
func (g *generator) doc(indent string, parts ...string) {
	parts = slices.DeleteFunc(parts, func(s string) bool { return s == "" })
	if len(parts) == 0 {
		return
	}
	// Kotlin's comments nest, so an opening inside one counts as much as a closing.
	s := strings.NewReplacer("*/", "*&#47;", "/*", "/&#42;").Replace(strings.Join(parts, "\n"))
	if !strings.Contains(s, "\n") {
		fmt.Fprintf(&g.b, "%s/** %s */\n", indent, s)
		return
	}
	fmt.Fprintf(&g.b, "%s/**\n", indent)
	for line := range strings.Lines(s) {
		g.b.WriteString(strings.TrimRight(indent+" * "+strings.TrimRight(line, "\n"), " ") + "\n")
	}
	fmt.Fprintf(&g.b, "%s */\n", indent)
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "\n", `\n`).Replace(s) + `"`
}

// Kotlin's hard keywords; the soft ones are names like any other.
var keywords = []string{"as", "break", "class", "continue", "do", "else", "false", "for", "fun", "if", "in", "interface", "is", "null",
	"object", "package", "return", "super", "this", "throw", "true", "try", "typealias", "typeof", "val", "var", "when", "while"}

func ident(s string) string {
	plain := s != "" && !unicode.IsDigit(rune(s[0])) && !strings.ContainsFunc(s, func(r rune) bool {
		return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if !plain || slices.Contains(keywords, s) {
		return "`" + s + "`"
	}
	return s
}
