//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework CoreText -framework AppKit -framework Foundation
#include <stdlib.h>
char *rexFontFiles(const char *names, size_t *len);
*/
import "C"

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
	"unsafe"
)

// rexFonts returns the files of the terminal font and fallback fonts set in
// Rex, regular and bold. AppKit takes about 10 ms to find them, nearly all of
// loading the fonts, so its answer is cached until the names or a font folder
// change, or a file it named is gone.
func rexFonts() (regular, bold []fontFile) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil
	}
	names := rexFontNames(filepath.Join(home, "Library/Preferences/com.superlogical.rex.plist"))
	if len(names) == 0 {
		return nil, nil
	}
	key := strings.Join(names, "\n")
	for _, dir := range []string{filepath.Join(home, "Library/Fonts"), "/Library/Fonts"} {
		if info, err := os.Stat(dir); err == nil {
			key += "\n" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
		}
	}
	// The cache is AppKit's answer with the key after it, so a write cut
	// short never matches.
	path := filepath.Join(home, "Library/Caches/rexpad/fonts")
	if data, err := os.ReadFile(path); err == nil {
		if fields := strings.Split(string(data), "\x00"); fields[len(fields)-1] == key {
			regular, bold = fontFiles(fields)
			if exist(regular) && exist(bold) {
				return regular, bold
			}
		}
	}
	found := findFonts(names)
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		os.WriteFile(path, append(found, key...), 0o644)
	}
	return fontFiles(strings.Split(string(found), "\x00"))
}

// findFonts asks AppKit for the files of the named fonts, as fields for
// fontFiles, each NUL-terminated.
func findFonts(names []string) []byte {
	list := C.CString(strings.Join(names, "\n"))
	defer C.free(unsafe.Pointer(list))
	var n C.size_t
	data := C.rexFontFiles(list, &n)
	if data == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(data))
	return C.GoBytes(unsafe.Pointer(data), C.int(n))
}

// fontFiles reads fields in threes: a weight ("r" or "b"), a path, and a
// PostScript name. A shorter rest is ignored.
func fontFiles(fields []string) (regular, bold []fontFile) {
	for ; len(fields) >= 3; fields = fields[3:] {
		file := fontFile{Path: fields[1], Name: fields[2]}
		if fields[0] == "b" {
			bold = append(bold, file)
		} else {
			regular = append(regular, file)
		}
	}
	return regular, bold
}

func exist(files []fontFile) bool {
	for _, file := range files {
		if _, err := os.Stat(file.Path); err != nil {
			return false
		}
	}
	return true
}

// rexFontNames reads the terminal font and fallback font names from Rex's
// preferences, a binary property list: microseconds, where asking cfprefsd
// takes milliseconds. A change made in Rex reaches the file once cfprefsd
// writes it, a moment later.
func rexFontNames(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 40 || string(data[:8]) != "bplist00" {
		return nil
	}
	t := uint64(len(data) - 32) // the trailer
	p := bplist{data: data, offSize: int(data[t+6]), refSize: int(data[t+7])}
	p.count, _ = p.uint(t+8, 8)
	top, _ := p.uint(t+16, 8)
	p.table, _ = p.uint(t+24, 8)
	if p.count > uint64(len(data)) {
		return nil
	}
	kind, n, at := p.object(top)
	if kind != 0xD { // a dictionary: n key references, then n value references
		return nil
	}
	var primary string
	var fallbacks []string
	for i := range n {
		key, _ := p.str(p.ref(at, i))
		value := p.ref(at, n+i)
		switch key {
		case "Workspace.terminalFontName":
			primary, _ = p.str(value)
		case "Workspace.terminalFallbackFontNames":
			if kind, m, at := p.object(value); kind == 0xA { // an array
				for j := range m {
					if name, ok := p.str(p.ref(at, j)); ok {
						fallbacks = append(fallbacks, name)
					}
				}
			}
		}
	}
	if primary == "" {
		return fallbacks
	}
	return append([]string{primary}, fallbacks...)
}

// bplist reads objects out of a binary property list.
type bplist struct {
	data             []byte
	offSize, refSize int
	count, table     uint64 // how many objects, and where their offsets are
}

// uint is the n-byte big-endian integer at off; ok is false past the end.
func (p *bplist) uint(off uint64, n int) (v uint64, ok bool) {
	if n < 1 || n > 8 || off >= uint64(len(p.data)) || uint64(n) > uint64(len(p.data))-off {
		return 0, false
	}
	for _, b := range p.data[off : off+uint64(n)] {
		v = v<<8 | uint64(b)
	}
	return v, true
}

// ref is the i-th object reference in the list at off.
func (p *bplist) ref(off, i uint64) uint64 {
	if r, ok := p.uint(off+i*uint64(p.refSize), p.refSize); ok {
		return r
	}
	return math.MaxUint64 // no object
}

// object returns object ref's type (its marker's high nibble), length, and
// where its contents start. kind is 0 for a bad reference.
func (p *bplist) object(ref uint64) (kind byte, n, at uint64) {
	if ref >= p.count {
		return 0, 0, 0
	}
	off, ok := p.uint(p.table+ref*uint64(p.offSize), p.offSize)
	if !ok || off >= uint64(len(p.data)) {
		return 0, 0, 0
	}
	kind, n, at = p.data[off]>>4, uint64(p.data[off]&0xF), off+1
	if n == 0xF { // the length follows as an integer object
		marker, ok := p.uint(at, 1)
		if !ok || marker>>4 != 1 {
			return 0, 0, 0
		}
		size := 1 << (marker & 0xF)
		if n, ok = p.uint(at+1, size); !ok {
			return 0, 0, 0
		}
		at += 1 + uint64(size)
	}
	if n > uint64(len(p.data)) {
		return 0, 0, 0
	}
	return kind, n, at
}

// str is string object ref, ASCII or UTF-16.
func (p *bplist) str(ref uint64) (string, bool) {
	kind, n, at := p.object(ref)
	rest := uint64(len(p.data)) - at
	switch {
	case kind == 0x5 && n <= rest:
		return string(p.data[at : at+n]), true
	case kind == 0x6 && n <= rest/2:
		units := make([]uint16, n)
		for i := range units {
			units[i] = uint16(p.data[at+2*uint64(i)])<<8 | uint16(p.data[at+2*uint64(i)+1])
		}
		return string(utf16.Decode(units)), true
	}
	return "", false
}
