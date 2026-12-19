package merge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMerge(t *testing.T) {
	tests := []struct {
		name   string
		blocks []Block
		want   string
	}{
		{
			name:   "single block keeps its blank-line structure",
			blocks: []Block{{Name: "Go", Content: "# bin\n*.exe\n\n# test\n*.test\n"}},
			want: `# Go -----------------------------------------------------------------
# bin
*.exe

# test
*.test
`,
		},
		{
			name: "duplicate patterns are dropped from later blocks",
			blocks: []Block{
				{Name: "A", Content: "*.log\n*.tmp\n"},
				{Name: "B", Content: "*.tmp\n*.bak\n"},
			},
			want: `# A ------------------------------------------------------------------
*.log
*.tmp

# B ------------------------------------------------------------------
*.bak
`,
		},
		{
			name: "a paragraph loses its comment when every pattern is a duplicate",
			blocks: []Block{
				{Name: "A", Content: "# editors\n*.swp\n"},
				{Name: "B", Content: "# editors\n*.swp\n\n# build\nbuild/\n"},
			},
			want: `# A ------------------------------------------------------------------
# editors
*.swp

# B ------------------------------------------------------------------
# build
build/
`,
		},
		{
			name: "a fully covered block keeps its header and says so",
			blocks: []Block{
				{Name: "A", Content: "*.log\n"},
				{Name: "B", Content: "*.log\n"},
			},
			want: `# A ------------------------------------------------------------------
*.log

# B ------------------------------------------------------------------
# (every pattern is already covered above)
`,
		},
		{
			name:   "comment-only paragraphs are kept",
			blocks: []Block{{Name: "A", Content: "# just a note\n\n*.log\n"}},
			want: `# A ------------------------------------------------------------------
# just a note

*.log
`,
		},
		{
			name:   "repeated blank lines between paragraphs survive",
			blocks: []Block{{Name: "A", Content: "a\n\n\n\nb\n"}},
			want: `# A ------------------------------------------------------------------
a



b
`,
		},
		{
			name:   "leading and trailing blank lines are trimmed",
			blocks: []Block{{Name: "A", Content: "\n\n*.log\n\n\n"}},
			want: `# A ------------------------------------------------------------------
*.log
`,
		},
		{
			name:   "CRLF input produces LF output",
			blocks: []Block{{Name: "A", Content: "*.log\r\n\r\n*.tmp\r\n"}},
			want: `# A ------------------------------------------------------------------
*.log

*.tmp
`,
		},
		{
			name:   "content without a trailing newline still ends with one",
			blocks: []Block{{Name: "A", Content: "*.log"}},
			want: `# A ------------------------------------------------------------------
*.log
`,
		},
		{
			name:   "an empty template is reported rather than left blank",
			blocks: []Block{{Name: "A", Content: ""}},
			want: `# A ------------------------------------------------------------------
# (every pattern is already covered above)
`,
		},
		{
			name:   "a name too long for the fill still gets a minimum of dashes",
			blocks: []Block{{Name: strings.Repeat("x", 80), Content: "*.log\n"}},
			want:   "# " + strings.Repeat("x", 80) + " --\n*.log\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Merge(tt.blocks)
			if got != tt.want {
				t.Errorf("Merge() mismatch\n--- got ---\n%s\n--- want ---\n%s", got, tt.want)
			}
		})
	}
}

// Headers pad to a fixed width so a run of blocks lines up visually.
func TestMergeHeaderWidth(t *testing.T) {
	for _, name := range []string{"Go", "macOS", "VisualStudioCode"} {
		got := Merge([]Block{{Name: name, Content: "*.log\n"}})
		header, _, _ := strings.Cut(got, "\n")
		if len(header) != headerWidth {
			t.Errorf("header for %q is %d chars, want %d:\n%s", name, len(header), headerWidth, header)
		}
	}
}

// Leading whitespace is significant to Git, including before a #.
func TestMergePreservesSignificantWhitespace(t *testing.T) {
	got := Merge([]Block{{Name: "A", Content: "*.log\n  *.log  \n  #file\n\\#literal\n\\!literal\n"}})
	for _, want := range []string{"*.log\n", "  *.log  \n", "  #file\n", "\\#literal\n", "\\!literal\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestMergePreservesRepeatedRulesAfterOverrides(t *testing.T) {
	for _, rules := range []string{
		"*.log\n!important.log\n*.log\n",
		"!important.log\n*.log\n!important.log\n",
	} {
		got := Merge([]Block{{Name: "A", Content: rules}})
		if !strings.HasSuffix(got, rules) {
			t.Errorf("rule order changed: %q, want suffix %q", got, rules)
		}
	}
	got := Merge([]Block{
		{Name: "A", Content: "*.log\n"},
		{Name: "B", Content: "!important.log\n"},
		{Name: "C", Content: "*.log\n"},
	})
	if strings.Count(got, "*.log\n") != 2 {
		t.Errorf("last rule was lost across blocks: %q", got)
	}
}

func TestMergePreservesInterCharacterCarriageReturn(t *testing.T) {
	// The macOS template really does contain Icon[\r], a character class
	// holding a carriage return. Trimming line endings must not touch it.
	got := Merge([]Block{{Name: "macOS", Content: "Icon[\r]\n"}})
	if !strings.Contains(got, "Icon[\r]") {
		t.Errorf("carriage return inside the line was lost:\n%q", got)
	}
}

func TestMergeNoBlocks(t *testing.T) {
	got := Merge(nil)
	if got != "" {
		t.Errorf("got %q, want empty string", got)
	}
}

// Compare actual Git decisions for the original rules and merged output.
func TestMergePreservesGitIgnoreDecisions(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Dir = dir
		return cmd
	}
	if out, err := run("init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	blocks := []Block{
		{Name: "A", Content: "*.log\n!important.log\n"},
		{Name: "B", Content: "*.log\n!special.log\n  special.log\n  #file\n"},
	}
	paths := []string{"important.log", "special.log", "  special.log", "  #file", "regular.txt"}
	decisions := func(content string) []bool {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		var ignored []bool
		for _, path := range paths {
			err := run("-c", "core.excludesfile="+filepath.Join(dir, "no-global-ignore"), "check-ignore", "-q", "--no-index", "--", path).Run()
			if err == nil {
				ignored = append(ignored, true)
				continue
			}
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
				t.Fatalf("git check-ignore %q: %v", path, err)
			}
			ignored = append(ignored, false)
		}
		return ignored
	}
	want := decisions(blocks[0].Content + blocks[1].Content)
	got := decisions(Merge(blocks))
	for i, path := range paths {
		if got[i] != want[i] {
			t.Errorf("%q ignored = %v, want %v", path, got[i], want[i])
		}
	}
}
