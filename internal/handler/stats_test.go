package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestStatsIncomeSplit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/stats/income-split", NewStatsHandler(webStats{}).IncomeSplit)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/stats/income-split?month=2026-11", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body)
	}
	var got incomeSplitResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Month != "2026-11" || got.Income != 15_000_000 || len(got.Groups) != 5 {
		t.Fatalf("got %+v, want 2026-11, income 15000000, 5 groups", got)
	}
	need := got.Groups[0]
	if need.Group != "need" || need.Amount != 9_000_000 || need.Percent != 60 || need.Max != 50 || !need.OffTarget {
		t.Errorf("need = %+v", need)
	}
	if save := got.Groups[2]; save.Group != "invest" || save.Percent != 0 || save.Min != 20 || !save.MinWithDebt || !save.OffTarget {
		t.Errorf("saving = %+v, want 0%% below a 20%% minimum that counts debt too", save)
	}
	if debt := got.Groups[3]; debt.Group != "debt" || debt.Min != 0 {
		t.Errorf("debt = %+v, want its own line without a target", debt)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/stats/income-split?month=nov", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("bad month status = %d, want 400", w.Code)
	}
}
