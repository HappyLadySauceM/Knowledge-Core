package main

import (
	"fmt"
	"regexp"
	"strconv"
)

var sourceVersionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func resolveVersion(sourceVersion string, tags, tagsAtHead []string) (string, error) {
	if !sourceVersionPattern.MatchString(sourceVersion) {
		return "", fmt.Errorf("source version %q must use vMAJOR.MINOR.PATCH SemVer", sourceVersion)
	}

	if contains(tagsAtHead, sourceVersion) {
		return sourceVersion, nil
	}

	rcPattern := regexp.MustCompile(`^` + regexp.QuoteMeta(sourceVersion) + `-rc\.([1-9][0-9]*)$`)
	var maxAtHead uint64
	for _, tag := range tagsAtHead {
		sequence, matched, err := parseRCSequence(tag, rcPattern)
		if err != nil {
			return "", err
		}
		if matched && sequence > maxAtHead {
			maxAtHead = sequence
		}
	}
	if maxAtHead > 0 {
		return fmt.Sprintf("%s-rc.%d", sourceVersion, maxAtHead), nil
	}

	var maxExisting uint64
	for _, tag := range tags {
		sequence, matched, err := parseRCSequence(tag, rcPattern)
		if err != nil {
			return "", err
		}
		if matched && sequence > maxExisting {
			maxExisting = sequence
		}
	}
	if maxExisting == ^uint64(0) {
		return "", fmt.Errorf("RC sequence for %s has reached its maximum value", sourceVersion)
	}

	return fmt.Sprintf("%s-rc.%d", sourceVersion, maxExisting+1), nil
}

func parseRCSequence(tag string, pattern *regexp.Regexp) (uint64, bool, error) {
	matches := pattern.FindStringSubmatch(tag)
	if matches == nil {
		return 0, false, nil
	}
	sequence, err := strconv.ParseUint(matches[1], 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("invalid RC sequence in Git tag %q: %w", tag, err)
	}
	return sequence, true, nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
