//go:build lua

package main

import (
	"github.com/yairgd/termforge"
	"github.com/yairgd/termforge/internal/demo"
	"github.com/yairgd/termforge/lua"
)

// addLuaWindows adds the Lua window (matrix over console) and a Lua about window.
func (w *windemo) addLuaWindows() error {
	repaint := func() { w.PostInterrupt(struct{}{}) }
	m := &demo.Matrix{}
	demo.RegisterMatrixLua(m, repaint)
	pane, err := demo.NewLuaPane("lua", repaint)
	if err != nil {
		return err
	}
	pane.SetClipboard(w.ClipboardIO())
	go func() {
		lua.Run(pane.Slave())
		pane.Note("[Lua exited]")
	}()

	// Two tiles in a split tree: matrix on top, console in the bottom third.
	matrix := demo.NewMatrixWidget("matrix", m)
	tree := termforge.NewTileLayout(matrix)
	tree.SetEqualAlways(true)
	tree.Split(termforge.Horizontal, pane)
	tree.SetEqualAlways(false)
	if root := tree.Root(); root != nil && root.Type == termforge.NodeSplit {
		root.Ratio = 0.67
	}
	tree.FocusWidget(pane)

	console := &termforge.Window{
		Title:   "Lua",
		Rect:    termforge.NewRect(8, 1, 70, 24),
		Content: tree,
	}
	about := &termforge.Window{
		Title: "About Lua",
		Rect:  termforge.NewRect(20, 4, 54, 14),
		Content: demo.NewScrollPane("about lua",
			"Embedded C Lua 5.4 (cgo, opt-in: -tags lua).",
			"",
			"The console is Lua's own REPL on a PTY, shown",
			"in a CompositeTerminal. The mat library draws",
			"on the LED matrix above it: try",
			"  mat.plasma(100)   mat.fire(100)   help()",
			"",
			"Files involved:",
			"lua/                  C Lua + linenoise + cgo glue",
			"internal/demo/lua_pane.go    console widget",
			"internal/demo/matrix*.go     matrix + mat.* lib",
			"cmd/windemo/lua_on.go        split-tree window",
			"docs/LUA.md                  full docs",
		),
	}
	for _, win := range []*termforge.Window{console, about} {
		w.desktop.Add(win)
		w.openItems = append(w.openItems, termforge.MenuAction(win.Title, func() { w.show(win) }))
	}
	return nil
}
