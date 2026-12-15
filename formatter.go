package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"tygo/internal/project"
	"tygo/internal/syntax"
)

func formatSources(files []project.File, check bool) {
	var changed []project.File
	for _, file := range files {
		next := syntax.Format(file.Path, file.Text)
		if next != file.Text {
			changed = append(changed, project.File{Path: file.Path, Text: next})
		}
	}
	if check && len(changed) > 0 {
		var paths []string
		for _, file := range changed {
			paths = append(paths, file.Path)
		}
		panic(fmt.Sprintf("unformatted files: %s", strings.Join(paths, ", ")))
	}
	for _, file := range changed {
		file.Path = must(filepath.EvalSymlinks(file.Path))
		mode := must(os.Stat(file.Path)).Mode().Perm()
		if err := atomicWrite(file.Path, []byte(file.Text), mode); err != nil {
			panic(err)
		}
	}
}
func format(src string) string { return syntax.Format("<source>", src) }
