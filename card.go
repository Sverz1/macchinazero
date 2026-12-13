package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
	"sync"

	"github.com/gomodule/redigo/redis"
)

// All card inputs come from public reads. Never fetch the linked site,
// render a comment, consult a session or accept arbitrary drawing text.
func (q *request) card() error {
	path, ok := strings.CutSuffix(strings.TrimPrefix(q.r.URL.Path, "/card/"), ".png")
	kind, key, found := strings.Cut(path, "/")
	if !ok || !found {
		return missing()
	}
	var render func(card)
	switch kind {
	case "item":
		id, err := parseID(key)
		if err != nil {
			return missing()
		}
		it, err := q.get(id, "")
		if err != nil {
			return err
		}
		if !it.Story() || it.Status != "live" || it.Into != 0 || !supportedText(it.Title) {
			return missing()
		}
		render = func(c card) { c.story(it) }
	case "s":
		if key == "" {
			return missing()
		}
		if err := q.checkCommunity(key); err != nil {
			return err
		}
		description, err := redis.String(q.do("HGET", q.prefix+"descriptions", key))
		if err != nil && err != redis.ErrNil {
			return err
		}
		render = func(c card) { c.community(key, description) }
	case "u":
		if !username.MatchString(key) {
			return missing()
		}
		art, err := q.cardAvatar(key)
		if err != nil {
			return err
		}
		render = func(c card) { c.profile(key, art) }
	default:
		return missing()
	}
	q.w.Header().Set("Content-Type", "image/png")
	if q.r.Method == "HEAD" {
		return nil
	}
	c := newCard()
	render(c)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, c.Paletted); err != nil {
		return err
	}
	q.w.Write(buf.Bytes())
	return nil
}

// Pipeline the two public fields using the same HGET permissions as the
// discussion bylines. An empty avatar uses the default drawing.
func (s *store) cardAvatar(name string) (string, error) {
	c := s.primary.Get()
	defer c.Close()
	for _, field := range []string{"created", "avatar"} {
		if err := c.Send("HGET", s.prefix+"u:"+name, field); err != nil {
			return "", err
		}
	}
	fields, err := redis.Strings(c.Do(""))
	if err != nil {
		return "", err
	}
	if fields[0] == "" {
		return "", missing()
	}
	return fields[1], nil
}

// Enlarge the fixed skyline once. Each request owns its pixels and palette.
// The artwork uses fewer than 64 colors and an avatar adds at most 16.
var cardBackground = sync.OnceValue(func() *image.Paletted {
	data, err := files.ReadFile("web/card.png")
	if err != nil {
		panic(err)
	}
	bg, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	c := card{image.NewPaletted(image.Rect(0, 0, 1200, 630), nil)}
	indexes := make(map[color.Color]uint8)
	for y := range bg.Bounds().Dy() {
		for x := range bg.Bounds().Dx() {
			pixel := bg.At(x, y)
			i, ok := indexes[pixel]
			if !ok {
				i = uint8(len(c.Palette))
				indexes[pixel] = i
				c.Palette = append(c.Palette, pixel)
			}
			c.square(x*3, y*3, 3, i)
		}
	}
	return c.Paletted
})

type card struct{ *image.Paletted }

func newCard() card {
	img := *cardBackground()
	img.Pix = bytes.Clone(img.Pix)
	img.Palette = append(make(color.Palette, 0, len(img.Palette)+24), img.Palette...)
	return card{&img}
}

const (
	cardLeft    = 66
	cardWidth   = 1200 - 2*cardLeft
	cardCenter  = 303 // Midpoint between the wordmark and skyline.
	detailScale = 5
)

var (
	cream = color.RGBA{255, 248, 230, 255}
	mint  = color.RGBA{139, 235, 187, 255}
	gold  = color.RGBA{255, 219, 114, 255}
)

func (c card) ink(rgb color.RGBA) uint8 {
	c.Palette = append(c.Palette, rgb)
	return uint8(len(c.Palette) - 1)
}

func (c card) square(x, y, size int, ink uint8) {
	for dy := range size {
		for dx := range size {
			c.SetColorIndex(x+dx, y+dy, ink)
		}
	}
}

func (c card) text(x, y, scale int, s string, rgb color.RGBA) {
	ink := c.ink(rgb)
	for _, ch := range s {
		rows := glyph(ch)
		offset := 0
		if len(rows) == 9 && ch > 127 {
			offset = -2
		}
		for j, row := range rows {
			for i, px := range row {
				if px == '#' {
					c.square(x+i*scale, y+(j+offset)*scale, scale, ink)
				}
			}
		}
		x += (len(rows[0]) + 1) * scale
	}
}

func (c card) label(s string) {
	scale := min(4, 420/textWidth(s))
	if scale < 3 {
		scale = 3
		s = cardLines(s, 420/scale, 1)[0]
	}
	c.text(cardLeft+cardWidth-textWidth(s)*scale, 82-4*scale, scale, s, mint)
}

// Leave room for accents and descenders even when both lines have them.
// Center the title and supporting copy as a single block.
func (c card) block(title []string, scale int, detail []string, community bool) {
	height := (len(title)*12 - 3) * scale
	if len(detail) > 0 {
		height += 25 + (len(detail)*12-3)*detailScale
	}
	y := cardCenter - height/2
	for _, line := range title {
		x := cardLeft
		if community {
			c.text(x, y, scale, "/", mint)
			x += textWidth("/") * scale
			line = strings.TrimPrefix(line, "/")
		}
		c.text(x, y, scale, line, cream)
		y += 12 * scale
	}
	y += 25 - 3*scale
	for _, line := range detail {
		c.text(cardLeft, y, detailScale, line, gold)
		y += 12 * detailScale
	}
}

func (c card) story(it *item) {
	if it.Sub != "" {
		c.label(communityLabel(it.Sub))
	}
	title := strings.Join(strings.Fields(it.Title), " ")
	var lines []string
	scale := 9
	for ; scale >= 6; scale-- {
		limit := 2
		if scale == 6 {
			limit = 3
		}
		lines = cardLines(title, cardWidth/scale, limit)
		if scale == 6 || strings.Join(lines, " ") == title {
			break
		}
	}
	var detail []string
	if host := domain(it.URL); host != "" {
		// Avoid presenting a truncated host as the source.
		if supportedText(host) && textWidth(host)*detailScale <= cardWidth {
			detail = []string{host}
		}
	} else if len(lines) > 0 && !strings.HasSuffix(lines[len(lines)-1], "…") {
		detail = cardDetail(storyPlain(it.Text), 4-len(lines))
	}
	c.block(lines, scale, detail, false)
}

func cardDetail(text string, limit int) []string {
	lines := cardLines(text, cardWidth/detailScale, limit)
	for _, s := range lines {
		if !supportedText(s) {
			return nil
		}
	}
	return lines
}

func (c card) community(name, description string) {
	c.label("Community")
	title := "/" + name
	c.block([]string{title}, min(10, cardWidth/textWidth(title)), cardDetail(description, 3), true)
}

func (c card) profile(name, art string) {
	c.label("Profile")
	if !validAvatar(art) {
		art = defaultAvatar(name)
	}
	var palette [16]uint8
	for i, hex := range avatarPalettes[art[0]] {
		rgb, _ := strconv.ParseUint(hex, 16, 24)
		palette[i] = c.ink(color.RGBA{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255})
	}
	const pixel = 13
	for i, px := range art[1:] {
		c.square(cardLeft+i%16*pixel, cardCenter-8*pixel+i/16*pixel, pixel, palette[strings.IndexRune("0123456789abcdef", px)])
	}
	const indent = 16*pixel + 48
	scale := min(10, (cardWidth-indent)/textWidth(name))
	c.text(cardLeft+indent, cardCenter-4*scale, scale, name, cream)
}
