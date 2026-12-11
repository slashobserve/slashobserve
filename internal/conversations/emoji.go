package conversations

import "unicode/utf8"

const (
	maxEmojiBytes     = 32
	zeroWidthJoin     = 0x200D
	emojiStyle        = 0xFE0F
	keycapMark        = 0x20E3
	blackFlag         = 0x1F3F4
	cancelTag         = 0xE007F
	firstTag          = 0xE0020
	lastTag           = 0xE007E
	firstSkinTone     = 0x1F3FB
	lastSkinTone      = 0x1F3FF
	firstRegional     = 0x1F1E6
	lastRegional      = 0x1F1FF
	firstSupplemental = 0x1F000
	lastSupplemental  = 0x1FAFF
)

var pictographs = [][2]rune{
	{0x00A9, 0x00A9}, {0x00AE, 0x00AE}, {0x203C, 0x203C}, {0x2049, 0x2049}, {0x2122, 0x2122}, {0x2139, 0x2139},
	{0x2194, 0x2199}, {0x21A9, 0x21AA}, {0x231A, 0x231B}, {0x2328, 0x2328}, {0x23CF, 0x23CF}, {0x23E9, 0x23F3},
	{0x23F8, 0x23FA}, {0x24C2, 0x24C2}, {0x25AA, 0x25AB}, {0x25B6, 0x25B6}, {0x25C0, 0x25C0}, {0x25FB, 0x25FE},
	{0x2600, 0x27BF}, {0x2934, 0x2935}, {0x2B05, 0x2B07}, {0x2B1B, 0x2B1C}, {0x2B50, 0x2B50}, {0x2B55, 0x2B55},
	{0x3030, 0x3030}, {0x303D, 0x303D}, {0x3297, 0x3297}, {0x3299, 0x3299},
	{firstSupplemental, firstRegional - 1}, {lastRegional + 1, firstSkinTone - 1}, {lastSkinTone + 1, lastSupplemental},
	{0x1FC00, 0x1FFFD},
}

func pictograph(r rune) bool {
	for _, span := range pictographs {
		if r >= span[0] && r <= span[1] {
			return true
		}
	}
	return false
}

func regional(r rune) bool { return r >= firstRegional && r <= lastRegional }

func keycapBase(r rune) bool { return r == '#' || r == '*' || (r >= '0' && r <= '9') }

func ValidEmoji(s string) bool {
	if s == "" || len(s) > maxEmojiBytes || !utf8.ValidString(s) {
		return false
	}
	runes := []rune(s)
	switch {
	case regional(runes[0]):
		return len(runes) == 2 && regional(runes[1])
	case keycapBase(runes[0]):
		rest := runes[1:]
		if len(rest) > 0 && rest[0] == emojiStyle {
			rest = rest[1:]
		}
		return len(rest) == 1 && rest[0] == keycapMark
	}
	i, ok := pictographAt(runes, 0)
	for ok && i < len(runes) && runes[i] == zeroWidthJoin {
		i, ok = pictographAt(runes, i+1)
	}
	return ok && i == len(runes)
}

func pictographAt(runes []rune, i int) (int, bool) {
	if i >= len(runes) || !pictograph(runes[i]) {
		return i, false
	}
	base := runes[i]
	i++
	if i < len(runes) && (runes[i] == emojiStyle || skinTone(runes[i])) {
		i++
	}
	if base != blackFlag || i >= len(runes) || !tag(runes[i]) {
		return i, true
	}
	return tagSequenceEnd(runes, i)
}

func skinTone(r rune) bool { return r >= firstSkinTone && r <= lastSkinTone }

func tag(r rune) bool { return r >= firstTag && r <= lastTag }

func tagSequenceEnd(runes []rune, i int) (int, bool) {
	for i < len(runes) && tag(runes[i]) {
		i++
	}
	if i >= len(runes) || runes[i] != cancelTag {
		return i, false
	}
	return i + 1, true
}
