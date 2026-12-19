package rlios

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"
	"unicode/utf16"
)

// Writing a .rwlbackup (RawlineMobile's RwlBackup.write and BackupExport): the app builds the desktop
// schema's SQLite database with the system SQLite; this wraps it as format 2, the newest the desktop reads.

func writeQString(w *bufio.Writer, s string) {
	units := utf16.Encode([]rune(s))
	_ = binary.Write(w, binary.LittleEndian, uint32(len(units)*2))
	for _, u := range units {
		_ = binary.Write(w, binary.LittleEndian, u)
	}
}

// WriteBackup wraps the database at dbPath into a .rwlbackup at outPath. profiles and settings say which
// parts the database holds.
func WriteBackup(dbPath, outPath, deviceID, deviceName, appVersion string, profiles, settings bool) error {
	db, err := os.Open(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	info, err := db.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 0xFFFFFFFD {
		return errors.New("the database is too large for a backup")
	}
	meta, _ := json.Marshal(map[string]any{
		"ios":            map[string]any{"app_version": appVersion, "icons": false},
		"app_version":    appVersion,
		"backup_version": 2,
		"created_at":     time.Now().Format("Mon Jan 2 15:04:05 2006"),
		"device":         map[string]any{"id": deviceID, "name": deviceName},
		"parts":          map[string]any{"icons": false, "otp": false, "profiles": profiles, "routes": false, "settings": settings},
		"platform":       "ios",
	})
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 64<<10)
	w.WriteString("THRN")
	_ = binary.Write(w, binary.LittleEndian, uint32(2))
	writeQString(w, string(meta))
	_ = binary.Write(w, binary.LittleEndian, uint32(1))
	writeQString(w, "database")
	_ = binary.Write(w, binary.LittleEndian, uint32(info.Size()))
	if _, err = io.Copy(w, db); err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(outPath)
	}
	return err
}

// BackupOutbound returns what a profile stores as its desktop outbound_json: the sing-box outbound
// (Xray outbounds and native transports in RawlineMobile's own JSON, its type and settings), "" for a
// group or anything with nothing to carry.
func BackupOutbound(profileJSON string) string {
	var p Profile
	if json.Unmarshal([]byte(profileJSON), &p) != nil {
		return ""
	}
	var out map[string]any
	switch {
	case p.Carrier != nil:
		out = map[string]any{}
		for k, v := range p.Carrier {
			out[k] = v
		}
		out["type"] = p.Type
	case p.Outbound != nil:
		out = p.Outbound
	case p.Xray != nil:
		out = p.Xray
	default:
		return ""
	}
	out["tag"] = p.Name
	b, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(b)
}
