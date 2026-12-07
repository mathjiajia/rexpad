package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"slices"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/sys/unix"
)

// The design uses SF Pro Text. macOS ships it as a variable font that
// x/image can't instance, so prefer the static OTFs from Apple's SF Pro
// download (developer.apple.com/fonts), then other sans fonts, then Go's
// bundled fonts so the viewer always draws something.
var (
	regularCandidates = []string{
		"/Library/Fonts/SF-Pro-Text-Regular.otf",
		os.ExpandEnv("$HOME/Library/Fonts/SF-Pro-Text-Regular.otf"),
		"/usr/share/fonts/TTF/Inter-Regular.ttf",
		"/usr/share/fonts/truetype/inter/Inter-Regular.ttf",
		"/usr/share/fonts/inter/Inter-Regular.otf",
	}
	boldCandidates = []string{
		"/Library/Fonts/SF-Pro-Text-Bold.otf",
		os.ExpandEnv("$HOME/Library/Fonts/SF-Pro-Text-Bold.otf"),
		"/usr/share/fonts/TTF/Inter-Bold.ttf",
		"/usr/share/fonts/truetype/inter/Inter-Bold.ttf",
		"/usr/share/fonts/inter/Inter-Bold.otf",
	}
)

type fontSet struct {
	regular, bold []*opentype.Font
	mu            sync.Mutex
	faces         map[faceKey]font.Face
}

type faceKey struct {
	bold bool
	size float64
}

type fontFile struct{ Path, Name string }

// open maps the file rather than reading it: fallback fonts can be large
// (PingFang.ttc is 78 MB), and only the tables and glyphs in use get paged
// in. A collection yields its face named file.Name.
func (file fontFile) open() *opentype.Font {
	fd, err := os.Open(file.Path)
	if err != nil {
		return nil
	}
	defer fd.Close()
	info, err := fd.Stat()
	if err != nil {
		return nil
	}
	// Each weight gets a private view of the collection header. Glyph tables
	// stay file-backed, even when regular and bold share a large collection.
	data, err := unix.Mmap(int(fd.Fd()), 0, int(info.Size()), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE)
	if err != nil {
		return nil
	}
	if f := file.parse(data); f != nil {
		return f
	}
	unix.Munmap(data)
	return nil
}

func (file fontFile) parse(data []byte) *opentype.Font {
	if f, err := opentype.Parse(data); err == nil {
		return f
	}
	if collection, err := opentype.ParseCollection(data); err == nil {
		return file.collectionFont(collection)
	}
	if len(data) < 12 || string(data[:4]) != "ttcf" {
		return nil
	}
	count := binary.BigEndian.Uint32(data[8:])
	if uint64(count) > uint64((len(data)-12)/4) {
		return nil
	}
	// x/image caps the number of faces per TTC. Expose one offset at a time
	// in the private header. All table offsets still address the original file.
	offsets := data[12 : 12+4*int(count)]
	binary.BigEndian.PutUint32(data[8:], 1)
	for i := 0; i < len(offsets); i += 4 {
		copy(data[12:16], offsets[i:i+4])
		collection, err := opentype.ParseCollection(data)
		if err != nil {
			continue
		}
		if f := file.collectionFont(collection); f != nil {
			return f
		}
	}
	return nil
}

func (file fontFile) collectionFont(collection *opentype.Collection) *opentype.Font {
	for i := 0; i < collection.NumFonts(); i++ {
		f, err := collection.Font(i)
		if err != nil {
			continue
		}
		if file.Name == "" {
			return f // a font-file override has no face name
		}
		if name, _ := f.Name(nil, sfnt.NameIDPostScript); name == file.Name {
			return f
		}
	}
	return nil
}

// loadFont returns the font in $env and every one of configured that opened,
// in order: faces fall back through them for missing glyphs. With none, it
// returns the first candidate that loads, else fallback.
func loadFont(env string, configured []fontFile, opened map[fontFile]*opentype.Font, candidates []string, fallback []byte) ([]*opentype.Font, error) {
	var fonts []*opentype.Font
	if path := os.Getenv(env); path != "" {
		if f := (fontFile{Path: path}).open(); f != nil {
			fonts = append(fonts, f)
		}
	}
	for _, file := range configured {
		if f := opened[file]; f != nil {
			fonts = append(fonts, f)
		}
	}
	if len(fonts) > 0 {
		return fonts, nil
	}
	for _, path := range candidates {
		if f := (fontFile{Path: path}).open(); f != nil {
			return []*opentype.Font{f}, nil
		}
	}
	f, err := opentype.Parse(fallback)
	return []*opentype.Font{f}, err
}

func loadFonts() (*fontSet, error) {
	rexRegular, rexBold := rexFonts()
	opened := openAll(slices.Concat(rexRegular, rexBold))
	regular, err := loadFont("REXPAD_FONT", rexRegular, opened, regularCandidates, goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("load regular font: %w", err)
	}
	bold, err := loadFont("REXPAD_FONT_BOLD", rexBold, opened, boldCandidates, gobold.TTF)
	if err != nil {
		return nil, fmt.Errorf("load bold font: %w", err)
	}
	return &fontSet{regular: regular, bold: bold, faces: map[faceKey]font.Face{}}, nil
}

// openAll opens files in parallel, each once (a fallback font without a bold
// is in both lists): parsing them is most of loading cached fonts.
func openAll(files []fontFile) map[fontFile]*opentype.Font {
	var distinct []fontFile
	for _, file := range files {
		if !slices.Contains(distinct, file) {
			distinct = append(distinct, file)
		}
	}
	fonts := make([]*opentype.Font, len(distinct))
	var wg sync.WaitGroup
	for i, file := range distinct {
		wg.Go(func() { fonts[i] = file.open() })
	}
	wg.Wait()
	opened := make(map[fontFile]*opentype.Font, len(distinct))
	for i, file := range distinct {
		opened[file] = fonts[i]
	}
	return opened
}

// face returns a face at size device pixels.
func (fs *fontSet) face(bold bool, size float64) font.Face {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	k := faceKey{bold, size}
	if f, ok := fs.faces[k]; ok {
		return f
	}
	src := fs.regular
	if bold {
		src = fs.bold
	}
	var faces []font.Face
	for _, srcFont := range src {
		face, err := opentype.NewFace(srcFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			panic(err)
		}
		faces = append(faces, face)
	}
	f := faces[0]
	if len(faces) > 1 {
		f = &fallbackFace{Face: f, faces: faces}
	}
	fs.faces[k] = f
	return f
}

type fallbackFace struct {
	font.Face
	faces []font.Face
}

func (f *fallbackFace) forRune(r rune) font.Face {
	for _, face := range f.faces {
		if _, ok := face.GlyphAdvance(r); ok {
			return face
		}
	}
	return f.Face
}

func (f *fallbackFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	return f.forRune(r).Glyph(dot, r)
}
func (f *fallbackFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return f.forRune(r).GlyphAdvance(r)
}
func (f *fallbackFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return f.forRune(r).GlyphBounds(r)
}
func (f *fallbackFace) Kern(a, b rune) fixed.Int26_6 {
	face := f.forRune(a)
	if face != f.forRune(b) {
		return 0
	}
	return face.Kern(a, b)
}
