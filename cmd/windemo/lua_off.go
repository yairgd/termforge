//go:build !lua

package main

// The Lua windows are opt-in (go build -tags lua), so the default demo needs no C compiler.
func (w *windemo) addLuaWindows() error { return nil }
