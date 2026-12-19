package rlios

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestExtractBackupDatabase(t *testing.T) {
	var b bytes.Buffer
	u32 := func(v uint32) { _ = binary.Write(&b, binary.LittleEndian, v) }
	qs := func(s string) {
		units := utf16.Encode([]rune(s))
		u32(uint32(2 * len(units)))
		for _, u := range units {
			_ = binary.Write(&b, binary.LittleEndian, u)
		}
	}
	b.WriteString("THRN")
	u32(2)
	qs(`{"platform":"android","device":{"name":"Телефон"}}`)
	u32(2)
	qs("database")
	u32(6)
	b.WriteString("SQLite")
	qs("icons/a.png")
	u32(2)
	b.WriteString("xx")
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "b.rwlbackup"), filepath.Join(dir, "db")
	_ = os.WriteFile(src, b.Bytes(), 0o600)
	meta, err := ExtractBackupDatabase(src, dst)
	if err != nil || meta != `{"platform":"android","device":{"name":"Телефон"}}` {
		t.Fatalf("%v %s", err, meta)
	}
	if got, _ := os.ReadFile(dst); string(got) != "SQLite" {
		t.Fatalf("database %q", got)
	}
	_ = os.WriteFile(src, []byte("nope"), 0o600)
	if _, err := ExtractBackupDatabase(src, dst); err == nil {
		t.Fatal("accepted a non-backup")
	}
}

func TestWriteBackupRoundTrip(t *testing.T) {
	dir := t.TempDir()
	db, bak, back := filepath.Join(dir, "db"), filepath.Join(dir, "b.rwlbackup"), filepath.Join(dir, "back")
	if err := os.WriteFile(db, []byte("SQLite format 3\x00 тест"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteBackup(db, bak, "id", "Айфон", "1.0", true, false); err != nil {
		t.Fatal(err)
	}
	meta, err := ExtractBackupDatabase(bak, back)
	got, _ := os.ReadFile(back)
	if err != nil || string(got) != "SQLite format 3\x00 тест" || !strings.Contains(meta, `"name":"Айфон"`) || !strings.Contains(meta, `"profiles":true`) {
		t.Fatal(meta, err)
	}
	p := mustParse(t, "trojan://pw@t.example:443#T")
	raw, _ := json.Marshal(p)
	if out := BackupOutbound(string(raw)); !strings.Contains(out, `"type":"trojan"`) || !strings.Contains(out, `"tag":"T"`) {
		t.Fatal(out)
	}
}
