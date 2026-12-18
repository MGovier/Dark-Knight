// Package geo matches IP addresses against ranges loaded from CIDR list files
// (one prefix per line, e.g. Cloudflare's published proxy ranges).
package geo

import (
	"bufio"
	"fmt"
	"net/netip"
	"os"
	"strings"
)

type Allowlist struct {
	prefixes []netip.Prefix
}

// LoadFiles reads CIDR prefixes from the given files. Blank lines and lines
// starting with '#' are ignored.
func LoadFiles(paths ...string) (*Allowlist, error) {
	a := &Allowlist{}
	for _, p := range paths {
		if err := a.loadFile(p); err != nil {
			return nil, err
		}
	}
	if len(a.prefixes) == 0 {
		return nil, fmt.Errorf("geo: no prefixes loaded from %v", paths)
	}
	return a, nil
}

func (a *Allowlist) loadFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		pfx, err := netip.ParsePrefix(s)
		if err != nil {
			return fmt.Errorf("geo: %s:%d: %w", path, line, err)
		}
		a.prefixes = append(a.prefixes, pfx.Masked())
	}
	return sc.Err()
}

// Len returns the number of loaded prefixes.
func (a *Allowlist) Len() int { return len(a.prefixes) }

// Contains reports whether ip falls inside a loaded prefix.
func (a *Allowlist) Contains(ip string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return false
	}
	return a.contains(addr.Unmap())
}

func (a *Allowlist) contains(addr netip.Addr) bool {
	for _, p := range a.prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
