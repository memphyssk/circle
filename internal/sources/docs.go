package sources

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

var slideName = regexp.MustCompile(`^ppt/slides/slide([0-9]+)\.xml$`)

func Document(name string, data []byte) (string, error) {
	if len(data) > MaxUpload {
		return "", errors.New("Choose a document up to 24 MB.")
	}
	ext := strings.ToLower(filepath.Ext(name))
	var text string
	switch ext {
	case ".txt", ".md", ".markdown":
		if !utf8.Valid(data) || bytes.Contains(data, []byte{0}) {
			return "", errors.New("This document needs to be UTF-8 text.")
		}
		text = strings.TrimPrefix(string(data), "\uFEFF")
	case ".docx", ".pptx":
		r, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if e != nil || len(r.File) > 5000 {
			return "", errors.New("Cannot read the Office document. Save a plain text copy instead.")
		}
		type part struct {
			file  *zip.File
			index int
		}
		var parts []part
		for _, f := range r.File {
			if ext == ".docx" && f.Name == "word/document.xml" {
				parts = append(parts, part{f, 0})
			}
			if m := slideName.FindStringSubmatch(f.Name); ext == ".pptx" && m != nil {
				i, _ := strconv.Atoi(m[1])
				parts = append(parts, part{f, i})
			}
		}
		sort.Slice(parts, func(i, j int) bool { return parts[i].index < parts[j].index })
		var b strings.Builder
		remaining := int64(12 << 20)
		for _, p := range parts {
			if p.file.UncompressedSize64 > uint64(remaining) {
				return "", errors.New("The document has too much text. Export a smaller section.")
			}
			f, e := p.file.Open()
			if e != nil {
				return "", errors.New("Cannot open this document.")
			}
			fragment, err := io.ReadAll(io.LimitReader(f, remaining+1))
			f.Close()
			remaining -= int64(len(fragment))
			if err != nil || remaining < 0 {
				return "", errors.New("The compressed document is invalid or too large.")
			}
			dec := xml.NewDecoder(bytes.NewReader(fragment))
			for {
				token, err := dec.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					return "", errors.New("Could not read this document’s text.")
				}
				switch t := token.(type) {
				case xml.StartElement:
					if t.Name.Local == "t" {
						var s string
						if dec.DecodeElement(&s, &t) != nil {
							return "", errors.New("Invalid Office text.")
						}
						b.WriteString(s)
					}
					if t.Name.Local == "tab" || t.Name.Local == "br" {
						b.WriteByte(' ')
					}
				case xml.EndElement:
					if t.Name.Local == "p" {
						b.WriteByte('\n')
					}
				}
			}
			b.WriteByte('\n')
		}
		text = b.String()
	default:
		return "", errors.New("Choose TXT, Markdown, DOCX or PPTX.")
	}
	text = strings.TrimSpace(clean(text))
	if text == "" {
		return "", errors.New("No readable text. Try a plain text export.")
	}
	if utf8.RuneCountInString(text) > MaxNote {
		return "", errors.New("Save a smaller excerpt of up to 100,000 characters.")
	}
	return text, nil
}

// iOS may wrap a media-free export in a zip. Never extract arbitrary files.
func WhatsAppFile(name string, data []byte, order string) (Chat, error) {
	if strings.ToLower(filepath.Ext(name)) != ".zip" {
		return WhatsApp(data, order)
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	invalid := errors.New("Select the single WhatsApp chat TXT file from the archive.")
	if err != nil || len(r.File) > 1500 {
		return Chat{}, invalid
	}
	var match *zip.File
	for _, item := range r.File {
		if strings.EqualFold(filepath.Ext(item.Name), ".txt") && !strings.HasPrefix(item.Name, "__MACOSX/") {
			if match != nil || item.UncompressedSize64 > MaxUpload {
				return Chat{}, invalid
			}
			match = item
		}
	}
	if match == nil {
		return Chat{}, invalid
	}
	f, err := match.Open()
	if err != nil {
		return Chat{}, invalid
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, MaxUpload+1))
	if err != nil || len(data) > MaxUpload {
		return Chat{}, invalid
	}
	return WhatsApp(data, order)
}
