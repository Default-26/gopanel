package main

import (
	"archive/zip"
	"crypto/tls"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed web
var web embed.FS

var conns int64
var alive = map[string]bool{}

func setAlive(n string, v bool) {
	mu.Lock()
	defer mu.Unlock()
	alive[n] = v
	if v {
		stat(n).Starts++
		stat(n).Since = time.Now()
	}
}

func domains(s string) []string {
	return strings.Fields(strings.ReplaceAll(strings.ToLower(s), ",", " "))
}

func has(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// local is true for http://127.0.0.1/... opened on the server itself.
func local(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(h)
	return err == nil && ip != nil && ip.IsLoopback() && (r.Host == "127.0.0.1" || r.Host == "localhost")
}

// prepare rejects a domain used by another site and assigns free local ports.
func prepare(s *Site) error {
	mu.Lock()
	defer mu.Unlock()
	used := map[string]bool{}
	for _, o := range cfg.Sites {
		if o.Name == s.Name {
			continue
		}
		used[o.HTTP], used[o.HTTPS] = true, true
		for _, d := range domains(s.Domains) {
			if has(domains(o.Domains), d) {
				return errors.New("domain " + d + " is already used by " + o.Name)
			}
		}
	}
	free := func(p string, n int) string {
		if p != "" && !used[p] {
			return p
		}
		for used[strconv.Itoa(n)] {
			n++
		}
		return strconv.Itoa(n)
	}
	s.HTTP = free(s.HTTP, 9081)
	if s.Type == "http" {
		s.HTTPS = ""
	} else {
		s.HTTPS = free(s.HTTPS, 9441)
	}
	return nil
}

// autoEnv tells each site its private port so that all sites can share one IP.
func autoEnv(s Site) []string {
	var d []string
	for _, x := range domains(s.Domains) {
		if !strings.HasPrefix(x, "*.") {
			d = append(d, x)
		}
	}
	e := []string{"PORT=" + s.HTTP, "HOST=127.0.0.1", "ZV_BIND=127.0.0.1", "ZV_HTTP_PORT=" + s.HTTP, "ZV_DOMAIN=" + strings.Join(d, ",")}
	if s.HTTPS == "" {
		return append(e, "TRUST_PROXY_HOPS=1", "ZV_TLS_REQUIRED=0", "ZV_PORT="+s.HTTP)
	}
	n, _ := strconv.Atoi(s.HTTPS)
	return append(e, "ZV_PORT="+s.HTTPS, "ZV_ADMIN_ADDR=127.0.0.1:"+strconv.Itoa(n+1000))
}

func files(d string) (v []string) {
	l, _ := os.ReadDir(d)
	for i := len(l) - 1; i >= 0; i-- {
		v = append(v, l[i].Name())
	}
	return
}

func zipDir(src, dst string) error {
	os.MkdirAll(filepath.Dir(dst), 0700)
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	err = filepath.Walk(src, func(p string, i os.FileInfo, e error) error {
		if e != nil || i.IsDir() {
			return e
		}
		rel, _ := filepath.Rel(src, p)
		w, e := z.Create(filepath.ToSlash(rel))
		if e != nil {
			return e
		}
		in, e := os.Open(p)
		if e != nil {
			return e
		}
		defer in.Close()
		_, e = io.Copy(w, in)
		return e
	})
	if e := z.Close(); err == nil {
		err = e
	}
	return err
}

func restore(name, file string) error {
	f, err := os.Open(dir("sites", name, "backups", filepath.Base(file)))
	if err != nil {
		return err
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil {
		return err
	}
	data := dir("sites", name, "data")
	tmp := data + ".new"
	os.RemoveAll(tmp)
	if err := unzip(f, i.Size(), tmp); err != nil {
		return err
	}
	os.MkdirAll(tmp, 0755)
	os.RemoveAll(data + ".old")
	if err := os.Rename(data, data+".old"); err != nil {
		return err
	}
	return os.Rename(tmp, data)
}

func check(s Site) error {
	var out []string
	for _, d := range strings.Fields(strings.ReplaceAll(s.Domains, ",", " ")) {
		ips, err := net.LookupHost(d)
		line := d + " → " + strings.Join(ips, " ")
		if err != nil {
			line = d + ": DNS not found"
		}
		if s.HTTPS != "" {
			c, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", "127.0.0.1:"+s.HTTPS, &tls.Config{ServerName: d})
			if err != nil {
				line += " | SSL problem"
			} else {
				line += " | SSL until " + c.ConnectionState().PeerCertificates[0].NotAfter.Format("2006-01-02")
				c.Close()
			}
		}
		out = append(out, line)
	}
	return errors.New(strings.Join(out, "; "))
}

// all runs start, stop or the low-memory preset on every site.
func all(act string) {
	ops.Lock()
	defer ops.Unlock()
	mu.Lock()
	var names []string
	for _, s := range cfg.Sites {
		names = append(names, s.Name)
	}
	mu.Unlock()
	total := atomic.LoadUint64(&nowTotal)
	for _, n := range names {
		stop(n)
		mu.Lock()
		s := find(n)
		switch act {
		case "startall":
			s.On = true
		case "stopall":
			s.On = false
		case "tune":
			m := int(total) / 2 / len(names)
			if m < 128 {
				m = 128
			}
			s.Mem = strconv.Itoa(m)
			if !strings.Contains(s.Env, "GOGC=") {
				s.Env = strings.TrimSpace(s.Env + "\nGOGC=60")
			}
		}
		if s.On && s.Current != "" {
			start(*s)
		}
		save()
		mu.Unlock()
	}
}

func admin(w http.ResponseWriter, r *http.Request) {
	if _, pw, _ := r.BasicAuth(); pw != cfg.Password {
		time.Sleep(time.Second)
		w.Header().Set("WWW-Authenticate", `Basic realm="GoPanel"`)
		http.Error(w, "password is in panel.json", 401)
		return
	}
	switch r.URL.Path {
	case "/api/state":
		cpu, total, used := atomic.LoadUint64(&nowCPU), atomic.LoadUint64(&nowTotal), atomic.LoadUint64(&nowUsed)
		type view struct {
			Site
			Running           bool
			Stat              Stat
			MB                uint64
			Versions, Backups []string
		}
		var list []view
		mu.Lock()
		for _, s := range cfg.Sites {
			list = append(list, view{*s, alive[s.Name], *stat(s.Name), procMB(pids[s.Name]), versions(s.Name), files(dir("sites", s.Name, "backups"))})
		}
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]interface{}{"sites": list, "cpu": cpu, "total": total, "ram": used, "conns": atomic.LoadInt64(&conns), "events": events.list()})
	case "/api":
		if u, err := url.Parse(r.Header.Get("Origin")); r.Method != "POST" || err != nil || u.Host != r.Host {
			http.Error(w, "bad origin", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 300<<20)
		var err error
		switch a := r.FormValue("act"); a {
		case "password":
			if p := r.FormValue("ver"); len(p) < 10 {
				err = errors.New("use at least 10 characters")
			} else {
				mu.Lock()
				cfg.Password = p
				save()
				mu.Unlock()
			}
		case "startall", "stopall", "tune":
			all(a)
		default:
			err = action(r)
		}
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
		debug.FreeOSMemory()
		if err != nil {
			http.Error(w, err.Error(), 400)
		}
	case "/api/history":
		history(w, r.URL.Query().Get("name"))
	case "/download":
		n, f := r.URL.Query().Get("name"), filepath.Base(r.URL.Query().Get("file"))
		if !nameRe.MatchString(n) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(n+"-"+f))
		http.ServeFile(w, r, dir("sites", n, "backups", f))
	case "/log":
		n := r.URL.Query().Get("name")
		f, err := os.Open(dir("sites", n, "site.log"))
		if !nameRe.MatchString(n) || err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		if i, err := f.Stat(); err == nil && i.Size() > 16<<10 {
			f.Seek(-16<<10, io.SeekEnd)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.Copy(w, f)
	default:
		sub, _ := fs.Sub(web, "web")
		mu.Lock()
		isSite := find(strings.TrimPrefix(r.URL.Path, "/")) != nil
		mu.Unlock()
		if isSite { // every site has its own panel at /name
			b, _ := fs.ReadFile(sub, "index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(b)
			return
		}
		http.FileServer(http.FS(sub)).ServeHTTP(w, r)
	}
}
