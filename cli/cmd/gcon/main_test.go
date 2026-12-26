package main

import (
	"path/filepath"
	"testing"

	"github.com/spf13/viper"

	"garage-console/cli/internal/client"
)

func TestAnotherAddressDropsTheSavedSession(t *testing.T) {
	t.Setenv("GCON_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	saved := client.Config{URL: "https://one.example", User: "admin", Token: "secret"}
	if err := saved.Save(); err != nil {
		t.Fatal(err)
	}
	for url, token := range map[string]string{"": "secret", saved.URL: "secret", "https://two.example": ""} {
		v := viper.New()
		v.Set("url", url)
		cfg, err := loadConfig(v)
		if err != nil || cfg.Token != token {
			t.Errorf("url %q: token %q, err %v", url, cfg.Token, err)
		}
	}
}
