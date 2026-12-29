package main

import (
	"encoding/json"
	"regexp"
	"time"
)

// The single provisioning worker owns this small index. Incus owns the
// unmodified image bytes. Never publish, snapshot or cache an initialized VM.
type imagePin struct {
	fingerprint string
	until       time.Time
}

type imageMetadata struct {
	Type, Architecture, Fingerprint string
	Aliases                         []struct{ Name string }
	ExpiresAt                       time.Time `json:"expires_at"`
}

var imageDigest = regexp.MustCompile("^[0-9a-f]{64}$")

func (im imageMetadata) usable(now time.Time) bool {
	return im.Type == "virtual-machine" && im.Architecture == "x86_64" && imageDigest.MatchString(im.Fingerprint) &&
		(im.ExpiresAt.IsZero() || im.ExpiresAt.Unix() == 0 || im.ExpiresAt.After(now))
}

// Check the actual local inventory every time. A removed or refreshed cache
// entry must not cause selection by a mutable local alias.
func (a *agent) imageRef(image string) string {
	alias := images[image]
	ensure(alias != "", "Unsupported image")
	now := time.Now()
	var catalog []imageMetadata
	if pin, ok := a.pins[alias]; ok {
		delete(a.pins, alias)
		if now.Before(pin.until) {
			out, err := a.run("", "image", "list", pin.fingerprint, "--format=json")
			if err == nil && json.Unmarshal([]byte(out), &catalog) == nil {
				for _, im := range catalog {
					if im.Fingerprint == pin.fingerprint && im.usable(now) {
						a.pins[alias] = pin
						return im.Fingerprint
					}
				}
			}
		}
	}
	catalog = nil
	must(json.Unmarshal([]byte(a.inc("image", "list", "images:", alias, "--format=json")), &catalog))
	for _, im := range catalog {
		if !im.usable(now) {
			continue
		}
		for _, x := range im.Aliases {
			if x.Name == alias {
				if a.pins == nil {
					a.pins = make(map[string]imagePin)
				}
				a.pins[alias] = imagePin{im.Fingerprint, now.Add(6 * time.Hour)}
				return "images:" + im.Fingerprint
			}
		}
	}
	panic(refusal("No compatible VM image"))
}
