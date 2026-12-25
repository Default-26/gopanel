package main

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

var pids = map[string]int{} // guarded by mu

type ring struct {
	sync.Mutex
	lines []string
}

func (r *ring) Write(b []byte) (int, error) {
	r.Lock()
	defer r.Unlock()
	r.lines = append(r.lines, strings.TrimSpace(string(b)))
	if len(r.lines) > 40 {
		r.lines = r.lines[len(r.lines)-40:]
	}
	return len(b), nil
}

func (r *ring) list() []string {
	r.Lock()
	defer r.Unlock()
	return append([]string(nil), r.lines...)
}

var events = &ring{}

func do(name, act, ver string) error {
	return action(&http.Request{Form: url.Values{"name": {name}, "act": {act}, "ver": {ver}}})
}

// watch restarts sites that stop answering and makes the daily backups.
func watch() {
	fails := map[string]int{}
	for range time.Tick(30 * time.Second) {
		var check, backup []Site
		today := time.Now().Format("20060102")
		mu.Lock()
		for _, s := range cfg.Sites {
			if !s.On || s.Current == "" {
				continue
			}
			if alive[s.Name] && time.Since(stat(s.Name).Since) > 2*time.Minute {
				check = append(check, *s)
			}
			old := files(dir("sites", s.Name, "backups"))
			sort.Sort(sort.Reverse(sort.StringSlice(old)))
			if s.Auto && time.Now().Hour() == 3 && (len(old) == 0 || !strings.HasPrefix(old[0], today)) {
				backup = append(backup, *s)
			}
		}
		mu.Unlock()
		for _, s := range check {
			port := s.HTTPS
			if port == "" {
				port = s.HTTP
			}
			c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 5*time.Second)
			if err == nil {
				c.Close()
				fails[s.Name] = 0
			} else if fails[s.Name]++; fails[s.Name] >= 3 {
				log.Printf("%s is not answering on port %s, restarting", s.Name, port)
				fails[s.Name] = 0
				do(s.Name, "start", "")
			}
		}
		for _, s := range backup {
			if err := do(s.Name, "backup", ""); err != nil {
				log.Printf("%s: daily backup failed: %v", s.Name, err)
				continue
			}
			old := files(dir("sites", s.Name, "backups"))
			sort.Sort(sort.Reverse(sort.StringSlice(old)))
			for i := 7; i < len(old); i++ {
				os.Remove(dir("sites", s.Name, "backups", old[i]))
			}
		}
	}
}
