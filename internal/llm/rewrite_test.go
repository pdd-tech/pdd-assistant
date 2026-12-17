package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pdd-tech/pdd-assistant/internal/search"
)

func TestFindQuote(t *testing.T) {
	const text = "Обгон запрещен: на переездах; на мостах, а также в тоннелях. Штраф 1000 рублей."
	for quote, want := range map[string]bool{
		"обгон  запрещен:\nна переездах":      true,
		"Обгон запрещен: … на мостах":         true,
		"Обгон запрещен: ... в тоннелях.":     true,
		"на мостах ... на переездах":          false,
		"Обгон запрещен: ... на перекрестках": false,
		"Штраф 2000 рублей":                   false,
		"Штраф 100":                           false,
		"на мостах,а также - в тоннелях":      true,
		"Обгон запрещен на ... на мостах":     true,
		"...": false,
		" ":   false,
	} {
		if got := findQuote(quote, text) != nil; got != want {
			t.Errorf("findQuote(%q) = %v, want %v", quote, got, want)
		}
	}
}

func TestRewrite(t *testing.T) {
	var calls atomic.Int32
	content := `{"queries":[" запрос  один ","","два","три","четыре","пять","шесть"]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		writeCompletion(w, "stop", content)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, Model: "test", Timeout: time.Second, RewriteQuery: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.Rewrite(context.Background(), "вопрос")
	if err != nil || !slices.Equal(got, []string{"запрос один", "два", "три", "четыре", "пять"}) {
		t.Fatalf("got=%q err=%v", got, err)
	}
	for _, content = range []string{"не JSON", `{"queries":[]}`} {
		if got, err := client.Rewrite(context.Background(), "вопрос"); err == nil || got != nil {
			t.Errorf("content %q accepted: %q", content, got)
		}
	}
	client.settings.RewriteQuery = false
	calls.Store(0)
	if got, err := client.Rewrite(context.Background(), "вопрос"); err != nil || got != nil || calls.Load() != 0 {
		t.Errorf("disabled rewrite made a call: %q %v", got, err)
	}
}

func TestDropOwnReferences(t *testing.T) {
	for text, want := range map[string]string{
		"Обгон запрещён (пункт 11.4).":                      "Обгон запрещён.",
		"Обгон запрещён (пункт 11.4 ПДД).":                  "Обгон запрещён.",
		"Штраф 1000 рублей (статья 12.19, часть 3.1).":      "Штраф 1000 рублей (часть 3.1).",
		"Штраф 500 рублей (ч. 1 ст. 12.14 КоАП РФ).":        "Штраф 500 рублей (часть 1).",
		"Штраф 500 рублей (часть 1).":                       "Штраф 500 рублей (часть 1).",
		"Кроме мопедов (если прицеп есть, то и на прицеп).": "Кроме мопедов (если прицеп есть, то и на прицеп).",
	} {
		if got := dropOwnReferences(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestSourceMayBeNamedByReference(t *testing.T) {
	docs := []search.Document{{ID: "pdd-13.9", Ref: "ПДД, п. 13.9", Text: "Уступить дорогу."}}
	for source, ok := range map[string]bool{"pdd-13.9": true, "ПДД, п. 13.9": true, "пдд п. 13.9": true, "[pdd-13.9]": true, "pdd-13": false, "13.9": false} {
		content, err := decodeAnswer(`{"refused":false,"parts":[{"quotes":["Уступить дорогу"],"source":"`+source+`","text":"Уступите."}],"missing":""}`, "Вопрос", docs)
		if (err == nil) != ok || ok && content.render().Answer != "Уступите (ПДД, п. 13.9).\nНорма — ПДД, п. 13.9: «Уступить дорогу»" {
			t.Errorf("%q: %+v %v", source, content, err)
		}
	}
}

func TestStatementMayRestOnSeveralDocuments(t *testing.T) {
	docs := []search.Document{{ID: "a", Ref: "п. 1", Text: "Светофор не работает."}, {ID: "b", Ref: "п. 2", Text: "Уступить дорогу."}}
	for _, test := range []struct{ source, quotes, want string }{
		{"a,b", `"Светофор не работает","Уступить дорогу"`, "Вывод (п. 1; п. 2).\nНорма — п. 1: «Светофор не работает»\nНорма — п. 2: «Уступить дорогу»"},
		{"a, b", `"Уступить дорогу"`, "Вывод (п. 2).\nНорма — п. 2: «Уступить дорогу»"}, // No quote from a, so no reference to it.
		{"a,c", `"Светофор не работает"`, ""},
		{"a,b", `"Светофор не работает","Выдумано"`, ""},
	} {
		content, err := decodeAnswer(`{"refused":false,"parts":[{"quotes":[`+test.quotes+`],"source":"`+test.source+`","text":"Вывод (пункты 1 и 2)."}],"missing":""}`, "Вопрос", docs)
		if (err == nil) != (test.want != "") || err == nil && content.render().Answer != test.want {
			t.Errorf("%+v: %+v %v", test, content, err)
		}
	}
}
