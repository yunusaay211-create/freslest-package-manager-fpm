package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"golang.org/x/term"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"
)

const publishUsage = `fpm publish --mode standalone|hosted --store ORIGIN --user NAME [--preview] [--password-stdin]
  standalone   Independent Fres3Party server, e.g. http://127.0.0.1:8787
  hosted       Fres3Party website with P-256 publisher sign-in
  --preview    Send the ZIP for server validation only
  Default      Preview, then submit the reviewed ZIP immediately
Use an existing Fres3Party account. A password prompt is hidden. Only pipe
a secret via --password-stdin from a password manager. No credential is saved.`

type storeClient struct {
	origin, user string
	http         *http.Client
	signing      *signer
}
type reply struct {
	ID       string `json:"id"`
	Version  int    `json:"version"`
	Salt     string `json:"salt"`
	IV       string `json:"iv"`
	Sealed   string `json:"sealed"`
	Device   string `json:"device"`
	Username string `json:"username"`
	Expires  int64  `json:"expires"`
	OK       bool   `json:"ok"`
}

func newStore(origin, user string) (*storeClient, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "" && u.Path != "/" || strings.Contains(origin, "#") {
		return nil, fmt.Errorf("use a store origin with no path, query or username")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
		return nil, fmt.Errorf("HTTPS required outside localhost or 127.0.0.1")
	}
	user = strings.ToLower(strings.TrimSpace(user))
	if len(user) < 3 || len(user) > 28 || strings.IndexFunc(user, func(c rune) bool { return !('a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '_' || c == '-') }) >= 0 || user[0] == '-' || user[0] == '_' {
		return nil, fmt.Errorf("use a valid Fres3Party publisher name")
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Timeout: 90 * time.Second, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &storeClient{origin: u.Scheme + "://" + u.Host, user: user, http: client}, nil
}
func (c *storeClient) post(path, media string, body []byte, bodyHash string, status int) (reply, error) {
	var out reply
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+path, bytes.NewReader(body))
	if err != nil {
		return out, fmt.Errorf("invalid request address")
	}
	req.Header.Set("Origin", c.origin)
	req.Header.Set("Content-Type", media)
	req.Header.Set("X-Fres3Party-Request", "1")
	req.Header.Set("User-Agent", "FPM/"+release)
	if c.signing != nil {
		if err = c.sign(req, path, bodyHash); err != nil {
			return out, err
		}
	}
	res, err := c.http.Do(req)
	if err != nil {
		return out, fmt.Errorf("%s: connection failed, check the store and its TLS certificate", path)
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		msg := map[int]string{400: "invalid submission or request", 401: "sign-in failed or expired", 403: "publisher access refused", 404: "endpoint unavailable (check --mode)", 409: "version or concurrent update conflict", 413: "upload too large", 429: "store rate limit or publishing cooldown", 503: "store unavailable or full"}[res.StatusCode]
		if msg == "" {
			msg = "unexpected response, redirects are disabled"
		}
		return out, fmt.Errorf("%s: HTTP %d, %s", path, res.StatusCode, msg)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, &out) != nil {
		return out, fmt.Errorf("invalid JSON response from %s", path)
	}
	return out, nil
}
func (c *storeClient) json(path string, data any) (reply, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return reply{}, err
	}
	defer clear(body)
	return c.post(path, "application/json", body, hash(body), 200)
}
func (c *storeClient) login(password []byte, mode string) error {
	if mode == "hosted" {
		return c.hostedLogin(password)
	}
	r, err := c.json("/api/login", map[string]string{"username": c.user, "password": string(password)})
	if err == nil && !r.OK {
		return fmt.Errorf("store did not confirm sign-in")
	}
	return err
}
func (c *storeClient) logout() error {
	endpoint := "/api/logout"
	if c.signing != nil {
		endpoint = "/api/publisher/forget"
	}
	_, err := c.json(endpoint, struct{}{})
	c.signing = nil
	return err
}
func readPassword(pipe bool) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if pipe {
		if term.IsTerminal(fd) {
			return nil, fmt.Errorf("--password-stdin requires a pipe")
		}
		line, err := bufio.NewReaderSize(os.Stdin, 1024).ReadSlice('\n')
		if err != nil && err != io.EOF {
			return nil, fmt.Errorf("unable to read password")
		}
		return bytes.TrimRight(line, "\r\n"), nil
	}
	if !term.IsTerminal(fd) {
		return nil, fmt.Errorf("use a terminal or explicitly pass --password-stdin")
	}
	fmt.Fprint(os.Stderr, "Fres3Party password: ")
	data, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return data, err
}
func publish(p project, b bundle, args []string) error {
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	mode := flags.String("mode", "", "")
	origin := flags.String("store", "", "")
	user := flags.String("user", "", "")
	pipe := flags.Bool("password-stdin", false, "")
	preview := flags.Bool("preview", false, "")
	if flags.Parse(args) != nil || flags.NArg() != 0 || (*mode != "hosted" && *mode != "standalone") {
		return fmt.Errorf("%s", publishUsage)
	}
	c, err := newStore(*origin, *user)
	if err != nil {
		return err
	}
	fmt.Printf("Fres3Party %s | %s | %s | SHA-256 %s\n", *mode, c.origin, b.name, hash(b.data))
	password, err := readPassword(*pipe)
	if err != nil {
		return err
	}
	if len(password) == 0 || len(password) > 512 {
		clear(password)
		return fmt.Errorf("missing or invalid password")
	}
	err = c.login(password, *mode)
	clear(password)
	if err != nil {
		return err
	}
	defer func() {
		if c.logout() != nil {
			fmt.Fprintln(os.Stderr, "Warning: server did not confirm logout. Check your Fres3Party sessions.")
		}
	}()
	return c.submit(p, b, *preview)
}
func (c *storeClient) submit(p project, b bundle, preview bool) error {
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	f, err := m.CreateFormFile("package", b.name)
	if err != nil {
		return err
	}
	if _, err = f.Write(b.data); err != nil {
		return err
	}
	if err = m.Close(); err != nil {
		return err
	}
	// Match the hosted store's canonical multipart field list, independent of boundaries.
	fields, _ := json.Marshal([]any{[]any{"package", []any{b.name, "application/octet-stream", len(b.data), hash(b.data)}}})
	check := func(path string, status int) error {
		r, err := c.post(path, m.FormDataContentType(), buf.Bytes(), hash(fields), status)
		if err != nil {
			return err
		}
		if r.ID != p.ID || r.Version != p.Version {
			return fmt.Errorf("%s: store returned an unexpected app or version", path)
		}
		return nil
	}
	if err = check("/api/preview", 200); err != nil {
		return err
	}
	if preview {
		fmt.Println("Preview accepted. No release submitted.")
		return nil
	}
	if err = check("/api/publish", 201); err != nil {
		return fmt.Errorf("%w. Check the store before retrying", err)
	}
	fmt.Printf("Store confirmed %s v%d\n", p.ID, p.Version)
	return nil
}
