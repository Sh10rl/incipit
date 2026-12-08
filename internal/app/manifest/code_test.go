package manifest

import (
	"testing"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// openCode opens a page on a code block in go, holding text.
func openCode(t *testing.T, text string) *page {
	t.Helper()
	p := open(t)
	p.typeText("```go")
	p.do(vocab.Break{})
	p.do(vocab.Paste{Text: text})
	return p
}

// Return starts the new line where the line it leaves starts, a level in
// after an opening bracket, whose closer goes on a line of its own.
func TestReturnInCodeKeepsTheIndentation(t *testing.T) {
	p := openCode(t, "func f() {\n    x := 1")
	p.do(vocab.Break{})
	p.typeText("y")
	p.want("page(code(func f() {\n    x := 1\n    y))")

	p = open(t)
	p.typeText("```go")
	p.do(vocab.Break{})
	p.typeText("if x {")
	p.do(vocab.Break{})
	p.typeText("y")
	p.want("page(code(if x {\n    y\n}))")
}

// Return past the code's end, in its closing fence, opens a paragraph
// after the block rather than a line in it.
func TestReturnInTheClosingFenceLeavesTheCode(t *testing.T) {
	p := openCode(t, "x")
	for range 4 {
		p.do(right)
	}
	p.do(vocab.Break{})
	p.typeText("after")
	p.want("page(code(x) paragraph(after))")
}

// SelectScope in code selects the code, then the block with its fences,
// whole, as a node: a delete takes it at once, as it takes a figure.
func TestSelectAllInCodeSelectsTheCodeThenTheBlock(t *testing.T) {
	p := openCode(t, "a\nb")
	for range 3 {
		p.do(vocab.Break{})
	}
	p.typeText("after")
	p.do(vocab.Place{Stop: doc.CaretAt(doc.At(doc.SlotRef{Node: p.e.Snapshot().Root().Slot(0).Child(0).ID()}, 1))})
	p.do(vocab.SelectScope{})
	from, to := p.selectedRange()
	if from.Offset != 0 || to.Offset != 3 || from.Node == p.e.Snapshot().Root().ID() {
		t.Fatalf("first select-all %v..%v, want the code", from, to)
	}
	if d := p.e.Decorations(1); len(d.Paints) == 0 || d.Paints[0].Covers[0].Whole {
		t.Fatalf("the code alone is not the block whole: %+v", d.Paints)
	}
	p.do(vocab.SelectScope{})
	if v, _ := p.e.View(1); v.Selection.Kind != doc.SelectNode {
		t.Fatalf("second select-all %+v, want the block as a node", v.Selection)
	}
	if covers := p.e.Decorations(1).Paints[0].Covers; len(covers) != 1 || !covers[0].Whole {
		t.Fatalf("second select-all covers %+v, want the block whole", covers)
	}
	p.do(vocab.Break{})
	p.want("page(code(a\nb) paragraph() paragraph(after))")
	p.do(vocab.Undo{})
	p.do(backspace)
	p.want("page(paragraph(after))")
}

// A delete of the code selected whole takes the code and keeps its block,
// as a range takes the text it covers.
func TestDeletingTheSelectedCodeKeepsTheBlock(t *testing.T) {
	p := openCode(t, "a\nb")
	for range 3 {
		p.do(vocab.Break{})
	}
	p.typeText("after")
	p.do(vocab.Place{Stop: doc.CaretAt(doc.At(doc.SlotRef{Node: p.e.Snapshot().Root().Slot(0).Child(0).ID()}, 1))})
	p.do(vocab.SelectScope{})
	p.do(backspace)
	p.want("page(code() paragraph(after))")
}

// Backspace after a code block holds it first, whole, as after a figure;
// the next takes it.
func TestBackspaceAfterCodeHoldsItFirst(t *testing.T) {
	p := openCode(t, "x")
	for range 3 {
		p.do(vocab.Break{})
	}
	p.typeText("y")
	p.do(left)
	p.do(backspace)
	p.want("page(code(x) paragraph(y))")
	armed := false
	for _, pt := range p.e.Decorations(1).Paints {
		if pt.Group == vocab.GroupArmed && len(pt.Covers) == 1 && pt.Covers[0].Whole {
			armed = true
		}
	}
	if !armed {
		t.Fatalf("paints %+v, want the code held whole", p.e.Decorations(1).Paints)
	}
	p.do(backspace)
	p.want("page(paragraph(y))")
}

func TestBackspaceOnCodeFencesRequiresConfirmation(t *testing.T) {
	const body = "tea\nbread"
	for _, side := range []string{"opening", "closing"} {
		t.Run(side, func(t *testing.T) {
			p := openCode(t, body)
			block := p.e.Snapshot().Root().Slot(0).Child(0)
			slot := doc.SlotRef{Node: block.ID()}
			at := doc.CaretAt(doc.At(slot, 0))
			stops, _ := p.e.Stops(1)
			first, _ := stops.Around(at.Pos)
			if side == "closing" {
				at.Pos = doc.At(slot, len(body))
				_, last := stops.Around(at.Pos)
				first = last - len(profile.FenceSpelling)
			}
			for tick := 1; tick <= len(profile.FenceSpelling); tick++ {
				at.Stop = first + tick
				p.do(vocab.Place{Stop: at})
				p.do(backspace)
				p.want("page(code(" + body + "))")
				if p.head() != at || p.armed() != 2 {
					t.Fatalf("after tick %d: caret %+v, armed signs %d; want %+v and both fences", tick, p.head(), p.armed(), at)
				}
				p.do(backspace)
				p.want("page(paragraph(" + body + "))")
				if p.armed() != 0 {
					t.Fatal("fence confirmation still visible after removal")
				}
				p.do(vocab.Undo{})
				p.want("page(code(" + body + "))")
				if got := profile.CodeInfo(p.e.Snapshot().Root().Slot(0).Child(0)); got != "go" {
					t.Fatalf("undo restored language %q, want go", got)
				}
			}
		})
	}
}

func TestCodeFenceBackspaceCanBeCancelled(t *testing.T) {
	p := openCode(t, "bread")
	slot := doc.SlotRef{Node: p.e.Snapshot().Root().Slot(0).Child(0).ID()}
	start, end := doc.At(slot, 0), doc.At(slot, len("bread"))
	p.do(vocab.Place{Stop: doc.CaretAt(start)})
	p.do(backspace) // At the body start this would unfence the block.
	if p.armed() != 2 {
		t.Fatal("Backspace at body start did not mark the fences")
	}
	p.do(vocab.Place{Stop: doc.Caret{Pos: end, Stop: 2}})
	if p.armed() != 0 {
		t.Fatal("moving to the other fence kept the confirmation")
	}
	p.do(backspace)
	p.want("page(code(bread))")
	p.do(vocab.Type{Text: "s"})
	p.want("page(code(breads))")
	if p.armed() != 0 {
		t.Fatal("typing kept the confirmation")
	}
}

func TestCodeFenceBackspaceEditsLabelAndBodyNormally(t *testing.T) {
	p := openCode(t, "tea")
	slot := doc.SlotRef{Node: p.e.Snapshot().Root().Slot(0).Child(0).ID()}
	p.do(vocab.Place{Stop: doc.Caret{Pos: doc.At(slot, 0), Stop: -1}}) // End of "go".
	p.do(backspace)
	if info := profile.CodeInfo(p.e.Snapshot().Root().Slot(0).Child(0)); info != "g" {
		t.Fatalf("language after Backspace = %q, want g", info)
	}
	end := doc.CaretAt(doc.At(slot, len("tea")))
	p.do(vocab.Place{Stop: doc.Caret{Pos: end.Pos, Stop: 1}}) // Before the first closing backtick.
	p.do(backspace)
	if p.head() != end || p.armed() != 0 {
		t.Fatal("Backspace before the closing backticks should move to the end of the code")
	}
	p.do(backspace)
	p.want("page(code(te))")
}

func TestWordBackspaceInCodeFenceKeepsTheBlock(t *testing.T) {
	const body = "# Monday\nbring tea"
	p := open(t)
	p.typeText("```bash")
	p.do(vocab.Break{})
	p.do(vocab.Paste{Text: body})
	code := func() *doc.Node { return p.e.Snapshot().Root().Slot(0).Child(0) }
	endOfLabel := doc.Caret{Pos: doc.At(doc.SlotRef{Node: code().ID()}, 0), Stop: -1}
	p.do(vocab.Place{Stop: endOfLabel})
	deleteWord := vocab.Delete{Unit: vocab.ByWord, Dir: vocab.Backward}
	p.do(deleteWord)
	p.want("page(code(" + body + "))")
	if info := profile.CodeInfo(code()); info != "" {
		t.Fatalf("word Backspace left language %q, want an empty label", info)
	}
	p.do(deleteWord) // The empty label has no preceding word.
	p.typeText("go")
	p.want("page(code(" + body + "))")
	if info := profile.CodeInfo(code()); info != "go" {
		t.Fatalf("typing after clearing the label set language %q, want go", info)
	}
}

func TestBackspaceOnAnEmptyCodeFence(t *testing.T) {
	p := open(t)
	p.typeText("```")
	p.do(vocab.Break{})
	slot := doc.SlotRef{Node: p.e.Snapshot().Root().Slot(0).Child(0).ID()}
	p.do(vocab.Place{Stop: doc.Caret{Pos: doc.At(slot, 0), Stop: -1}})
	p.do(backspace)
	p.want("page(code())")
	p.do(backspace)
	p.want("page(paragraph())")
}

func (p *page) selectedRange() (doc.Pos, doc.Pos) {
	p.t.Helper()
	v, _ := p.e.View(1)
	return v.Selection.Anchor.Pos, v.Selection.Head.Pos
}

// In a code block's opening fence, Leave (Tab) goes to the start of the first
// code line and guides it there; Nest never indents the code from a fence.
func TestTabInCodeFenceLeavesIntoFirstLineWithoutIndenting(t *testing.T) {
	p := openCode(t, "<div>")
	codeID := p.e.Snapshot().Root().Slot(0).Child(0).ID()
	p.do(vocab.Place{Stop: doc.CaretAt(doc.At(doc.SlotRef{Node: codeID}, 0))})
	// Step back into the opening fence, right after the language name.
	p.do(left)
	g, ok := guideFor(p, "core.leave")
	if !ok {
		t.Fatalf("in opening fence, core.leave guide missing: %+v", p.e.Decorations(1).Guides)
	}
	if want := (doc.Caret{Pos: doc.At(doc.SlotRef{Node: codeID}, 0)}); g.At != want {
		t.Fatalf("core.leave guide at %+v, want %+v", g.At, want)
	}
	if _, ok := guideFor(p, "lists.nest"); ok {
		t.Fatalf("in opening fence, lists.nest should not be guided: %+v", p.e.Decorations(1).Guides)
	}
	// Nesting directly from the fence does not indent the code below.
	p.do(profile.Nest{Dir: vocab.Forward})
	p.want("page(code(<div>))")
	// Among the opening backticks, neither Leave nor Nest alters the code.
	for range 3 {
		p.do(left)
	}
	if _, ok := guideFor(p, "core.leave"); ok {
		t.Fatalf("among opening backticks, core.leave should not be guided: %+v", p.e.Decorations(1).Guides)
	}
	p.do(profile.Nest{Dir: vocab.Forward})
	p.want("page(code(<div>))")
	// Back in the info string, Leave lands at the start of the first code line.
	for range 3 {
		p.do(right)
	}
	p.do(vocab.Leave{})
	if v, _ := p.e.View(1); v.Selection.Head != (doc.Caret{Pos: doc.At(doc.SlotRef{Node: codeID}, 0)}) {
		t.Fatalf("after Leave, caret = %+v, want start of first code line", v.Selection.Head)
	}
	p.want("page(code(<div>))")
}
