package rlios

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf16"
)

// Rawline's .rwlbackup container (RawlineMobile's RwlBackup.kt, the desktop's dialog_basic_settings.cpp):
// a little-endian Qt_6_0 QDataStream of "THRN", a quint32 format version (1..2), the metadata JSON as a
// QString and a QMap<QString, QByteArray> of files, of which "database" is the desktop's SQLite file.
// iOS reads the profiles and subscriptions out of that database with the system SQLite.

const rwlNull = 0xFFFFFFFF

type rwlReader struct{ r *bufio.Reader }

func (b rwlReader) u32() (uint32, error) {
	var v uint32
	err := binary.Read(b.r, binary.LittleEndian, &v)
	return v, err
}

func (b rwlReader) qstring() (string, bool, error) {
	n, err := b.u32()
	if err != nil || n == rwlNull {
		return "", false, err
	}
	if n%2 != 0 || n > 16<<20 {
		return "", false, errors.New("damaged backup file: bad text")
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(b.r, raw); err != nil {
		return "", false, err
	}
	units := make([]uint16, n/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	return string(utf16.Decode(units)), true, nil
}

// ExtractBackupDatabase checks a .rwlbackup file, writes its database to dbPath and returns the
// metadata JSON ({"platform", "created_at", "device":{"name"}, "parts":{...}}).
func ExtractBackupDatabase(backupPath, dbPath string) (string, error) {
	f, err := os.Open(backupPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := rwlReader{bufio.NewReaderSize(f, 64<<10)}
	magic := make([]byte, 4)
	if _, err := io.ReadFull(r.r, magic); err != nil || string(magic) != "THRN" {
		return "", errors.New("not a Rawline backup file")
	}
	version, err := r.u32()
	if err != nil || version < 1 || version > 2 {
		return "", fmt.Errorf("unsupported backup format version %d", version)
	}
	meta, _, err := r.qstring()
	if err != nil {
		return "", errors.New("damaged backup file")
	}
	if !json.Valid([]byte(meta)) {
		meta = "{}"
	}
	count, err := r.u32()
	if err != nil || count == rwlNull {
		return "", errors.New("damaged backup file: entry count")
	}
	found := false
	for i := uint32(0); i < count; i++ {
		key, ok, err := r.qstring()
		if err != nil || !ok {
			return "", errors.New("damaged backup file: entry name")
		}
		size, err := r.u32()
		if err != nil {
			return "", errors.New("damaged backup file: entry size")
		}
		if size == rwlNull {
			size = 0
		}
		if key != "database" || found {
			if _, err := r.r.Discard(int(size)); err != nil {
				return "", errors.New("damaged backup file: truncated")
			}
			continue
		}
		out, err := os.Create(dbPath)
		if err != nil {
			return "", err
		}
		_, err = io.CopyN(out, r.r, int64(size))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", errors.New("damaged backup file: truncated database")
		}
		found = true
	}
	if !found {
		return "", errors.New("the backup holds no profiles database")
	}
	return meta, nil
}
