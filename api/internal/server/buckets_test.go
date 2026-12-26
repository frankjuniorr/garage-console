package server

import (
	"encoding/json"
	"testing"
)

func TestWithExpiryKeepsOtherRules(t *testing.T) {
	other := `{"ID":"abort","Status":"Enabled","AbortIncompleteMultipartUpload":{"DaysAfterInitiation":1}}`
	rules, err := withExpiry(json.RawMessage(`[`+other+`]`), 30)
	if err != nil || len(rules) != 2 || string(rules[0]) != other {
		t.Fatalf("add: %v %s", err, rules)
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	if days := expireDays(raw); days == nil || *days != 30 {
		t.Fatalf("expireDays = %v", days)
	}
	rules, err = withExpiry(raw, 0)
	if err != nil || len(rules) != 1 {
		t.Fatalf("remove: %v %s", err, rules)
	}
	if rules, err = withExpiry(json.RawMessage("null"), 0); err != nil || len(rules) != 0 {
		t.Fatalf("null: %v %s", err, rules)
	}
}
