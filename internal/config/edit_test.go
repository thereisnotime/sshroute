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

// Regression tests for the review of #99.

func TestDocument_DeepCommentStaysWithItsHost(t *testing.T) {
	src := "hosts:\n  a:\n    default:\n      host: x\n      # old: y\n  b:\n    default:\n      host: z\n"
	for _, alias := range []string{"a", "b"} {
		t.Run(alias, func(t *testing.T) {
			d, _ := openFixture(t, src)
			p, _, _ := d.Profile(alias, "default")
			p.User = "u"
			if err := d.SetProfile(alias, "default", p); err != nil {
				t.Fatal(err)
			}
			out, err := d.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(out), "# old: y"); n != 1 {
				t.Errorf("comment appears %d times:\n%s", n, out)
			}
		})
	}
}

func TestDocument_RefusesAnchorsAndAliases(t *testing.T) {
	src := "hosts:\n  srv:\n    default: &base\n      host: a\n  srv2:\n    default: *base\n  srv3:\n    default:\n      <<: *base\n      port: 2\n"
	for _, c := range []struct{ alias, network string }{{"srv", "default"}, {"srv2", "default"}, {"srv3", "default"}} {
		d, path := openFixture(t, src)
		if err := d.SetProfile(c.alias, c.network, SSHParams{Host: "b"}); err == nil {
			t.Errorf("%s: expected a refusal", c.alias)
		}
		if raw, _ := os.ReadFile(path); string(raw) != src {
			t.Errorf("%s: file changed", c.alias)
		}
	}

	d, _ := openFixture(t, src)
	d.RemoveHost("srv")
	if _, err := d.Bytes(); err == nil {
		t.Error("removing the anchor's host should not produce a file with a dangling alias")
	}
}

func TestOpen_EmptyDocuments(t *testing.T) {
	for _, src := range []string{"---\n", "--- # notes\n", "~\n", "null\n"} {
		d, _ := openFixture(t, src)
		if err := d.SetProfile("srv", "default", SSHParams{Host: "x"}); err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		out, err := d.Bytes()
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		cfg, err := decodeBytes(out)
		if err != nil || cfg.Hosts["srv"]["default"].Host != "x" {
			t.Errorf("%q: got %q (%v)", src, out, err)
		}
		if strings.Contains(src, "# notes") && !strings.Contains(string(out), "# notes") {
			t.Errorf("%q: comment lost: %q", src, out)
		}
	}
}

func TestDocument_CommentOnlyFileKeepsComments(t *testing.T) {
	src := "# my config\n# hosts:\n#   srv:\n"
	d, _ := openFixture(t, src)
	if err := d.SetProfile("srv", "default", SSHParams{Host: "x"}); err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := src + "\nhosts:\n  srv:\n    default:\n      host: x\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestDocument_EmptyHostsAndMissingHostsAreSpliced(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"null hosts": {
			"networks:\n    vpn:\n        checks:\n            - type: interface\n              match: wg0\n\nhosts:  # mine\n\ncache:\n    ttl: 7d\n",
			"networks:\n    vpn:\n        checks:\n            - type: interface\n              match: wg0\n\nhosts: # mine\n    srv:\n        default:\n            host: x\n\ncache:\n    ttl: 7d\n",
		},
		"no hosts key": {
			"networks:\n    vpn:\n        checks:\n            - type: interface\n              match: wg0\n",
			"networks:\n    vpn:\n        checks:\n            - type: interface\n              match: wg0\n\nhosts:\n    srv:\n        default:\n            host: x\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, _ := openFixture(t, c.src)
			if err := d.SetProfile("srv", "default", SSHParams{Host: "x"}); err != nil {
				t.Fatal(err)
			}
			out, err := d.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", out, c.want)
			}
		})
	}
}

func TestDocument_RemoveLastThenAdd(t *testing.T) {
	src := "networks: {}\n\nhosts:\n  only:\n    default:\n      host: a\n\ncache:\n  ttl: 7d\n"
	d, path := openFixture(t, src)
	d.RemoveHost("only")
	if err := d.Write(); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetProfile("new", "default", SSHParams{Host: "b"}); err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := "networks: {}\n\nhosts:\n  new:\n    default:\n      host: b\n\ncache:\n  ttl: 7d\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestDocument_CRLFStaysCRLF(t *testing.T) {
	src := "hosts:\r\n  a:\r\n    default:\r\n      host: a\r\n  b:\r\n    default:\r\n      host: b\r\n"
	d, _ := openFixture(t, src)
	if err := d.SetProfile("a", "default", SSHParams{Host: "a", User: "u"}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProfile("c", "default", SSHParams{Host: "c"}); err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if n, crlf := strings.Count(string(out), "\n"), strings.Count(string(out), "\r\n"); n != crlf {
		t.Errorf("mixed line endings (%d LF, %d CRLF):\n%q", n, crlf, out)
	}
}

func TestResolveSymlinks_DotDotThroughSymlinkedDir(t *testing.T) {
	// ~/.config -> dotfiles/config; dotfiles/config/sshroute/config.yaml -> ../../shared/sshroute.yaml
	home := t.TempDir()
	shared := filepath.Join(home, "dotfiles", "shared", "sshroute.yaml")
	if err := os.MkdirAll(filepath.Dir(shared), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shared, []byte("hosts:\n  a:\n    default:\n      host: a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "dotfiles", "config", "sshroute"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../shared/sshroute.yaml", filepath.Join(home, "dotfiles", "config", "sshroute", "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "dotfiles", "config"), filepath.Join(home, ".config")); err != nil {
		t.Fatal(err)
	}

	got, err := resolveSymlinks(filepath.Join(home, ".config", "sshroute", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(shared)
	if got != want {
		t.Errorf("resolved to %q, want %q", got, want)
	}
}

func TestDocument_DropsGroupAndOtherWrite(t *testing.T) {
	d, path := openFixture(t, editFixture)
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.RemoveHost("db")
	if err := d.Write(); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", fi.Mode().Perm())
	}
}
