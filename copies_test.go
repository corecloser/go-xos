package xos_test

// The files named go_*_windows.go are Go's own source, and this holds them
// to it: each against the source of the toolchain that runs the test, so a
// Go release that changes what was copied fails here until the copy follows.

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// copied is one file of Go's source kept in the package.
type copied struct {
	// file is the copy.
	file string
	// pkg is Go's package, whose names the copy spells with the package and
	// Go's source spells bare.
	pkg string
	// from are Go's files, under GOROOT/src.
	from []string
	// renamed gives Go's name for a function the copy names otherwise.
	renamed map[string]string
}

func copies() []copied {
	return []copied{
		{
			file: "go_syscall_windows.go",
			pkg:  "syscall",
			from: []string{
				"syscall/syscall_windows.go",
				"syscall/zsyscall_windows.go",
				"syscall/types_windows.go",
			},
			renamed: map[string]string{"syscallOpen": "Open"},
		},
		{
			file: "go_os_windows.go",
			pkg:  "os",
			from: []string{
				"os/file.go",
				"os/file_windows.go",
				"os/file_posix.go",
				"os/dir.go",
				"os/tempfile.go",
			},
		},
	}
}

// declared is what a file declares.
type declared struct {
	// funcs is each function's text from "func" to its closing brace, by
	// its name, a method's after its receiver's type and a dot.
	funcs map[string]string
	// specs is each constant, variable and type, its spaces folded, and
	// whether an xos comment is above its declaration.
	specs map[string]bool
	// spelled is each name the file takes from a package, as pkg.Name.
	spelled map[string]bool
}

// read parses a file. The text it returns has pkg's qualifier taken off, so
// that a copy reads as Go's source does.
func read(t *testing.T, path, pkg string) declared {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, raw, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}

	out := declared{funcs: map[string]string{}, specs: map[string]bool{}, spelled: map[string]bool{}}
	offset := func(pos token.Pos) int { return fset.Position(pos).Offset }

	text := func(node ast.Node) string {
		var cuts [][2]int

		ast.Inspect(node, func(n ast.Node) bool {
			selector, is := n.(*ast.SelectorExpr)
			if !is {
				return true
			}

			if from, is := selector.X.(*ast.Ident); is {
				out.spelled[from.Name+"."+selector.Sel.Name] = true

				if from.Name == pkg {
					cuts = append(cuts, [2]int{offset(from.Pos()), offset(selector.Sel.Pos())})
				}
			}

			return true
		})

		slices.SortFunc(cuts, func(a, b [2]int) int { return a[0] - b[0] })

		var kept strings.Builder

		at := offset(node.Pos())

		for _, cut := range cuts {
			kept.Write(raw[at:cut[0]])
			at = cut[1]
		}

		kept.Write(raw[at:offset(node.End())])

		return kept.String()
	}

	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			name := decl.Name.Name

			if decl.Recv != nil {
				receiver := decl.Recv.List[0].Type
				if star, is := receiver.(*ast.StarExpr); is {
					receiver = star.X
				}

				name = text(receiver) + "." + name
			}

			out.funcs[name] = text(decl)
		case *ast.GenDecl:
			if decl.Tok == token.IMPORT {
				continue
			}

			for _, spec := range decl.Specs {
				out.specs[strings.Join(strings.Fields(text(spec)), " ")] = strings.HasPrefix(decl.Doc.Text(), "xos:")
			}
		default:
		}
	}

	return out
}

// strays is each run of our lines that Go's source does not have in place
// and that no xos comment opens, with the lines of Go's it stands for.
func strays(theirs, ours []string) []string {
	// common[i][j] is how many lines theirs[i:] and ours[j:] share, in order.
	common := make([][]int, len(theirs)+1)
	for i := range common {
		common[i] = make([]int, len(ours)+1)
	}

	for i, their := range slices.Backward(theirs) {
		for j, our := range slices.Backward(ours) {
			if their == our {
				common[i][j] = common[i+1][j+1] + 1

				continue
			}

			common[i][j] = max(common[i+1][j], common[i][j+1])
		}
	}

	var out, here, gone []string

	flush := func() {
		if len(here)+len(gone) > 0 && (len(here) == 0 || !strings.HasPrefix(strings.TrimSpace(here[0]), "// xos:")) {
			out = append(out, "Go's:\n"+strings.Join(gone, "\n")+"\nhere:\n"+strings.Join(here, "\n"))
		}

		here, gone = nil, nil
	}

	i, j := 0, 0
	for i < len(theirs) || j < len(ours) {
		switch {
		case i < len(theirs) && j < len(ours) && theirs[i] == ours[j]:
			flush()

			i++
			j++
		case j < len(ours) && (i == len(theirs) || common[i][j+1] >= common[i+1][j]):
			here = append(here, ours[j])
			j++
		default:
			gone = append(gone, theirs[i])
			i++
		}
	}

	flush()

	return out
}

// TestTheCopiesAreGos: every function, constant, variable and type of a copy
// is Go's, line for line, but for what an xos comment opens; and no copy
// calls Go's package for what the package has its own of, which would read
// as Go's line and open without the share mode.
func TestTheCopiesAreGos(t *testing.T) {
	t.Parallel()

	// Skipped only where there is no go command at all, which is a test
	// binary carried to another machine: under go test there is one.
	root, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if errors.Is(err, exec.ErrNotFound) {
		t.Skipf("no go command to ask where Go's source is: %v", err)
	}

	if err != nil {
		t.Fatal(err)
	}

	src := filepath.Join(strings.TrimSpace(string(root)), "src")

	// own is each name of Go's that the package has its own of: Rename and
	// OpenRoot, which are no copy, and what the copies hold. spelled is each
	// name a copy takes from a package, with the copy.
	own := map[string]string{"os.Rename": "Rename", "os.OpenRoot": "OpenRoot"}
	spelled := map[string]string{}

	for _, c := range copies() {
		ours := read(t, c.file, c.pkg)
		theirs := declared{funcs: map[string]string{}, specs: map[string]bool{}}

		for _, from := range c.from {
			file := read(t, filepath.Join(src, filepath.FromSlash(from)), "")

			maps.Copy(theirs.funcs, file.funcs)

			for spec := range file.specs {
				theirs.specs[spec] = true
			}
		}

		for name, body := range ours.funcs {
			gos := name

			if renamed, is := c.renamed[name]; is {
				gos = renamed
				body = strings.Replace(body, "func "+name+"(", "func "+gos+"(", 1)
			}

			own[c.pkg+"."+gos] = name

			want, is := theirs.funcs[gos]
			if !is {
				t.Errorf("%s: %s is no function of Go's in %v", c.file, name, c.from)

				continue
			}

			for _, stray := range strays(strings.Split(want, "\n"), strings.Split(body, "\n")) {
				t.Errorf("%s: %s: lines that are not Go's and that no xos comment opens.\n%s", c.file, name, stray)
			}
		}

		for spec, marked := range ours.specs {
			if !marked && !theirs.specs[spec] {
				t.Errorf("%s: %q is not Go's and has no xos comment above it", c.file, spec)
			}
		}

		for name := range ours.spelled {
			spelled[name] = c.file
		}
	}

	for name, file := range spelled {
		if ours, is := own[name]; is {
			t.Errorf("%s calls %s, which the package has its own of: %s", file, name, ours)
		}
	}
}
