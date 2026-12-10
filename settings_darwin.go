package main

import "os/exec"

func revealDirectory(path string) error {
	return exec.Command("/usr/bin/open", "--", path).Run()
}
