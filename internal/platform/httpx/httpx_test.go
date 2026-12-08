package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDAndErrorEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/fail", func(c *gin.Context) {
		WriteError(c, http.StatusBadRequest, "BAD", "bad request")
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fail", nil))

	var body ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "BAD" || body.Message != "bad request" || body.RequestID == "" {
		t.Fatalf("body = %+v", body)
	}
	if body.RequestID != rec.Header().Get("X-Request-ID") {
		t.Fatalf("request id mismatch: body %q, header %q", body.RequestID, rec.Header().Get("X-Request-ID"))
	}
	if body.Field != nil {
		t.Fatalf("unexpected field: %v", body.Field)
	}
}
