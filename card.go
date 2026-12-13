package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strconv"
	"strings"
	"sync"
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
		if !validCommunity(key) {
			return missing()
		}
		p := page{request: q}
		rows, err := p.communityRows(key)
		if err != nil {
			return err
		}
		if len(rows) == 0 || rows[0].Opened == 0 {
			return missing()
		}
		render = func(c card) { c.community(key, rows[0].Description) }
	case "u":
		u, err := q.lookup(key)
		if err != nil {
			return err
		}
		render = func(c card) { c.profile(u.Name, u.Avatar) }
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
	if err := enc.Encode(&buf, c.enlarge()); err != nil {
		return err
	}
	q.w.Write(buf.Bytes())
	return nil
}

var cardBackground = sync.OnceValue(func() image.Image {
	data, err := files.ReadFile("web/card.png")
	if err != nil {
		panic(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	return img
})

type card struct{ *image.RGBA }

func newCard() card {
	bg := cardBackground()
	img := image.NewRGBA(bg.Bounds())
	draw.Draw(img, img.Bounds(), bg, image.Point{}, draw.Src)
	return card{img}
}

// Convert each original pixel once, then replicate palette indices 3x.
// Even a custom avatar adds at most sixteen colors to the fixed skyline.
func (c card) enlarge() image.Image {
	out := image.NewPaletted(image.Rect(0, 0, 1200, 630), nil)
	indexes := map[color.RGBA]uint8{}
	for y := 0; y < 210; y++ {
		row := out.Pix[3*y*out.Stride:][:out.Stride]
		for x := 0; x < 400; x++ {
			pixel := c.RGBAAt(x, y)
			i, ok := indexes[pixel]
			if !ok {
				i = uint8(len(out.Palette))
				indexes[pixel] = i
				out.Palette = append(out.Palette, pixel)
			}
			row[x*3], row[x*3+1], row[x*3+2] = i, i, i
		}
		copy(out.Pix[(3*y+1)*out.Stride:], row)
		copy(out.Pix[(3*y+2)*out.Stride:], row)
	}
	return out
}

var (
	cream = color.RGBA{255, 248, 230, 255}
	mint  = color.RGBA{139, 235, 187, 255}
	gold  = color.RGBA{255, 219, 114, 255}
)

func (c card) square(x, y, size int, ink color.RGBA) {
	for dy := range size {
		for dx := range size {
			c.SetRGBA(x+dx, y+dy, ink)
		}
	}
}

func (c card) text(x, y, scale int, s string, ink color.RGBA) {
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
	line := cardLines(s, 138, 1)[0]
	c.text(378-textWidth(line), 24, 1, line, mint)
}

func (c card) story(it *item) {
	c.label(communityLabel(it.Sub))
	title := strings.Join(strings.Fields(it.Title), " ")
	scale := 3
	lines := cardLines(title, 356/scale, 2)
	if strings.Join(lines, " ") != title {
		scale = 2
		lines = cardLines(title, 356/scale, 3)
	}
	y := 87 - (len(lines)*11-3)*scale/2
	for _, line := range lines {
		c.text(22, y, scale, line, cream)
		y += 11 * scale
	}
	if host := domain(it.URL); host != "" {
		c.text(22, 129, 2, cardLines(host, 178, 1)[0], gold)
	} else if text := excerpt(it.Text); supportedText(text) {
		for j, line := range cardLines(text, 356, 2) {
			c.text(22, 125+12*j, 1, line, gold)
		}
	}
}

func (c card) community(name, description string) {
	c.label("Community")
	scale := min(6, 356/textWidth("/"+name))
	c.text(22, 87-4*scale, scale, "/", mint)
	c.text(22+8*scale, 87-4*scale, scale, name, cream)
	if !supportedText(description) {
		return
	}
	for j, line := range cardLines(description, 356, 2) {
		c.text(22, 125+12*j, 1, line, gold)
	}
}

func (c card) profile(name, art string) {
	c.label("Profile")
	if !validAvatar(art) {
		art = defaultAvatar(name)
	}
	var palette [16]color.RGBA
	for i, hex := range avatarPalettes[art[0]] {
		rgb, _ := strconv.ParseUint(hex, 16, 24)
		palette[i] = color.RGBA{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255}
	}
	for i, px := range art[1:] {
		c.square(22+i%16*5, 62+i/16*5, 5, palette[strings.IndexRune("0123456789abcdef", px)])
	}
	scale := min(5, 256/textWidth(name))
	c.text(122, 102-4*scale, scale, name, cream)
}
