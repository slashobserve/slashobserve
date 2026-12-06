package workspace

import "regexp"

const maxSlugBytes = 63

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func ValidSlug(slug string) bool {
	return len(slug) <= maxSlugBytes && slugPattern.MatchString(slug)
}
