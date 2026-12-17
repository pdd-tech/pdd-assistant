package llm

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pdd-tech/pdd-assistant/internal/search"
)

// maxExcerpt limits one sentence of the norm shown under a statement, in runes.
const maxExcerpt = 900

// maxOpening limits the words that open a list, in bytes.
const maxOpening = 200

type span struct{ start, end int }

// findQuote looks for the place of a quote in the text. All words and numbers
// must occur one after another; case, spacing and punctuation may differ. The
// model may shorten the quote with an ellipsis: then every fragment must occur
// in the same order. It returns the place of every fragment.
func findQuote(quote, text string) []span {
	words, places := splitWords(text)
	var found []span
	from := 0
	for _, fragment := range strings.Split(strings.ReplaceAll(quote, "…", "..."), "...") {
		wanted, _ := splitWords(fragment)
		if len(wanted) == 0 {
			continue
		}
		at := indexWords(words, wanted, from)
		if at < 0 {
			// The model may also drop a clause without marking it. This is
			// accepted only inside one sentence: the user sees it in full.
			place, ok := findInSentence(wanted, text)
			if !ok {
				return nil
			}
			found = append(found, place)
			continue
		}
		from = at + len(wanted)
		found = append(found, span{places[at].start, places[from-1].end})
	}
	return found
}

// minLooseQuote is the shortest quote for which skipped words are allowed.
const minLooseQuote = 6

func findInSentence(wanted []string, text string) (span, bool) {
	if len(wanted) < minLooseQuote {
		return span{}, false
	}
	for _, sentence := range sentences(text) {
		words, places := splitWords(text[sentence.start:sentence.end])
		next, first, last := 0, 0, 0
		for i, word := range words {
			if next < len(wanted) && sameWord(word, wanted[next]) {
				if next == 0 {
					first = places[i].start
				}
				last = places[i].end
				next++
			}
		}
		if next == len(wanted) {
			return span{sentence.start + first, sentence.start + last}, true
		}
	}
	return span{}, false
}

// sameWord forgives one wrong letter in a long word, but never a digit.
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	x, y := []rune(a), []rune(b)
	if len(x) != len(y) || len(x) < 5 {
		return false
	}
	wrong := 0
	for i := range x {
		if x[i] != y[i] {
			wrong++
			if unicode.IsDigit(x[i]) || unicode.IsDigit(y[i]) {
				return false
			}
		}
	}
	return wrong == 1
}

func indexWords(words, wanted []string, from int) int {
	for at := from; at+len(wanted) <= len(words); at++ {
		match := true
		for i, word := range wanted {
			if words[at+i] != word {
				match = false
				break
			}
		}
		if match {
			return at
		}
	}
	return -1
}

// splitWords returns words and numbers in lower case with their places.
func splitWords(text string) ([]string, []span) {
	var words []string
	var places []span
	start := -1
	add := func(end int) {
		if start >= 0 {
			words = append(words, strings.ReplaceAll(strings.ToLower(text[start:end]), "ё", "е"))
			places = append(places, span{start, end})
			start = -1
		}
	}
	for i, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			add(i)
		} else if start < 0 {
			start = i
		}
	}
	add(len(text))
	return words, places
}

// sentenceBreak is a full stop before a capital letter or a paragraph number,
// or the number itself: "... рублей. 3. Остановка ...".
var sentenceBreak = regexp.MustCompile(`(?:^|[.:;]?\s+)\d+(?:\.\d+)*(?:\(\d+\))?\.\s+|\.\s+`)

// sentences splits the text of a norm. Numbers of paragraphs stay outside.
func sentences(text string) []span {
	var result []span
	start := 0
	add := func(end int) {
		if strings.TrimSpace(text[start:end]) != "" {
			result = append(result, span{start, end})
		}
	}
	for _, match := range sentenceBreak.FindAllStringIndex(text, -1) {
		if next, _ := utf8.DecodeRuneInString(text[match[1]:]); !unicode.IsUpper(next) {
			continue
		}
		add(match[0])
		start = match[1]
	}
	add(len(text))
	return result
}

var articlePart = regexp.MustCompile(`(?:^|\s)(\d+(?:\.\d+)*)\.\s+$`)

// excerpts returns the sentences that contain the quotes, each on its own line.
// Text and part numbers come from the document, not from the model, so that the
// conditions and exceptions the model has cut off stay visible.
func excerpts(doc search.Document, quotes []span) []string {
	var lines, headings []string
	part := ""
	for _, sentence := range sentences(doc.Text) {
		if number := articlePart.FindStringSubmatch(doc.Text[:sentence.start]); number != nil && strings.HasPrefix(doc.ID, "koap-") && "koap-"+number[1] != doc.ID {
			part = number[1]
		}
		place, quoted := span{}, false
		for _, quote := range quotes {
			if quote.start < sentence.end && quote.end > sentence.start {
				clipped := span{max(quote.start, sentence.start), min(quote.end, sentence.end)}
				if !quoted {
					place = clipped
				}
				place, quoted = span{min(place.start, clipped.start), max(place.end, clipped.end)}, true
			}
		}
		if !quoted {
			continue
		}
		place = shorten(doc.Text, sentence, place)
		label := doc.Ref
		if part != "" {
			label += ", ч. " + part
		}
		// A list item is meaningless without the words that open the list.
		opening := ""
		if at := strings.Index(doc.Text[sentence.start:place.start], ": "); at >= 0 && at < maxOpening {
			opening = doc.Text[sentence.start:sentence.start+at+1] + " … "
		}
		line := QuotePrefix + label + ": «" + opening + strings.Trim(strings.Join(strings.Fields(doc.Text[place.start:place.end]), " "), " .;,") + "»"
		if part == "" && strings.HasPrefix(doc.ID, "koap-") {
			headings = append(headings, line)
			continue
		}
		lines = append(lines, line)
	}
	// The heading of an article is shown only if nothing else is quoted.
	if len(lines) == 0 {
		return headings
	}
	return lines
}

// shorten cuts a very long enumeration down to the quoted item. An article
// without parts begins with its title, so a quote that opens with a capital
// letter marks the beginning of the norm itself.
func shorten(text string, sentence, quote span) span {
	if first, _ := utf8.DecodeRuneInString(text[quote.start:]); unicode.IsUpper(first) {
		sentence.start = quote.start
	}
	if utf8.RuneCountInString(text[sentence.start:sentence.end]) <= maxExcerpt {
		return sentence
	}
	if at := strings.LastIndex(text[sentence.start:quote.start], "; "); at >= 0 {
		sentence.start += at + len("; ")
	}
	if at := strings.Index(text[quote.end:sentence.end], ";"); at >= 0 {
		sentence.end = quote.end + at
	}
	return sentence
}
