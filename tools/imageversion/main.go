package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
)

func main() {
	imageVersion, err := currentImageVersion()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "image version: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(imageVersion)
}

func currentImageVersion() (string, error) {
	tags, err := gitOutput("tag", "--list")
	if err != nil {
		return "", err
	}

	tagsAtHead, err := gitOutput("tag", "--points-at", "HEAD")
	if err != nil {
		return "", err
	}

	return resolveVersion(version.Version, strings.Fields(tags), strings.Fields(tagsAtHead))
}

func gitOutput(args ...string) (string, error) {
	output, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(output)), nil
}
