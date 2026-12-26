package server

import (
	"encoding/json"
	"testing"
)

func TestCORSConversion(t *testing.T) {
	in := []corsRule{{AllowedOrigins: []string{"https://a"}, AllowedMethods: []string{"GET"}}}
	out, err := toGarageCORS(in)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `[{"AllowedOrigin":["https://a"],"AllowedMethod":["GET"]}]` {
		t.Fatalf("garage shape: %s", raw)
	}
	if back := fromGarageCORS(raw); len(back) != 1 || back[0].AllowedOrigins[0] != "https://a" {
		t.Fatalf("round trip: %+v", back)
	}
	if _, err := toGarageCORS([]corsRule{{}}); err == nil {
		t.Fatal("empty rule accepted")
	}
}
