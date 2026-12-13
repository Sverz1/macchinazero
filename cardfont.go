package main

import (
	"strings"
	"unicode"
)

// Extend the community wordmark alphabet for headlines. The original
// Unicode text always remains intact in the HTML and image alt text.
var cardFont = func() map[rune][]string {
	extra := map[rune]string{
		'A': ".####. ##..## ##..## ###### ##..## ##..## ##..##",
		'B': "#####. ##..## ##..## #####. ##..## ##..## #####.",
		'C': ".####. ##..## ##.... ##.... ##.... ##..## .####.",
		'D': "####.. ##.##. ##..## ##..## ##..## ##.##. ####..",
		'E': "###### ##.... ##.... #####. ##.... ##.... ######",
		'F': "###### ##.... ##.... #####. ##.... ##.... ##....",
		'G': ".####. ##..## ##.... ##.### ##..## ##..## .####.",
		'H': "##..## ##..## ##..## ###### ##..## ##..## ##..##",
		'I': "#### .##. .##. .##. .##. .##. ####",
		'J': "..#### ....## ....## ....## ....## ##..## .####.",
		'K': "##..## ##.##. ####.. ###... ####.. ##.##. ##..##",
		'L': "##.... ##.... ##.... ##.... ##.... ##.... ######",
		'M': "##...## ###.### ####### ##.#.## ##...## ##...## ##...##",
		'N': "##..## ###.## ###.## ###### ##.### ##.### ##..##",
		'O': ".####. ##..## ##..## ##..## ##..## ##..## .####.",
		'P': "#####. ##..## ##..## #####. ##.... ##.... ##....",
		'Q': ".####. ##..## ##..## ##..## ##..## ##.### .####. ....##",
		'R': "#####. ##..## ##..## #####. ####.. ##.##. ##..##",
		'S': ".####. ##..## ##.... .####. ....## ##..## .####.",
		'T': "###### ..##.. ..##.. ..##.. ..##.. ..##.. ..##..",
		'U': "##..## ##..## ##..## ##..## ##..## ##..## .####.",
		'V': "##..## ##..## ##..## ##..## ##..## .####. ..##..",
		'W': "##...## ##...## ##...## ##.#.## ####### ###.### ##...##",
		'X': "##..## ##..## .####. ..##.. .####. ##..## ##..##",
		'Y': "##..## ##..## .####. ..##.. ..##.. ..##.. ..##..",
		'Z': "###### ....## ...##. ..##.. .##... ##.... ######",
		' ': "...", '.': ".. .. .. .. .. ## ##", ',': ".. .. .. .. .. ## ## #.",
		':': ".. ## ## .. ## ## ..", ';': ".. ## ## .. ## ## #.", '!': "## ## ## ## ## .. ##",
		'?': ".####. ##..## ....## ..###. ..##.. ...... ..##..",
		'/': ".....## ....##. ....##. ...##.. ..##... ..##... .##....",
		'-': ".... .... .... ####", '_': "...... ...... ...... ...... ...... ...... ######",
		'+': "...... ...... ..##.. ###### ..##..", '=': "...... ...... ###### ...... ######",
		'#': ".#..#. .#..#. ###### .#..#. ###### .#..#. .#..#.",
		'&': ".###.. ##.##. ##.##. .###.. ##..## ##.##. .###.#",
		'(': ".## ##. ##. ##. ##. ##. .##", ')': "##. .## .## .## .## .## ##.",
		'[': "### ##. ##. ##. ##. ##. ###", ']': "### .## .## .## .## .## ###",
		'<': "...## ..##. .##.. ##... .##.. ..##. ...##", '>': "##... .##.. ..##. ...## ..##. .##.. ##...",
		'"': "##.## ##.## #..#.", '\'': "## ## #.", '·': ".. .. .. ## ##",
		'*': "..... #.#.# .###. ##### .###. #.#.#", '|': "# # # # # # #",
		'%': "##...# ##..## ...##. ..##.. .##... ##..## #...##",
		'@': ".#####. ##...## #..#### #.#.#.# #..###. ##..... .#####.",
		'…': "........ ........ ........ ........ ........ ##.##.## ##.##.##",
	}
	font := make(map[rune][]string)
	for c, g := range letters {
		font[rune(c)] = strings.Fields(g)
	}
	for c, g := range extra {
		font[c] = strings.Fields(g)
	}
	for i, c := range []rune("àèìòùáéíóú") {
		base := []rune("aeiou")[i%5]
		rows := append([]string(nil), font[base]...)
		if base == 'i' {
			rows[0] = ".#"
		} else if i < 5 {
			rows[0] = ".##..."
		} else {
			rows[0] = "...##."
		}
		font[c] = rows
		upper := font[unicode.ToUpper(base)]
		accent := rows[0]
		if base == 'i' {
			accent = ".##."
		}
		font[unicode.ToUpper(c)] = append([]string{accent, strings.Repeat(".", len(upper[0]))}, upper...)
	}
	for c, base := range map[rune]rune{'’': '\'', '‘': '\'', '`': '\'', '–': '-', '—': '-', '“': '"', '”': '"', '«': '"', '»': '"'} {
		font[c] = font[base]
	}
	return font
}()

func supportedText(s string) bool {
	for _, r := range s {
		if cardFont[r] == nil && !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func glyph(c rune) []string {
	if rows := cardFont[c]; len(rows) > 0 {
		return rows
	}
	return cardFont['?']
}

func textWidth(s string) int {
	w := 0
	for _, c := range s {
		w += len(glyph(c)[0]) + 1
	}
	return w
}

// Prefer whole words. A long host or identifier still fits the last line.
func cardLines(s string, width, limit int) []string {
	var lines []string
	r := []rune(strings.Join(strings.Fields(s), " "))
	for len(r) > 0 {
		end, space, w := 0, 0, 0
		for end < len(r) {
			w += len(glyph(r[end])[0]) + 1
			if w > width {
				break
			}
			if r[end] == ' ' {
				space = end
			}
			end++
		}
		if end == len(r) {
			return append(lines, string(r))
		}
		if len(lines)+1 == limit {
			for end > 0 && textWidth(string(r[:end])+"…") > width {
				end--
			}
			prefix := strings.TrimSpace(string(r[:end]))
			if r[end] != ' ' {
				if i := strings.LastIndexByte(prefix, ' '); i > 0 && textWidth(prefix[:i])*2 >= width {
					prefix = prefix[:i]
				}
			}
			return append(lines, prefix+"…")
		}
		if r[end] == ' ' {
			space = end
		}
		if space > 0 {
			end = space
			// Avoid an orphan word on the final line when both lines fit.
			if tail := textWidth(string(r[end+1:])); tail < width/2 {
				for i := end - 1; i > 0; i-- {
					if r[i] == ' ' && textWidth(string(r[i+1:])) <= textWidth(string(r[:end])) {
						end = i
						break
					}
				}
			}
		}
		lines = append(lines, string(r[:end]))
		r = r[end:]
		if r[0] == ' ' {
			r = r[1:]
		}
	}
	return lines
}
