// Package config — edit changes the config file in place for add and remove.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Document is a config file opened for editing.
//
// Edits are made to the YAML node tree, but Write only re-encodes the host
// entries that changed and splices them back into the original text. The rest
// of the file (comments, blank lines, key order, quoting, "~" in key paths)
// is written back byte for byte. When a splice is not possible, or does not
// decode to the same config as the edited tree, the whole tree is re-encoded
// instead, which keeps comments but not blank lines.
type Document struct {
	path string      // file that is written: the config path with symlinks resolved
	mode os.FileMode // permissions of the existing file, 0600 for a new one
	src  []byte

	doc   *yaml.Node // document node; Content[0] is root
	root  *yaml.Node // top-level mapping
	hosts *yaml.Node // the hosts mapping; nil until there is one

	spans   map[string]lineSpan // alias -> the lines its entry occupies in src
	aliases []string            // aliases in src order
	col     int                 // column (0-based) of the host keys in src
	step    int                 // indentation width used in src
	dirty   map[string]bool     // aliases set or removed since Open
}

// lineSpan is a range of 0-based line indexes in src, end exclusive.
type lineSpan struct{ start, end int }

// maxSymlinks bounds symlink resolution, like the kernel's ELOOP limit.
const maxSymlinks = 40

// Open reads the config file at path for editing. An empty path means
// DefaultConfigPath. A missing file opens as an empty config. The file must
// parse and pass Validate, as with Load.
func Open(path string) (*Document, error) {
	if path == "" {
		var err error
		if path, err = DefaultConfigPath(); err != nil {
			return nil, fmt.Errorf("resolving config path: %w", err)
		}
	}

	real, err := resolveSymlinks(path)
	if err != nil {
		return nil, err
	}

	d := &Document{path: real, mode: 0o600, dirty: make(map[string]bool)}

	data, err := os.ReadFile(real) // #nosec G304 -- path is the user's own config file, explicitly provided or resolved from trusted XDG/home locations
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("reading config file %q: %w", real, err)
	default:
		d.src = data
		if fi, err := os.Stat(real); err == nil {
			// Keep the mode, but never leave the file writable by others:
			// exec network checks in it run commands.
			d.mode = fi.Mode().Perm() &^ 0o022
		}
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(d.src, &doc); err != nil {
		return nil, fmt.Errorf("parsing config file %q: %w", real, err)
	}
	if doc.Kind == 0 {
		// Missing, empty or comments only. Keep the comments on the new
		// document so neither the splice check nor a re-encode drops them.
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
		var comments []string
		for _, l := range splitLines(d.src) {
			if isComment(l) {
				comments = append(comments, strings.TrimSpace(l))
			}
		}
		doc.HeadComment = strings.Join(comments, "\n")
	}
	d.doc = &doc
	d.root = doc.Content[0]
	if isNull(d.root) { // "---", "~", "null": an empty config, as Load treats it
		toMapping(d.root)
	}
	if d.root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("config file %q: top level is not a mapping", real)
	}

	if len(d.src) > 0 {
		cfg, err := decodeConfig(d.doc)
		if err != nil {
			return nil, fmt.Errorf("parsing config file %q: %w", real, err)
		}
		if err := Validate(cfg); err != nil {
			return nil, fmt.Errorf("invalid config %q: %w", real, err)
		}
	}

	if v := mapValue(d.root, "hosts"); v != nil {
		if isNull(v) {
			toMapping(v)
		}
		if v.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("config file %q: hosts is not a mapping", real)
		}
		d.hosts = v
		d.indexHosts()
	}
	d.step = detectStep(d.root)
	return d, nil
}

// Path returns the file Write will write, with symlinks resolved.
func (d *Document) Path() string { return d.path }

// Profile returns the profile for alias and network exactly as written in the
// file (no "~" expansion), and whether it exists.
func (d *Document) Profile(alias, network string) (SSHParams, bool, error) {
	var p SSHParams
	h := mapValue(d.hosts, alias)
	if h == nil {
		return p, false, nil
	}
	n := mapValue(h, network)
	if n == nil {
		return p, false, nil
	}
	if err := n.Decode(&p); err != nil {
		return p, false, fmt.Errorf("host %q profile %q: %w", alias, network, err)
	}
	return p, true, nil
}

// SetProfile writes p as the profile for alias and network. Fields already in
// the file that keep their value are left untouched, so their comments and
// formatting survive; zero fields are removed.
func (d *Document) SetProfile(alias, network string, p SSHParams) error {
	if d.hosts == nil {
		d.hosts = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		d.root.Content = append(d.root.Content, strNode("hosts"), d.hosts)
	}
	host, err := childMapping(d.hosts, alias)
	if err != nil {
		return fmt.Errorf("host %q: %w", alias, err)
	}
	prof, err := childMapping(host, network)
	if err != nil {
		return fmt.Errorf("host %q profile %q: %w", alias, network, err)
	}
	if err := mergeParams(prof, p); err != nil {
		return fmt.Errorf("host %q profile %q: %w", alias, network, err)
	}
	d.dirty[alias] = true
	return nil
}

// RemoveHost deletes alias and all its profiles. It reports whether the
// alias existed.
func (d *Document) RemoveHost(alias string) bool {
	i := mapIndex(d.hosts, alias)
	if i < 0 {
		return false
	}
	d.hosts.Content = append(d.hosts.Content[:i], d.hosts.Content[i+2:]...)
	d.dirty[alias] = true
	return true
}

// Bytes returns the file contents after the edits. The result always passes
// Validate and decodes to exactly the edited config.
func (d *Document) Bytes() ([]byte, error) {
	want, err := decodeConfig(d.doc)
	if err != nil {
		return nil, err
	}
	if err := Validate(want); err != nil {
		return nil, fmt.Errorf("config after edit is invalid: %w", err)
	}

	// The splice is only used if it means the same as the edited tree,
	// comments included: line positions decide which host a comment line
	// travels with, yaml.v3's own rules decide which node it is attached to,
	// and the two can disagree.
	if out, ok := d.splice(); ok {
		doc, err := parseDoc(out)
		if err == nil {
			got, err := decodeConfig(doc)
			if err == nil && reflect.DeepEqual(got, want) && slicesEqual(commentsOf(doc), commentsOf(d.doc)) {
				return out, nil
			}
		}
		slog.Debug("config splice did not round-trip, re-encoding the whole file", "path", d.path)
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(d.step)
	if err := enc.Encode(d.doc); err != nil {
		return nil, fmt.Errorf("encoding config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encoding config: %w", err)
	}
	out := buf.Bytes()
	// Removing a host that holds an anchor other hosts refer to leaves an
	// alias with nothing to point at; never write that.
	if got, err := decodeBytes(out); err != nil || !reflect.DeepEqual(got, want) {
		return nil, errors.New("the edit cannot be written without breaking the file (YAML anchors or aliases?); edit it by hand")
	}
	return out, nil
}

// Write saves the edits atomically to Path, keeping the file's permissions.
// A symlinked config stays a symlink: the file it points to is replaced.
func (d *Document) Write() error {
	data, err := d.Bytes()
	if err != nil {
		return err
	}
	if err := writeAtomic(d.path, data, d.mode); err != nil {
		return err
	}
	slog.Debug("config saved", "path", d.path)
	return nil
}

// ---------------------------------------------------------------------------
// splicing

// indexHosts records where each host entry sits in src, for splice.
func (d *Document) indexHosts() {
	if len(d.src) == 0 || d.hosts.Style&yaml.FlowStyle != 0 {
		return
	}
	lines := splitLines(d.src)
	n := len(d.hosts.Content) / 2
	if n == 0 {
		return
	}
	spans := make(map[string]lineSpan, n)
	starts := make([]int, n)
	for i := 0; i < n; i++ {
		k := d.hosts.Content[2*i]
		start := k.Line - 1
		// Comment lines directly above the key, at the key's own indentation,
		// belong to it: yaml.v3 parses them as its head comment. Deeper ones
		// stay with the entry above.
		for start > 0 && isComment(lines[start-1]) && indentOf(lines[start-1]) == k.Column-1 {
			start--
		}
		starts[i] = start
	}
	for i := 0; i < n; i++ {
		k := d.hosts.Content[2*i]
		var end int
		if i+1 < n {
			end = starts[i+1]
		} else {
			// The last entry runs until something less indented than its key.
			end = len(lines)
			for j := k.Line; j < len(lines); j++ {
				if !isBlank(lines[j]) && indentOf(lines[j]) < k.Column-1 {
					end = j
					break
				}
			}
		}
		for end > starts[i]+1 && isBlank(lines[end-1]) {
			end--
		}
		spans[k.Value] = lineSpan{starts[i], end}
		d.aliases = append(d.aliases, k.Value)
	}
	d.spans = spans
	d.col = d.hosts.Content[0].Column - 1
}

// splice rebuilds the file from src, replacing only the dirty host entries.
// ok is false when the hosts section cannot be spliced (flow style with
// entries, for example); Bytes then re-encodes the whole tree.
func (d *Document) splice() ([]byte, bool) {
	if len(d.src) == 0 || d.hosts == nil {
		return nil, false
	}
	lines := splitLines(d.src)
	eol := "\n"
	if len(lines) > 0 && strings.HasSuffix(lines[0], "\r\n") {
		eol = "\r\n"
	}
	if len(lines) > 0 && !strings.HasSuffix(lines[len(lines)-1], "\n") {
		lines[len(lines)-1] += eol
	}

	type edit struct {
		span lineSpan
		text string
	}
	var edits []edit

	hostsKey := d.root.Content[mapIndex(d.root, "hosts")]
	col := hostsKey.Column - 1 + d.step
	insertAt := 0 // line index where new aliases go
	sep := ""     // goes before each new alias
	prefix := ""  // goes before all new aliases

	switch {
	case d.spans != nil:
		col = d.col
		for _, s := range d.spans {
			insertAt = max(insertAt, s.end)
		}
		if d.spacedEntries(lines) {
			sep = "\n" // keep the blank line between entries if the file uses one
		}
	case hostsKey.Line > 0:
		// A hosts key with no entries: "hosts:", "hosts: {}" (sshroute init),
		// "hosts: ~". New aliases go right below it as a block.
		header, ok := emptyHostsHeader(lines[hostsKey.Line-1])
		if !ok {
			return nil, false
		}
		insertAt = hostsKey.Line
		edits = append(edits, edit{lineSpan{hostsKey.Line - 1, hostsKey.Line}, header})
	default:
		// No hosts key in the file yet (or only comments): append one.
		col = d.step
		insertAt = len(lines)
		if insertAt > 0 && !isBlank(lines[insertAt-1]) {
			prefix = "\n"
		}
		prefix += "hosts:\n"
	}

	for _, alias := range d.aliases {
		if !d.dirty[alias] {
			continue
		}
		text := ""
		if i := mapIndex(d.hosts, alias); i >= 0 {
			text = encodeEntry(d.hosts.Content[i], d.hosts.Content[i+1], col, d.step)
		}
		edits = append(edits, edit{d.spans[alias], text})
	}

	var added strings.Builder
	for i := 0; i < len(d.hosts.Content); i += 2 {
		k := d.hosts.Content[i]
		if _, existed := d.spans[k.Value]; existed || !d.dirty[k.Value] {
			continue
		}
		if added.Len() == 0 {
			added.WriteString(prefix)
		}
		added.WriteString(sep)
		added.WriteString(encodeEntry(k, d.hosts.Content[i+1], col, d.step))
	}
	if added.Len() > 0 {
		edits = append(edits, edit{lineSpan{insertAt, insertAt}, added.String()})
	}

	// A removed entry takes the blank line that separated it from a
	// neighbouring host with it, but not one that separates the hosts from
	// the next section.
	first := len(lines)
	for _, sp := range d.spans {
		first = min(first, sp.start)
	}
	for i, e := range edits {
		if e.text != "" || e.span.start == e.span.end {
			continue
		}
		blankBefore := e.span.start > 0 && isBlank(lines[e.span.start-1])
		blankAfter := e.span.end < len(lines) && isBlank(lines[e.span.end])
		hostBefore := e.span.start > first
		switch {
		case blankAfter && d.hostAfter(lines, e.span.end):
			edits[i].span.end++
		case blankBefore && hostBefore:
			edits[i].span.start--
		}
	}

	// Bottom up, so earlier line indexes stay valid. An insert sorts before a
	// replacement that starts on the same line.
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].span.start != edits[j].span.start {
			return edits[i].span.start > edits[j].span.start
		}
		return edits[i].span.end < edits[j].span.end
	})
	for _, e := range edits {
		text := e.text
		if eol != "\n" {
			text = strings.ReplaceAll(text, "\n", eol)
		}
		repl := splitLines([]byte(text))
		lines = append(lines[:e.span.start], append(repl, lines[e.span.end:]...)...)
	}
	return []byte(strings.Join(lines, "")), true
}

// hostAfter reports whether the first non-blank line at or after i is
// another host entry (indented like the host keys).
func (d *Document) hostAfter(lines []string, i int) bool {
	for ; i < len(lines); i++ {
		if !isBlank(lines[i]) {
			return indentOf(lines[i]) >= d.col
		}
	}
	return false
}

// spacedEntries reports whether host entries in src are separated by blank lines.
func (d *Document) spacedEntries(lines []string) bool {
	for _, alias := range d.aliases {
		s := d.spans[alias]
		if s.end < len(lines) && isBlank(lines[s.end]) {
			return true
		}
	}
	return false
}

// detectStep guesses the indentation width from the first block mapping
// nested under another (hosts first, then the whole file), falling back to 2.
func detectStep(root *yaml.Node) int {
	var find func(n *yaml.Node) int
	find = func(n *yaml.Node) int {
		if n.Kind != yaml.MappingNode || n.Style&yaml.FlowStyle != 0 {
			return 0
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if v.Kind == yaml.MappingNode && v.Style&yaml.FlowStyle == 0 && len(v.Content) > 0 && v.Content[0].Line > k.Line {
				if step := v.Content[0].Column - k.Column; step > 0 {
					return step
				}
			}
			if step := find(v); step > 0 {
				return step
			}
		}
		return 0
	}
	if h := mapValue(root, "hosts"); h != nil {
		if step := find(h); step > 0 {
			return step
		}
	}
	if step := find(root); step > 0 {
		return step
	}
	return 2
}

// encodeEntry renders one "alias: {...}" pair at column col.
func encodeEntry(k, v *yaml.Node, col, step int) string {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(step)
	_ = enc.Encode(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{k, v}})
	_ = enc.Close()
	pad := strings.Repeat(" ", col)
	var out strings.Builder
	for _, l := range splitLines(buf.Bytes()) {
		if !isBlank(l) {
			out.WriteString(pad)
		}
		out.WriteString(l)
	}
	return out.String()
}

// ---------------------------------------------------------------------------
// node helpers

// mergeParams updates the profile mapping m to hold p.
func mergeParams(m *yaml.Node, p SSHParams) error {
	fields := []struct {
		key  string
		val  any
		zero bool
	}{
		{"host", p.Host, p.Host == ""},
		{"port", p.Port, p.Port == 0},
		{"user", p.User, p.User == ""},
		{"key", p.Key, p.Key == ""},
		{"jump", p.Jump, p.Jump == ""},
		{"comment", p.Comment, p.Comment == ""},
		{"tags", p.Tags, len(p.Tags) == 0},
		{"options", p.Options, len(p.Options) == 0},
	}
	for _, f := range fields {
		i := mapIndex(m, f.key)
		if f.zero {
			if i >= 0 {
				m.Content = append(m.Content[:i], m.Content[i+2:]...)
			}
			continue
		}
		if i >= 0 && sameValue(m.Content[i+1], f.val) {
			continue
		}
		var v yaml.Node
		if err := v.Encode(f.val); err != nil {
			return fmt.Errorf("encoding %s: %w", f.key, err)
		}
		if i >= 0 {
			old := m.Content[i+1]
			v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment
			if old.Style&yaml.FlowStyle != 0 && (v.Kind == yaml.SequenceNode || v.Kind == yaml.MappingNode) {
				v.Style |= yaml.FlowStyle
			}
			m.Content[i+1] = &v
		} else {
			m.Content = append(m.Content, strNode(f.key), &v)
		}
	}
	return nil
}

// sameValue reports whether node n decodes to want.
func sameValue(n *yaml.Node, want any) bool {
	got := reflect.New(reflect.TypeOf(want))
	if err := n.Decode(got.Interface()); err != nil {
		return false
	}
	return reflect.DeepEqual(got.Elem().Interface(), want)
}

// childMapping returns the mapping under key in m, creating it if needed.
func childMapping(m *yaml.Node, key string) (*yaml.Node, error) {
	v := mapValue(m, key)
	if v == nil {
		v = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		m.Content = append(m.Content, strNode(key), v)
		return v, nil
	}
	switch {
	case v.Kind == yaml.AliasNode:
		return nil, fmt.Errorf("is a YAML alias (*%s); edit it by hand", v.Value)
	case v.Anchor != "":
		return nil, fmt.Errorf("has a YAML anchor (&%s) other entries may share; edit it by hand", v.Anchor)
	case mapIndex(v, "<<") >= 0:
		return nil, errors.New("uses a YAML merge key (<<); edit it by hand")
	}
	if isNull(v) {
		toMapping(v)
	}
	if v.Kind != yaml.MappingNode {
		return nil, errors.New("not a mapping")
	}
	return v, nil
}

func mapIndex(m *yaml.Node, key string) int {
	if m == nil {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	if i := mapIndex(m, key); i >= 0 {
		return m.Content[i+1]
	}
	return nil
}

func strNode(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "")
}

// toMapping turns an empty value ("hosts:" with nothing after it) into an
// empty block mapping in place.
func toMapping(n *yaml.Node) {
	n.Kind, n.Tag, n.Value, n.Style = yaml.MappingNode, "!!map", "", 0
}

func decodeConfig(doc *yaml.Node) (*Config, error) {
	var cfg Config
	if err := doc.Decode(&cfg); err != nil {
		return nil, err
	}
	if cfg.Networks == nil {
		cfg.Networks = make(map[string]NetworkDefinition)
	}
	if cfg.Hosts == nil {
		cfg.Hosts = make(map[string]HostConfig)
	}
	return &cfg, nil
}

func parseDoc(b []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 {
		return nil, errors.New("empty document")
	}
	return &doc, nil
}

func decodeBytes(b []byte) (*Config, error) {
	doc, err := parseDoc(b)
	if err != nil {
		return nil, err
	}
	return decodeConfig(doc)
}

// commentsOf returns every comment line in the tree, trimmed and sorted, so
// two trees can be compared regardless of which node a comment hangs on.
func commentsOf(n *yaml.Node) []string {
	var out []string
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		for _, c := range []string{n.HeadComment, n.LineComment, n.FootComment} {
			for _, l := range strings.Split(c, "\n") {
				if l = strings.TrimSpace(l); l != "" {
					out = append(out, l)
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(n)
	sort.Strings(out)
	return out
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// text helpers

// splitLines splits b into lines, each keeping its trailing newline.
func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	var out []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

func isBlank(l string) bool { return strings.TrimSpace(l) == "" }

func isComment(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "#") }

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// emptyHostsHeader takes a "hosts:" line whose value is empty ("", "{}",
// "~", "null") and returns it as a plain "hosts:" line for a block mapping,
// keeping any trailing comment. ok is false for any other value.
func emptyHostsHeader(l string) (string, bool) {
	eol := l[len(strings.TrimRight(l, "\r\n")):]
	key, rest, ok := strings.Cut(strings.TrimRight(l, "\r\n"), ":")
	if !ok {
		return "", false
	}
	value, comment := rest, ""
	if i := strings.Index(rest, "#"); i >= 0 {
		value, comment = rest[:i], rest[i:]
	}
	switch strings.TrimSpace(value) {
	case "", "{}", "~", "null", "Null", "NULL":
	default:
		return "", false
	}
	if comment != "" {
		comment = " " + comment
	}
	return key + ":" + comment + eol, true
}

// ---------------------------------------------------------------------------
// files

// resolveSymlinks follows symlinks at path, including a dangling final one,
// and returns the file that should be written. Writing through the link
// instead of renaming over it keeps a symlinked config (a dotfiles repo, for
// example) a symlink.
func resolveSymlinks(path string) (string, error) {
	p := path
	for range maxSymlinks {
		fi, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			return p, nil
		}
		if err != nil {
			return "", fmt.Errorf("reading config path %q: %w", p, err)
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			return p, nil
		}
		target, err := os.Readlink(p)
		if err != nil {
			return "", fmt.Errorf("reading symlink %q: %w", p, err)
		}
		if !filepath.IsAbs(target) {
			// ".." in the target is relative to the real directory, not to
			// the path we came through, as the kernel resolves it.
			dir := filepath.Dir(p)
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
			target = filepath.Join(dir, target)
		}
		p = target
	}
	return "", fmt.Errorf("config path %q: too many levels of symbolic links", path)
}

// writeAtomic writes data to path through a temp file in the same directory
// and a rename. Parent directories are created with mode 0700.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating config directory %q: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".sshroute-config-*.yaml.tmp")
	if err != nil {
		return fmt.Errorf("creating temp file in %q: %w", dir, err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("setting permissions on temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing config to temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("renaming temp file to %q: %w", path, err)
	}
	committed = true
	return nil
}
