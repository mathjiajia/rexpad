//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework CoreText -framework AppKit -framework Foundation
#include <stdlib.h>
char *rexFontFiles(int bold);
*/
import "C"

import (
	"encoding/json"
	"unsafe"
)

func rexFonts(bold bool) []fontFile {
	var weight C.int
	if bold {
		weight = 1
	}
	data := C.rexFontFiles(weight)
	if data == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(data))
	var files []fontFile
	if json.Unmarshal([]byte(C.GoString(data)), &files) != nil {
		return nil
	}
	return files
}
