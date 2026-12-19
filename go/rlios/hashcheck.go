package rlios

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// VK hash check (RawlineMobile's CarrierHashCheck with qWDTT's -check-hashes protocol): each hash is asked for
// TURN anonymously, one after another; only the verdict reaches the app, never VK's text (it can echo the link).

var hashVerdicts = map[string]string{
	"ok":            "TURN доступен",
	"dead":          "Звонок закрыт или хеш недействителен",
	"captcha":       "Нужна капча VK",
	"limited":       "VK ограничил частоту запросов",
	"network":       "Не достучались по сети/DNS",
	"full":          "Звонок переполнен",
	"blocked":       "VK закрыл доступ к звонку",
	"auth_required": "Нужен вход в VK",
}

// HashCheckCallback receives each hash's state: finished false while it is checked.
type HashCheckCallback interface {
	OnResult(index int32, status, message string, finished bool)
	OnDone(err string)
}

// hashCheckLine reads one HASH_CHECK_START|n|hash or HASH_CHECK|n|hash|status|message line.
func hashCheckLine(line string, hashes []string) (index int, status, message string, finished, ok bool) {
	start := strings.HasPrefix(line, "HASH_CHECK_START|")
	if !start && !strings.HasPrefix(line, "HASH_CHECK|") {
		return
	}
	n := 5
	if start {
		n = 3
	}
	parts := strings.SplitN(strings.TrimRight(line, "\r\n"), "|", n)
	if len(parts) != n {
		return
	}
	i, err := strconv.Atoi(parts[1])
	if err != nil || i < 1 || i > len(hashes) || parts[2] != hashes[i-1] {
		return
	}
	if start {
		return i - 1, "checking", "Проверяется…", false, true
	}
	message, known := hashVerdicts[parts[3]]
	if !known {
		message = "Диагностика не удалась"
	}
	return i - 1, parts[3], message, true, true
}

func validHashes(list []string) error {
	if len(list) < 1 || len(list) > 6 {
		return errors.New("нужно от одного до шести хешей VK")
	}
	for _, h := range list {
		if len(h) < 8 || len(h) > 512 || strings.ContainsAny(h, "/|, \t\r\n") {
			return errors.New("некорректный хеш VK")
		}
	}
	return nil
}

// ProfileHashes is the VK hashes of a qWDTT or WDTT Plus profile, comma-separated ("" when it has none).
func ProfileHashes(profileJSON string) string {
	var p Profile
	if err := json.Unmarshal([]byte(profileJSON), &p); err != nil || (p.Type != "qwdtt" && p.Type != "wdttplus") {
		return ""
	}
	var out []string
	switch v := p.Carrier["hashes"].(type) {
	case []any:
		for _, h := range v {
			if s, ok := h.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = v
	}
	return strings.Join(out, ",")
}
