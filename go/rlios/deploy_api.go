package rlios

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// The app's side of server installs. Servers travel as JSON objects of strings; the app keeps them in the
// Keychain (SSH passwords and keys never leave the device).

func parseDeployServer(text string) (deployServer, error) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, errors.New("повреждённые данные сервера")
	}
	s := deployServer{}
	for k, v := range raw {
		switch x := v.(type) {
		case string:
			s[k] = x
		case nil:
		default:
			b, _ := json.Marshal(x)
			s[k] = strings.Trim(string(b), `"`)
		}
	}
	return s, nil
}

func (s deployServer) json() string {
	b, _ := json.Marshal(map[string]string(s))
	return string(b)
}

// DeployNewServer returns a new server of the kind with the installers' defaults.
func DeployNewServer(kind string) string { return newDeployServer(kind).json() }

// DeployValidate checks a server as the editor saves it (install=false) or before an install.
func DeployValidate(serverJSON string, install bool) error {
	s, err := parseDeployServer(serverJSON)
	if err != nil {
		return err
	}
	return s.validate(install)
}

// DeployLink returns the profile link of an installed qWDTT or CSQTT server ("" for others).
func DeployLink(serverJSON string) string {
	s, err := parseDeployServer(serverJSON)
	if err != nil || (s["kind"] != "qwdtt" && s["kind"] != "csqtt") {
		return ""
	}
	return deployLink(s)
}

// DeployRunning reports whether an operation is going.
func DeployRunning() bool {
	deployMu.Lock()
	defer deployMu.Unlock()
	return deployCurrent != nil
}

// DeployStart installs (or removes) the server. savedJSON is the array of every saved server: automatic ports
// avoid the ones other services hold on the same VPS.
func DeployStart(serverJSON, savedJSON string, uninstall bool, listener DeployListener) error {
	s, err := parseDeployServer(serverJSON)
	if err != nil {
		return err
	}
	var savedRaw []json.RawMessage
	_ = json.Unmarshal([]byte(savedJSON), &savedRaw)
	var saved []deployServer
	for _, r := range savedRaw {
		if o, err := parseDeployServer(string(r)); err == nil {
			saved = append(saved, o)
		}
	}
	deployMu.Lock()
	if deployCurrent != nil {
		deployMu.Unlock()
		return errors.New("уже идёт другая операция с сервером")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &deployRun{ctx: ctx, cancel: cancel, l: listener, s: s, trust: make(chan bool, 1), answer: make(chan int, 1)}
	deployCurrent = r
	deployMu.Unlock()
	if !uninstall && s["manualPorts"] != "true" && s["kind"] != "olcrtc" {
		chooseAutoPorts(s, saved)
	}
	if s["kind"] == "mrtt" && s["manualPorts"] != "true" {
		s["sshPort"] = "22"
	}
	go func() {
		config, err := r.run(uninstall)
		text := ""
		if err != nil {
			r.mu.Lock()
			stopping := r.stopping
			r.mu.Unlock()
			if stopping || errors.Is(err, context.Canceled) {
				text = "Операция остановлена. Уже выполненные на VPS шаги не откатываются: при необходимости запустите установку или удаление заново."
			} else {
				text = r.redact(err.Error())
			}
		}
		deployMu.Lock()
		deployCurrent = nil
		deployMu.Unlock()
		cancel()
		listener.Finished(s.json(), config, text)
	}()
	return nil
}

func currentDeploy() *deployRun {
	deployMu.Lock()
	defer deployMu.Unlock()
	return deployCurrent
}

// DeployApproveHost answers Trust.
func DeployApproveHost(approved bool) {
	if r := currentDeploy(); r != nil {
		select {
		case r.trust <- approved:
		default:
		}
	}
}

// DeployAnswer answers Question with an option index, or -1.
func DeployAnswer(choice int) {
	if r := currentDeploy(); r != nil {
		select {
		case r.answer <- choice:
		default:
		}
	}
}

// DeployCancel breaks the running operation off.
func DeployCancel() {
	if r := currentDeploy(); r != nil {
		r.mu.Lock()
		r.stopping = true
		percent, conn := r.percent, r.conn
		r.mu.Unlock()
		r.l.Progress(percent, "Остановка…")
		r.cancel()
		if conn != nil {
			_ = conn.Close()
		}
	}
}

// FreeTurn's client list (FreeturnAdmin): JSON RPC of its install.sh over SSH, the host key already pinned.
func freeturnCall(serverJSON string, args ...string) (map[string]any, error) {
	s, err := parseDeployServer(serverJSON)
	if err != nil {
		return nil, err
	}
	if s["installed"] != "true" || s["hostKey"] == "" {
		return nil, errors.New("сервер FreeTurn не установлен из приложения")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r := &deployRun{ctx: ctx, cancel: cancel, l: silentListener{}, s: s, trust: make(chan bool), answer: make(chan int)}
	if err := r.connect(); err != nil {
		return nil, err
	}
	defer r.client.Close()
	quoted := []string{"bash", shellQuote(freeturnScript)}
	for _, a := range args {
		quoted = append(quoted, shellQuote(a))
	}
	root, input, err := rootStdinPlan(strings.Join(quoted, " "), r.sudoPassword(), "", "bash")
	if err != nil {
		return nil, err
	}
	_, out, err := r.exec(root, time.Minute, true, strings.NewReader(input))
	if err != nil {
		return nil, err
	}
	return freeturnData(out)
}

type silentListener struct{}

func (silentListener) Progress(int, string)            {}
func (silentListener) Log(string)                      {}
func (silentListener) Trust(string)                    {}
func (silentListener) Question(string, string, string) {}
func (silentListener) Finished(string, string, string) {}

// FreeturnClients returns the server's clients as a JSON array (name, self, ip, hs).
func FreeturnClients(serverJSON string) (string, error) {
	data, err := freeturnCall(serverJSON, "client-list")
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(data["clients"])
	return string(b), nil
}

// FreeturnAddClient adds a client and returns its freeturn:// link.
func FreeturnAddClient(serverJSON, name string) (string, error) {
	data, err := freeturnCall(serverJSON, "client-add", "--name="+name)
	if err != nil {
		return "", err
	}
	link, _ := data["link"].(string)
	return link, nil
}

// FreeturnClientLink returns a client's freeturn:// link.
func FreeturnClientLink(serverJSON, name string) (string, error) {
	data, err := freeturnCall(serverJSON, "client-conf", "--name="+name)
	if err != nil {
		return "", err
	}
	link, _ := data["link"].(string)
	return link, nil
}

// FreeturnRemoveClient removes a client.
func FreeturnRemoveClient(serverJSON, name string) error {
	_, err := freeturnCall(serverJSON, "client-remove", "--name="+name)
	return err
}
