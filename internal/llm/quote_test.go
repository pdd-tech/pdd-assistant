package llm

import (
	"strings"
	"testing"

	"github.com/pdd-tech/pdd-assistant/internal/search"
)

// The excerpts are checked on the real corpus: the sentence must be complete and
// the article part must be found by the program, not taken from the model.
func TestExcerptsFromCorpus(t *testing.T) {
	docs, err := search.LoadCorpus("../../corpus")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]search.Document{}
	for _, doc := range docs {
		byID[doc.ID] = doc
	}
	for _, test := range []struct{ id, quote, start, end string }{
		{"koap-12.12", "штрафа в размере семи тысяч пятисот рублей", "КоАП РФ, ст. 12.12, ч. 3: «Повторное совершение", "до шести месяцев»"},
		{"koap-12.19", "на пешеходном переходе и ближе 5 метров перед ним", "КоАП РФ, ст. 12.19, ч. 3: «Остановка или стоянка", "в размере одной тысячи рублей»"},
		{"koap-12.18", "Невыполнение требования Правил дорожного движения уступить дорогу пешеходам", "КоАП РФ, ст. 12.18: «Невыполнение требования", "до двух тысяч пятисот рублей»"},
		{"pdd-12.1", "на правой стороне дороги", "ПДД, п. 12.1: «Остановка и стоянка", "- на тротуаре»"},
		{"pdd-12.4", "ближе 15 метров от мест остановки маршрутных транспортных средств", "ПДД, п. 12.4: «Остановка запрещается: … ближе 15 метров", "легкового такси)»"},
		{"pdd-13.3", "неработающих светофорах", "ПДД, п. 13.3: «При желтом мигающем", "знаками приоритета»"},
	} {
		lines := excerpts(byID[test.id], findQuote(test.quote, byID[test.id].Text))
		if len(lines) != 1 || !strings.HasPrefix(lines[0], QuotePrefix+test.start) || !strings.HasSuffix(lines[0], test.end) {
			t.Errorf("%s: %q", test.id, lines)
		}
	}
}

func TestExcerptsAreSplitByArticlePart(t *testing.T) {
	doc := search.Document{ID: "koap-12.9", Ref: "ст. 12.9", Text: "Статья 12.9. Превышение скорости 2. Превышение более 20, за исключением случаев части 3, - штраф 750 рублей. 3. Превышение более 40 - влечет штраф 1500 рублей."}
	for quote, want := range map[string]string{
		"штраф 750": "ч. 2",
		"штраф 750 рублей. 3. Превышение":                "ч. 2|ч. 3",
		"Превышение скорости":                            "Превышение скорости»",
		"Превышение более 20 штраф 750 рублей":           "ч. 2", // A clause is dropped inside one sentence.
		"Превышение более 40 - влекет штраф 1500 рублей": "ч. 3", // One wrong letter.
		"Превышение более 40 - влечет штраф 1700 рублей": "",
		"Превышение более 20 - влечет штраф 1500 рублей": "", // Words of two parts.
	} {
		lines := excerpts(doc, findQuote(quote, doc.Text))
		var parts []string
		if want != "" {
			parts = strings.Split(want, "|")
		}
		ok := len(lines) == len(parts)
		for i := 0; ok && i < len(parts); i++ {
			ok = strings.Contains(lines[i], parts[i])
		}
		if !ok {
			t.Errorf("%q: %q, want %q", quote, lines, want)
		}
	}
}
