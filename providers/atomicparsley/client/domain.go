package client

import (
	"fmt"
	"os"
	"strings"
)

const appleDomain = "com.apple.iTunes"

// AtomicParsley keeps only the last data child for the iTunes domain.
// Write repeated values under an unused domain of equal length, then restore
// the domain bytes in the staged movie before verifying every tag.
func (p *edit) tagDomain(domain string, tags []string) string {
	if domain != appleDomain {
		return domain
	}
	names := map[string]bool{}
	for _, tag := range tags {
		name, _, _ := strings.Cut(tag, "=")
		if names[name] {
			for i := 0; ; i++ {
				d := fmt.Sprintf("org.ncly.%07x", i)
				if !hasDomain(p.want, d) {
					p.temporaryDomain = d
					return d
				}
			}
		}
		names[name] = true
	}
	return domain
}

func hasDomain(tags map[string][]string, d string) bool {
	for key := range tags {
		if strings.HasPrefix(key, ilst+"----:"+d+":") {
			return true
		}
	}
	return false
}

func (p *edit) restoreDomain(path string, m movie) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for _, pos := range m.domains[p.temporaryDomain] {
		if _, err = f.WriteAt([]byte(appleDomain), pos); err != nil {
			return err
		}
	}
	return nil
}
