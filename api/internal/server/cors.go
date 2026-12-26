package server

import (
	"encoding/json"
	"errors"
)

// corsRule is the shape the interfaces edit: the one of the AWS CLI, with plural field names.
type corsRule struct {
	ID             string   `json:"ID,omitempty"`
	AllowedOrigins []string `json:"AllowedOrigins"`
	AllowedMethods []string `json:"AllowedMethods"`
	AllowedHeaders []string `json:"AllowedHeaders,omitempty"`
	ExposeHeaders  []string `json:"ExposeHeaders,omitempty"`
	MaxAgeSeconds  *int     `json:"MaxAgeSeconds,omitempty"`
}

// garageCORSRule is the shape of the Garage admin API (singular names).
type garageCORSRule struct {
	ID            string   `json:"ID,omitempty"`
	AllowedOrigin []string `json:"AllowedOrigin"`
	AllowedMethod []string `json:"AllowedMethod"`
	AllowedHeader []string `json:"AllowedHeader,omitempty"`
	ExposeHeader  []string `json:"ExposeHeader,omitempty"`
	MaxAgeSeconds *int     `json:"MaxAgeSeconds,omitempty"`
}

var errCORS = errors.New("cada regra precisa de AllowedOrigins e AllowedMethods")

func toGarageCORS(rules []corsRule) ([]garageCORSRule, error) {
	out := make([]garageCORSRule, len(rules))
	for i, r := range rules {
		if len(r.AllowedOrigins) == 0 || len(r.AllowedMethods) == 0 {
			return nil, errCORS
		}
		out[i] = garageCORSRule{ID: r.ID, AllowedOrigin: r.AllowedOrigins, AllowedMethod: r.AllowedMethods, AllowedHeader: r.AllowedHeaders, ExposeHeader: r.ExposeHeaders, MaxAgeSeconds: r.MaxAgeSeconds}
	}
	return out, nil
}

func fromGarageCORS(raw json.RawMessage) []corsRule {
	var rules []garageCORSRule
	out := []corsRule{}
	if json.Unmarshal(orEmpty(raw), &rules) == nil {
		for _, r := range rules {
			out = append(out, corsRule{ID: r.ID, AllowedOrigins: r.AllowedOrigin, AllowedMethods: r.AllowedMethod, AllowedHeaders: r.AllowedHeader, ExposeHeaders: r.ExposeHeader, MaxAgeSeconds: r.MaxAgeSeconds})
		}
	}
	return out
}
