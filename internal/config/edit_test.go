package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const editFixture = `# sshroute config
networks:
  vpn:
    checks:
      - type: interface
        match: wg0

hosts:
  # the web box
  web:
    default:
      host: web.example.com
      key: ~/.ssh/id_web
      tags: [prod, web]
    vpn:
      host: 10.0.0.5

  db:
    default:
      host: db.example.com   # primary
      options:
        ServerAliveInterval: '15'
`

func openFixture(t *testing.T, content string) (*Document, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return d, path
}

func TestDocument_NoEditsIsByteIdentical(t *testing.T) {
	d, _ := openFixture(t, editFixture)
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != editFixture {
		t.Errorf("unchanged document was rewritten:\n%s", out)
	}
}

func TestDocument_SetProfileTouchesOnlyThatHost(t *testing.T) {
	d, _ := openFixture(t, editFixture)
	p, ok, err := d.Profile("db", "default")
	if err != nil || !ok {
		t.Fatalf("Profile: ok=%v err=%v", ok, err)
	}
	p.Jump = "bastion"
	if err := d.SetProfile("db", "default", p); err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)

	untouched := editFixture[:strings.Index(editFixture, "  db:")]
	if !strings.HasPrefix(got, untouched) {
		t.Errorf("lines before the edited host changed:\n%s", got)
	}
	for _, want := range []string{"jump: bastion", "ServerAliveInterval: '15'", "# primary"} {
		if !strings.Contains(got, want) {
			t.Errorf("edited host lost %q:\n%s", want, got)
		}
	}
}

func TestDocument_ProfileIsRaw(t *testing.T) {
	d, _ := openFixture(t, editFixture)
	p, _, _ := d.Profile("web", "default")
	if p.Key != "~/.ssh/id_web" {
		t.Errorf("Key = %q, want the path as written", p.Key)
	}
}

func TestDocument_NewHostIsAppendedInFileStyle(t *testing.T) {
	d, _ := openFixture(t, editFixture)
	if err := d.SetProfile("cache", "default", SSHParams{Host: "cache.example.com", Port: 22}); err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := editFixture + "\n  cache:\n    default:\n      host: cache.example.com\n      port: 22\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestDocument_RemoveHost(t *testing.T) {
	d, _ := openFixture(t, editFixture)
	if !d.RemoveHost("web") {
		t.Fatal("RemoveHost(web) = false")
	}
	if d.RemoveHost("nope") {
		t.Error("RemoveHost(nope) = true")
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(editFixture, "  # the web box")
	end := strings.Index(editFixture, "  db:")
	want := editFixture[:start] + editFixture[end:]
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestDocument_StarterConfigEmptyHosts(t *testing.T) {
	src := "# starter\nnetworks: {}\n\nhosts: {}\n  # myserver:\n  #   default:\n"
	d, _ := openFixture(t, src)
	if err := d.SetProfile("srv", "default", SSHParams{Host: "1.2.3.4"}); err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := "# starter\nnetworks: {}\n\nhosts:\n  srv:\n    default:\n      host: 1.2.3.4\n  # myserver:\n  #   default:\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestDocument_FlowHostsFallsBackToFullEncode(t *testing.T) {
	d, _ := openFixture(t, "hosts: {a: {default: {host: x}}}\n")
	if err := d.SetProfile("a", "default", SSHParams{Host: "y"}); err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := decodeBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Hosts["a"]["default"].Host != "y" {
		t.Errorf("got %s", out)
	}
}

func TestDocument_MissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetProfile("srv", "default", SSHParams{Host: "1.2.3.4"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Write(); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Hosts["srv"]["default"].Host != "1.2.3.4" {
		t.Error("host not written")
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("new file mode = %v, want 0600", fi.Mode().Perm())
	}
}

func TestDocument_InvalidEditIsNotWritten(t *testing.T) {
	d, path := openFixture(t, editFixture)
	if err := d.SetProfile("web", "default", SSHParams{Port: 22}); err != nil {
		t.Fatal(err)
	}
	if err := d.Write(); err == nil {
		t.Fatal("expected an error for a default profile without host")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != editFixture {
		t.Error("file changed after a failed write")
	}
}

func TestDocument_WritesThroughSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(editFixture), 0o640); err != nil {
		t.Fatal(err)
	}
	// relative link to a link
	mid := filepath.Join(dir, "mid.yaml")
	if err := os.Symlink("real/config.yaml", mid); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.yaml")
	if err := os.Symlink(mid, link); err != nil {
		t.Fatal(err)
	}

	d, err := Open(link)
	if err != nil {
		t.Fatal(err)
	}
	if d.Path() != target {
		t.Errorf("Path() = %q, want %q", d.Path(), target)
	}
	d.RemoveHost("db")
	if err := d.Write(); err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{link, mid} {
		fi, err := os.Lstat(l)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s is no longer a symlink", l)
		}
	}
	fi, _ := os.Stat(target)
	if fi.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640 kept", fi.Mode().Perm())
	}
	if raw, _ := os.ReadFile(target); strings.Contains(string(raw), "db:") {
		t.Error("edit did not reach the target file")
	}
}

func TestDocument_DanglingSymlinkCreatesTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "config.yaml")
	link := filepath.Join(dir, "config.yaml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	d, err := Open(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetProfile("srv", "default", SSHParams{Host: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Write(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("link replaced")
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("target not created: %v", err)
	}
}

func TestSave_WritesThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.yaml")
	if err := os.WriteFile(target, []byte("hosts: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.yaml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Hosts: map[string]HostConfig{"h": {"default": {Host: "x"}}}}
	if err := Save(link, cfg); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("Save replaced the symlink")
	}
}

func TestOpen_Errors(t *testing.T) {
	for name, content := range map[string]string{
		"bad yaml":       "hosts: [",
		"not a mapping":  "- a\n- b\n",
		"invalid config": "hosts:\n  a:\n    vpn:\n      host: x\n",
		"hosts scalar":   "hosts: 3\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(path); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
