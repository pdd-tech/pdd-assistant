package llm

import (
	"errors"
	"strings"
	"testing"

	"github.com/pdd-tech/pdd-assistant/internal/search"
)

func TestNumbers(t *testing.T) {
	for text, want := range map[string][]float64{
		"штраф от одной тысячи пятисот до двух тысяч двухсот пятидесяти рублей": {1500, 2250},
		"в размере сорока пяти тысяч рублей, от полутора до двух лет":           {45000, 1.5, 2},
		"45 тыс. руб., 45 000 рублей, 1,5 года":                                 {45000, 1.5},
		"семь тысяч пятьсот рублей или четыре-шесть месяцев":                    {7500, 4, 6},
		"не более 60 км/ч (часть 3.1), пункт 10.2, статьи 12.9 и 12.18":         {60},
		"три тысячи": {3000}, "без чисел": {},
	} {
		got := numbers(text)
		if len(got) != len(want) {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
		for _, number := range want {
			if _, found := got[number]; !found {
				t.Errorf("%q: %v, want %v", text, got, want)
			}
		}
	}
}

func TestInventedNumber(t *testing.T) {
	limit := []string{"10.2. В населенных пунктах не более 60 км/ч. 3. Более 40, но не более 60 - штраф от одной тысячи пятисот рублей."}
	for _, test := range []struct{ statement, question, want string }{
		{"На автомагистрали можно ехать 110 км/ч.", "Какая скорость на автомагистрали?", "110"},
		{"Превышение на 45 км/ч, штраф 1500 рублей.", "Еду 105 км/ч в городе", ""},
		{"Превышение на 45 км/ч.", "Еду быстро в городе", "45"},
		{"Штраф две тысячи рублей.", "Какой штраф?", "2000"},
		{"Одна из двух полос, часть 7 статьи 12.9.", "Где ехать?", ""},
	} {
		if got, _ := inventedNumber(test.statement, test.question, limit); got != test.want {
			t.Errorf("%q: %q, want %q", test.statement, got, test.want)
		}
	}
}

func TestAnswerWithInventedNumberIsRejected(t *testing.T) {
	docs := []search.Document{{ID: "pdd-10.2", Ref: "ПДД, п. 10.2", Text: "10.2. Скорость не должна превышать значения, установленные на автомагистралях."}}
	_, err := decodeAnswer(`{"refused":false,"parts":[{"quotes":["Скорость не должна превышать значения"],"source":"pdd-10.2","text":"Можно ехать 110 км/ч."}],"missing":""}`, "Какая скорость на автомагистрали?", docs)
	if !errors.Is(err, errInvalidCompletion) || !strings.Contains(err.Error(), "110") {
		t.Fatalf("error = %v", err)
	}
}
