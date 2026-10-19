package infrastructure

import (
	"context"
	"encoding/json"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestModelKeepsPinnedEndpointKeyAndModel(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer original-key" {
			t.Error("switched running credential")
		}
		var body struct{ Model string }
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "test-model" {
			t.Error("switched configured model")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(modelJSON("openai", false)))
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer rotated-key" {
			t.Error("new configuration did not rotate")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(modelJSON("openai", false)))
	}))
	defer second.Close()
	p, _ := NewPolicy([]string{first.URL, second.URL})
	models := NewModels(p)
	before, e := models.NewModel(context.Background(), connectionForTest(t, "openai", first.URL), "test-model", "original-key")
	if e != nil {
		t.Fatal(e)
	}
	defer before.Close()
	after, e := models.NewModel(context.Background(), connectionForTest(t, "openai", second.URL), "test-model", "rotated-key")
	if e != nil {
		t.Fatal(e)
	}
	defer after.Close()
	for _, cm := range []*BoundedModel{before, after} {
		if _, e = cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("hello")}, model.WithModel("unconfigured-model")); e != nil {
			t.Fatal(e)
		}
	}
}
