// GoPanel: minimal hosting panel for Go sites (Windows Server 2012, stdlib only).
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Site struct {
	Name, Domains, HTTP, HTTPS, Exe, Pkg, Env, Mem, Current, Type, Block, Note string
	On, Maint, Auto                                                            bool
}
type Stat struct {
	Hits, Starts int64
	Since        time.Time
}

var stats = map[string]*Stat{}

func stat(n string) *Stat {
	if stats[n] == nil {
		stats[n] = &Stat{}
	}
	return stats[n]
}

type Config struct {
	Password, Listen, HTTP, HTTPS, Go string
	Sites                             []*Site
}
type proc struct {
	cancel context.CancelFunc
	done   chan struct{}
}

var (
	mu, ops sync.Mutex // mu: config and process map; ops: one change at a time
	cfg     = Config{Listen: "127.0.0.1:8787", HTTP: ":80", HTTPS: ":443", Go: "go"}
	procs   = map[string]*proc{}
	root    string
	nameRe  = regexp.MustCompile(`^[a-z0-9-]{1,30}$`)
)

func dir(p ...string) string { return filepath.Join(append([]string{root}, p...)...) }

func save() {
	b, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(dir("panel.tmp"), b, 0600); err == nil {
		os.Rename(dir("panel.tmp"), dir("panel.json"))
	}
}

func find(name string) *Site {
	for _, s := range cfg.Sites {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// locate returns the shallowest file with the given base name.
func locate(base, name string) (best string) {
	filepath.Walk(base, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && strings.EqualFold(i.Name(), name) && (best == "" || len(p) < len(best)) {
			best = p
		}
		return nil
	})
	return
}

func start(s Site) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &proc{cancel, make(chan struct{})}
	procs[s.Name] = p
	go func() {
		defer close(p.done)
		wait := 2 * time.Second
		for ctx.Err() == nil {
			began := time.Now()
			if err := run(ctx, s); ctx.Err() == nil {
				log.Printf("%s exited: %v (restart in %s)", s.Name, err, wait)
			}
			if time.Since(began) > time.Minute {
				wait = 2 * time.Second
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
			if wait < time.Minute {
				wait *= 2
			}
		}
	}()
}

func run(ctx context.Context, s Site) error {
	base := dir("sites", s.Name)
	exe := locate(filepath.Join(base, "releases", s.Current), s.Exe)
	if s.Current == "" || exe == "" {
		return errors.New("exe not found: " + s.Exe)
	}
	lp := filepath.Join(base, "site.log")
	if i, err := os.Stat(lp); err == nil && i.Size() > 5<<20 {
		os.Remove(lp + ".old")
		os.Rename(lp, lp+".old")
	}
	f, err := os.OpenFile(lp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	c := exec.Command(exe)
	c.Dir, c.Stdout, c.Stderr = filepath.Dir(exe), f, f
	data := filepath.Join(base, "data") // survives version changes
	c.Env = append(os.Environ(), "DATA_DIR="+data, "ZV_DATA_DIR="+data, "ZV_NO_BROWSER=1")
	if s.Mem != "" {
		c.Env = append(c.Env, "GOMEMLIMIT="+s.Mem+"MiB")
	}
	c.Env = append(c.Env, autoEnv(s)...) // the user's own lines come after and win
	for _, l := range strings.Split(s.Env, "\n") {
		if l = strings.TrimSpace(l); strings.Contains(l, "=") {
			c.Env = append(c.Env, l)
		}
	}
	if err := c.Start(); err != nil {
		return err
	}
	setAlive(s.Name, true)
	defer setAlive(s.Name, false)
	mu.Lock()
	pids[s.Name] = c.Process.Pid
	mu.Unlock()
	exit := make(chan error, 1)
	go func() { exit <- c.Wait() }()
	select {
	case err := <-exit:
		return err
	case <-ctx.Done():
		if runtime.GOOS == "windows" {
			exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run()
		} else {
			c.Process.Kill()
		}
		return <-exit
	}
}

func stop(name string) {
	mu.Lock()
	p := procs[name]
	delete(procs, name)
	mu.Unlock()
	if p != nil {
		p.cancel()
		<-p.done
	}
}

func unzip(src io.ReaderAt, size int64, dst string) error {
	z, err := zip.NewReader(src, size)
	if err != nil {
		return err
	}
	for _, f := range z.File {
		p := filepath.Join(dst, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(p, dst+string(os.PathSeparator)) {
			return errors.New("unsafe path in zip")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0755)
		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(p)
		if err == nil {
			_, err = io.Copy(out, in)
			out.Close()
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// deploy unpacks a new release and builds it if the exe is not in the zip.
func deploy(s Site, src io.ReaderAt, size int64, gobin string) (string, error) {
	ver := time.Now().Format("20060102-150405")
	rel := dir("sites", s.Name, "releases", ver)
	err := unzip(src, size, rel)
	if err == nil && locate(rel, s.Exe) == "" {
		mod := locate(rel, "go.mod")
		if mod == "" {
			err = errors.New("zip has neither " + s.Exe + " nor go.mod")
		} else {
			pkg := s.Pkg
			if pkg == "" {
				pkg = "."
			}
			c := exec.Command(gobin, "build", "-p", "1", "-trimpath", "-ldflags=-s -w", "-o", s.Exe, pkg)
			c.Dir = filepath.Dir(mod)
			if out, e := c.CombinedOutput(); e != nil {
				err = fmt.Errorf("build failed: %v\n%s", e, out)
			}
		}
	}
	if err != nil {
		os.RemoveAll(rel)
		return "", err
	}
	return ver, nil
}

func versions(name string) (v []string) {
	list, _ := os.ReadDir(dir("sites", name, "releases"))
	for _, e := range list {
		v = append(v, e.Name())
	}
	sort.Sort(sort.Reverse(sort.StringSlice(v)))
	return
}

func action(r *http.Request) error {
	ops.Lock()
	defer ops.Unlock()
	name, act := r.FormValue("name"), r.FormValue("act")
	if !nameRe.MatchString(name) {
		return errors.New("نام فقط حروف کوچک انگلیسی، عدد و خط تیره")
	}
	if name == "api" || name == "log" {
		return errors.New("this name is reserved")
	}
	mu.Lock()
	var s Site
	if p := find(name); p != nil {
		s = *p
	} else if act != "save" {
		mu.Unlock()
		return errors.New("سایت پیدا نشد")
	}
	gobin := cfg.Go
	mu.Unlock()
	switch act {
	case "save":
		f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		s.Name, s.Domains, s.HTTP, s.HTTPS = name, f("domains"), f("http"), f("https")
		s.Exe, s.Pkg, s.Env, s.Mem = filepath.Base(f("exe")), f("pkg"), f("env"), f("mem")
		s.Type, s.Block, s.Note = f("type"), f("block"), f("note")
		s.Auto = f("auto") == "1"
		if err := prepare(&s); err != nil {
			return err
		}
		if !strings.HasSuffix(s.Exe, ".exe") {
			s.Exe = "app.exe"
		}
		os.MkdirAll(dir("sites", name, "data"), 0755)
	case "upload":
		file, h, err := r.FormFile("zip")
		if err != nil {
			return err
		}
		defer file.Close()
		if s.Current, err = deploy(s, file, h.Size, gobin); err != nil {
			return err
		}
	case "activate":
		v := r.FormValue("ver")
		if v != filepath.Base(v) || locate(dir("sites", name, "releases", v), s.Exe) == "" {
			return errors.New("نسخه نامعتبر است")
		}
		s.Current = v
	case "start":
		s.On = true
	case "maint":
		mu.Lock()
		defer mu.Unlock()
		p := find(name)
		p.Maint = !p.Maint
		save()
		return nil
	case "rmbackup":
		return os.Remove(dir("sites", name, "backups", filepath.Base(r.FormValue("ver"))))
	case "rmver":
		v := filepath.Base(r.FormValue("ver"))
		if v == s.Current || v == "." || v == ".." {
			return errors.New("this version is in use")
		}
		return os.RemoveAll(dir("sites", name, "releases", v))
	case "stop":
		s.On = false
	case "delete":
		stop(name)
		mu.Lock()
		defer mu.Unlock()
		for i, p := range cfg.Sites {
			if p.Name == name {
				cfg.Sites = append(cfg.Sites[:i], cfg.Sites[i+1:]...)
				break
			}
		}
		save()
		return nil
	case "check":
		return check(s)
	case "backup", "restore":
		stop(name)
		var err error
		if act == "backup" {
			err = zipDir(dir("sites", name, "data"), dir("sites", name, "backups", time.Now().Format("20060102-150405")+".zip"))
		} else {
			err = restore(name, r.FormValue("ver"))
		}
		if err != nil {
			if s.On && s.Current != "" {
				mu.Lock()
				start(s)
				mu.Unlock()
			}
			return err
		}
	default:
		return errors.New("دستور ناشناخته")
	}
	log.Printf("%s: %s", name, act)
	stop(name)
	mu.Lock()
	defer mu.Unlock()
	if p := find(name); p != nil {
		*p = s
	} else {
		cfg.Sites = append(cfg.Sites, &s)
	}
	save()
	if s.On && s.Current != "" {
		start(s)
	}
	if v := versions(name); len(v) > 8 {
		for _, old := range v[8:] {
			if old != s.Current {
				os.RemoveAll(dir("sites", name, "releases", old))
			}
		}
	}
	return nil
}

// route finds the running site's local port for a host name; ip is checked against the block list.
func route(host, ip string, secure bool) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if h, _, err := net.SplitHostPort(ip); err == nil {
		ip = h
	}
	host = strings.ToLower(host)
	mu.Lock()
	defer mu.Unlock()
	for _, exact := range []bool{true, false} {
		for _, s := range cfg.Sites {
			for _, d := range domains(s.Domains) {
				if s.On && (exact && d == host || !exact && strings.HasPrefix(d, "*.") && strings.HasSuffix(host, d[1:])) {
					if s.Maint || has(domains(s.Block), ip) {
						return "-"
					}
					stat(s.Name).Hits++
					if secure {
						return s.HTTPS
					}
					return s.HTTP
				}
			}
		}
	}
	return ""
}

type peek struct {
	net.Conn
	r io.Reader
}

func (p peek) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p peek) Write(b []byte) (int, error) { return 0, io.ErrClosedPipe }

// passthrough reads the TLS server name and pipes the raw connection to the site.
func passthrough(c net.Conn) {
	defer c.Close()
	atomic.AddInt64(&conns, 1)
	defer atomic.AddInt64(&conns, -1)
	var buf bytes.Buffer
	var host string
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	tls.Server(peek{c, io.TeeReader(c, &buf)}, &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		host = h.ServerName
		return nil, errors.New("peeked")
	}}).Handshake()
	c.SetReadDeadline(time.Time{})
	port := route(host, c.RemoteAddr().String(), true)
	if port == "" || port == "-" {
		return
	}
	b, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 5*time.Second)
	if err != nil {
		return
	}
	defer b.Close()
	done := make(chan struct{}, 2)
	go func() { io.Copy(b, io.MultiReader(&buf, c)); done <- struct{}{} }()
	go func() { io.Copy(c, b); done <- struct{}{} }()
	<-done
}

func main() {
	exe, _ := os.Executable()
	root = filepath.Dir(exe)
	if lf, err := os.OpenFile(dir("panel.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
		log.SetOutput(io.MultiWriter(lf, os.Stderr, events))
	}
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(96 << 20)
	if b, err := os.ReadFile(dir("panel.json")); err == nil {
		if err := json.Unmarshal(b, &cfg); err != nil {
			log.Fatal("panel.json: ", err)
		}
	}
	if cfg.Password == "" {
		b := make([]byte, 9)
		if _, err := rand.Read(b); err != nil {
			log.Fatal(err)
		}
		cfg.Password = hex.EncodeToString(b)
		save()
	}
	// Bind the panel first so a second copy exits before starting any site.
	al, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatal(err)
	}
	for _, s := range cfg.Sites {
		if s.On && s.Current != "" {
			start(*s)
		}
	}
	go watch()
	go sample()
	transport := &http.Transport{MaxIdleConns: 200, MaxIdleConnsPerHost: 64, IdleConnTimeout: 30 * time.Second, DisableCompression: true}
	proxy := &httputil.ReverseProxy{Transport: transport, FlushInterval: -1, Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + route(p.In.Host, p.In.RemoteAddr, false)})
		p.Out.Host = p.In.Host
		p.SetXForwarded()
	}}
	go func() {
		srv := &http.Server{Addr: cfg.HTTP, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if port := route(r.Host, r.RemoteAddr, false); port == "-" {
				http.Error(w, "Site is temporarily unavailable", 503)
			} else if port != "" {
				atomic.AddInt64(&conns, 1)
				defer atomic.AddInt64(&conns, -1)
				proxy.ServeHTTP(w, r)
			} else if route(r.Host, r.RemoteAddr, true) != "" {
				http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), 302)
			} else if local(r) {
				admin(w, r)
			} else {
				http.NotFound(w, r)
			}
		})}
		log.Println("http:", srv.ListenAndServe())
	}()
	go func() {
		l, err := net.Listen("tcp", cfg.HTTPS)
		if err != nil {
			log.Println("https:", err)
			return
		}
		for {
			c, err := l.Accept()
			if err != nil {
				time.Sleep(time.Second)
				continue
			}
			go passthrough(c)
		}
	}()
	log.Println("panel on http://" + cfg.Listen)
	log.Fatal((&http.Server{Handler: http.HandlerFunc(admin), ReadHeaderTimeout: 10 * time.Second}).Serve(al))
}
