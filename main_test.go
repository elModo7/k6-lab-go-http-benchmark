package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEndpoints(t *testing.T) {
	p := newPool()
	defer close(p.jobs)
	handler := routes(p)

	for _, tc := range []struct {
		path string
		want uint64
	}{
		{"/simple/sequential?n=10000", checksum(10000)},
		{"/simple/pool?n=10000", checksum(10000)},
		{"/primes/sequential?n=100000", 9592},
		{"/primes/parallel?n=100000", 9592},
		{"/primes/parallel?n=2", 1},
		{"/primes/parallel?n=17", 7},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		var result response
		err := json.Unmarshal(rec.Body.Bytes(), &result)
		if rec.Code != 200 || err != nil || result.Result != tc.want {
			t.Errorf("%s: status=%d, body=%s, want result=%d", tc.path, rec.Code, rec.Body.String(), tc.want)
		}
	}
}
