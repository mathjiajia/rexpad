//go:build !darwin && !linux

package main

// watchDir has no way to watch here, so the viewer looks at the list on a
// timer instead.
func watchDir(dir string) <-chan struct{} { return nil }
