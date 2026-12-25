package liarchive

import (
	"bufio"
	"encoding/binary"
	"encoding/csv"
	"io"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// The byte budget resets after each successful CSV read. This also bounds
// unterminated multiline fields, including those inside compressed members.
type recordLimit struct {
	r    io.Reader
	left int
}

func (b *recordLimit) Read(p []byte) (int, error) {
	if b.left < utf8.UTFMax {
		return 0, errRecord
	}
	n, e := b.r.Read(p[:min(b.left, len(p))])
	b.left -= n
	return n, e
}

// Decode UTF-16 with a BOM, or plain UTF-8 with Windows-1252 fallback for
// invalid single bytes. Normalize old Mac CR, CRLF and LF for encoding/csv.
type decoder struct {
	src    *bufio.Reader
	order  binary.ByteOrder
	cr     bool
	legacy bool
}

func newDecoder(r io.Reader) *decoder {
	d := &decoder{src: bufio.NewReaderSize(r, 32<<10)}
	pre, _ := d.src.Peek(3)
	switch {
	case strings.HasPrefix(string(pre), "\xef\xbb\xbf"):
		d.src.Discard(3)
	case strings.HasPrefix(string(pre), "\xff\xfe"):
		d.src.Discard(2)
		d.order = binary.LittleEndian
	case strings.HasPrefix(string(pre), "\xfe\xff"):
		d.src.Discard(2)
		d.order = binary.BigEndian
	}
	return d
}
func (d *decoder) unit() (rune, error) {
	var u [2]byte
	_, e := io.ReadFull(d.src, u[:])
	return rune(d.order.Uint16(u[:])), e
}

var cp1252 = []rune("€�‚ƒ„…†‡ˆ‰Š‹Œ�Ž��‘’“”•–—˜™š›œ�žŸ")

func (d *decoder) next() (rune, error) {
	if d.order != nil {
		r, e := d.unit()
		if e == nil && utf16.IsSurrogate(r) {
			lo, err := d.unit()
			if err != nil {
				return 0, errRecord
			}
			r = utf16.DecodeRune(r, lo)
			if r == utf8.RuneError {
				return 0, errRecord
			}
		}
		return r, e
	}
	r, n, e := d.src.ReadRune()
	if r == utf8.RuneError && n == 1 && e == nil {
		d.src.UnreadRune()
		v, _ := d.src.ReadByte()
		d.legacy = true
		if v >= 128 && v < 160 {
			return cp1252[v-128], nil
		}
		return rune(v), nil
	}
	return r, e
}
func (d *decoder) Read(p []byte) (int, error) {
	n := 0
	for len(p)-n >= utf8.UTFMax {
		v, err := d.next()
		if err != nil {
			return n, err
		}
		if v == 0 {
			return n, errRecord
		}
		if d.cr && v == '\n' {
			d.cr = false
			continue
		}
		d.cr = v == '\r'
		if d.cr {
			v = '\n'
		}
		n += utf8.EncodeRune(p[n:], v)
	}
	return n, nil
}

func key(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

type header map[string]int
type row struct {
	cols   header
	fields []string
}

func (r row) get(names ...string) string {
	for _, name := range names {
		if i, ok := r.cols[name]; ok && i < len(r.fields) {
			if v := strings.TrimSpace(r.fields[i]); v != "" {
				return v
			}
		}
	}
	return ""
}

// LinkedIn includes free-form Notes before the header in Connections.csv.
// Inspect physical lines until the expected column names appear. Parse data
// rows separately with encoding/csv so quoted commas and newlines survive.
func readHeader(br *bufio.Reader, file string) (header, rune, string, error) {
	for i := 0; i < 48; i++ {
		line, e := br.ReadString('\n')
		if e != nil && e != io.EOF {
			return nil, 0, "", errRecord
		}
		if len(line) > 0 {
			for _, sep := range []rune{',', ';', '\t'} {
				rd := csv.NewReader(strings.NewReader(strings.TrimSpace(line)))
				rd.Comma = sep
				rd.TrimLeadingSpace = true
				fields, err := rd.Read()
				if err != nil || len(fields) > 256 {
					continue
				}
				h := header{}
				for j, f := range fields {
					if k := key(f); k != "" {
						if _, exists := h[k]; !exists {
							h[k] = j
						}
					}
				}
				found := detect(h)
				if file == "Profile.csv" && found == "Connections.csv" {
					_, ok := h["firstname"]
					if ok {
						found = file
					}
				}
				if file == "Email Addresses.csv" && len(h) == 1 {
					if _, ok := h["emailaddress"]; ok {
						found = file
					}
				}
				if file == "Positions.csv" {
					_, co := h["companyname"]
					_, ti := h["title"]
					if co && ti {
						found = file
					}
				}
				if found != "" && (file == "" || file == found) {
					return h, sep, found, nil
				}
			}
		}
		if e == io.EOF {
			break
		}
	}
	return nil, 0, "", nil
}
func detect(h header) string {
	has := func(words ...string) bool {
		for _, s := range words {
			if _, ok := h[s]; ok {
				return true
			}
		}
		return false
	}
	switch {
	case has("conversationid", "conversationtitle", "senderprofileurl", "recipientprofileurls", "content") && has("from", "content", "sender"):
		return "messages.csv"
	case has("invitertype", "inviterprofileurl", "inviteeprofileurl", "direction", "sentat") && has("from", "to", "inviter", "invitee"):
		return "Invitations.csv"
	case has("sharecommentary", "sharelink", "sharedurl", "postcontent"):
		return "Shares.csv"
	case has("reaction", "type", "reactiontype") && has("date", "link"):
		return "Reactions.csv"
	case has("message", "comment", "commentary") && has("date", "link"):
		return "Comments.csv"
	case has("headline", "summary", "maidenname", "industry") && !has("connectedon"):
		return "Profile.csv"
	case has("startedon", "finishedon", "startdate", "enddate") && has("companyname", "company", "title"):
		return "Positions.csv"
	case has("firstname", "lastname", "givenname", "familyname", "prénom", "vorname", "nombre", "имя", "фамилия", "connectedon", "connectiondate") && len(h) >= 2:
		return "Connections.csv"
	case has("emailaddress", "email") && has("primary", "isprimary", "confirmed", "verified"):
		return "Email Addresses.csv"
	case has("skill", "skillname") || has("name") && len(h) == 1:
		return "Skills.csv"
	}
	return ""
}

func (a *Archive) readCSV(file string, src io.Reader) error {
	dec := newDecoder(src)
	b := &recordLimit{dec, maxRecord}
	br := bufio.NewReader(b)
	h, sep, found, e := readHeader(br, file)
	if e != nil {
		return e
	}
	if h == nil {
		if file != "" {
			a.warn(file + " had no recognized header and was skipped.")
		}
		return nil
	}
	file = found
	rd := csv.NewReader(br)
	rd.Comma = sep
	rd.FieldsPerRecord = -1
	rd.TrimLeadingSpace = true
	rd.ReuseRecord = true
	for {
		b.left = maxRecord
		fields, e := rd.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return errRecord
		}
		if len(fields) > 256 {
			a.Skipped++
			continue
		}
		if !a.add(file, row{h, fields}) {
			a.Skipped++
		}
		if len(a.Connections) > MaxConnections || len(a.Activities) > MaxActivities || len(a.Profile.Skills) > 5000 || len(a.Profile.Positions) > 2000 {
			return errSize
		}
	}
	if dec.legacy {
		a.warn(file + " contained legacy characters. Check names and spelling.")
	}
	a.Files = append(a.Files, file)
	return nil
}
