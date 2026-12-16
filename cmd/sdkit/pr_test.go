package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wecii/sdkit/internal/project"
)

// The Bitbucket token is read from the personal sdkit.local.env, the environment wins, and a token in the committed
// sdkit.env is not used.
func TestPRSecretsSource(t *testing.T) {
	for _, c := range []struct{ name, shared, local, env, want string }{
		{"local file", "", "BITBUCKET_TOKEN=fromlocal\n", "", "fromlocal"},
		{"environment wins", "", "BITBUCKET_TOKEN=fromlocal\n", "fromenv", "fromenv"},
		{"shared file ignored", "BITBUCKET_TOKEN=committed\n", "", "", ""},
	} {
		dir := t.TempDir()
		kit := filepath.Join(dir, ".sdkit")
		_ = os.MkdirAll(kit, 0o755)
		_ = os.WriteFile(filepath.Join(kit, "sdkit.env"), []byte(c.shared), 0o644)
		_ = os.WriteFile(filepath.Join(kit, "sdkit.local.env"), []byte(c.local), 0o644)
		t.Setenv("BITBUCKET_TOKEN", c.env)
		s, p, _ := project.Load(dir)
		if got := prGetenv(s, filepath.Join(p.Dir(), "sdkit.local.env"))("BITBUCKET_TOKEN"); got != c.want {
			t.Errorf("%s: wrong token source", c.name) // never print a token value
		}
	}
}
