package llm

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// numeral maps the forms of Russian numerals used in the norms to their values.
var numeral = func() map[string]float64 {
	forms := map[string]float64{}
	for value, words := range map[float64]string{
		1: "один одна одно одного одной одну одному одним", 1.5: "полтора полторы полутора",
		2: "два две двух двум двумя", 3: "три трех трем тремя", 4: "четыре четырех четырем",
		5: "пять пяти пятью", 6: "шесть шести шестью", 7: "семь семи семью", 8: "восемь восьми восемью",
		9: "девять девяти", 10: "десять десяти", 11: "одиннадцать одиннадцати", 12: "двенадцать двенадцати",
		13: "тринадцать тринадцати", 14: "четырнадцать четырнадцати", 15: "пятнадцать пятнадцати",
		16: "шестнадцать шестнадцати", 17: "семнадцать семнадцати", 18: "восемнадцать восемнадцати",
		19: "девятнадцать девятнадцати", 20: "двадцать двадцати", 30: "тридцать тридцати", 40: "сорок сорока",
		50: "пятьдесят пятидесяти", 60: "шестьдесят шестидесяти", 70: "семьдесят семидесяти",
		80: "восемьдесят восьмидесяти", 90: "девяносто девяноста", 100: "сто ста", 200: "двести двухсот",
		300: "триста трехсот", 400: "четыреста четырехсот", 500: "пятьсот пятисот", 600: "шестьсот шестисот",
		700: "семьсот семисот", 800: "восемьсот восьмисот", 900: "девятьсот девятисот",
		1000: "тысяча тысячи тысяч тысячу тыс",
	} {
		for _, word := range strings.Fields(words) {
			forms[word] = value
		}
	}
	return forms
}()

var (
	numberToken = regexp.MustCompile(`\d{1,3}(?:[ \x{00a0}]\d{3})+|\d+(?:[.,]\d+)?|\p{L}+`)
	// Numbers of paragraphs, articles and signs are not facts to check.
	normNumber = regexp.MustCompile(`(?i)(?:част\p{L}*|ч\.|пункт\p{L}*|п\.|стат\p{L}*|ст\.|раздел\p{L}*|знак\p{L}*)\s*\d[\d.()]*(?:\s*(?:,|и)\s*\d[\d.()]*)*`)
)

// numbers finds the numbers of a text written in digits or in words.
// Every number is listed with the fact that it was written in digits.
func numbers(text string) map[float64]bool {
	found := map[float64]bool{}
	sum, last, open, digits := 0.0, 0.0, false, false
	flush := func() {
		if open {
			found[sum] = found[sum] || digits
		}
		sum, last, open, digits = 0, 0, false, false
	}
	text = strings.ReplaceAll(strings.ToLower(normNumber.ReplaceAllString(text, " ; ")), "ё", "е")
	end := 0
	for _, at := range numberToken.FindAllStringIndex(text, -1) {
		token := text[at[0]:at[1]]
		// A numeral continues the previous one only through a space.
		if strings.TrimSpace(text[end:at[0]]) != "" {
			flush()
		}
		end = at[1]
		if token[0] >= '0' && token[0] <= '9' {
			flush()
			token = strings.NewReplacer(" ", "", " ", "", ",", ".").Replace(token)
			sum, _ = strconv.ParseFloat(token, 64)
			last, open, digits = 1, true, true
			continue
		}
		value, known := numeral[token]
		switch {
		case !known:
			flush()
		case value == 1000 && open && sum < 1000:
			sum, last = sum*1000, 1000
		case open && !digits && value < last && magnitude(value) < magnitude(last):
			sum, last = sum+value, value
		default:
			flush()
			sum, last, open = value, value, true
		}
	}
	flush()
	return found
}

func magnitude(value float64) int {
	if value < 20 && value >= 10 { // "Двадцать двенадцать" is not a number.
		return 0
	}
	return int(math.Log10(value))
}

// inventedNumber returns a number of the statement that is neither in the cited
// documents nor in the question and is not a difference of such numbers, for
// example the excess of speed over the limit. Small numbers written in words
// are skipped: "один" and "два" are often not facts.
func inventedNumber(statement, question string, documents []string) (string, bool) {
	known := numbers(question)
	asked := numbers(question)
	for _, text := range documents {
		for number := range numbers(text) {
			known[number] = true
		}
	}
	if _, found := known[1.5]; found { // "Полутора лет" may become "1 год 6 месяцев".
		known[1], known[6] = true, true
	}
	for number, digits := range numbers(statement) {
		if _, found := known[number]; found || !digits && number < 10 {
			continue
		}
		derived := false
		for a := range asked {
			for b := range known {
				derived = derived || math.Abs(a-b) == number
			}
		}
		if !derived {
			return strconv.FormatFloat(number, 'f', -1, 64), true
		}
	}
	return "", false
}
