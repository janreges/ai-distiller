package processor

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/janreges/ai-distiller/internal/ir"
)

// A run on several paths (aid a.go src/ b.go) distils each path as a run on
// it alone would and prints the files in argument order. A file that an
// earlier path already selected is printed once, where it first appears.

// pathInput is one path argument of a run and the files it selects.
type pathInput struct {
	path  string     // absolute
	dir   string     // the path itself for a directory, else the file's directory
	tasks []FileTask // the files a run on path alone distils, without those an earlier path selected
}

// BaseDir returns the directory that relative output paths of a run on paths
// start from: the deepest directory that holds every path, where a file
// counts as its directory. For one path that is the directory itself or the
// file's directory.
func BaseDir(paths []string) (string, error) {
	base := ""
	for _, path := range paths {
		_, dir, _, err := inputDir(path)
		if err != nil {
			return "", err
		}
		if base == "" {
			base = dir
		} else {
			base = commonDir(base, dir)
		}
	}
	return base, nil
}

// inputDir returns the absolute form of a path argument, its directory (the
// path itself for a directory, else the file's directory) and its file info.
func inputDir(path string) (abs, dir string, info os.FileInfo, err error) {
	if abs, err = filepath.Abs(path); err != nil {
		return "", "", nil, fmt.Errorf("failed to resolve path: %w", err)
	}
	if info, err = os.Stat(abs); err != nil {
		return "", "", nil, fmt.Errorf("failed to stat path: %w", err)
	}
	if info.IsDir() {
		return abs, abs, info, nil
	}
	return abs, filepath.Dir(abs), info, nil
}

// listInputs lists the files of each path as a run on that path alone
// selects them: a directory through the walk, a file as itself, marked Named
// so that its failure fails the run as it does for a single file. A file
// whose real path (symlinks resolved) an earlier path already listed is left
// out; within one path, the walk's list is kept as it is.
func (p *Processor) listInputs(paths []string, opts ProcessOptions) ([]pathInput, error) {
	listed := map[string]bool{}
	inputs := make([]pathInput, 0, len(paths))
	for _, path := range paths {
		abs, dir, info, err := inputDir(path)
		if err != nil {
			return nil, err
		}
		in := pathInput{path: abs, dir: dir}
		var tasks []FileTask
		if info.IsDir() {
			if tasks, err = p.walkDirectory(abs, opts); err != nil {
				return nil, err
			}
		} else {
			tasks = []FileTask{{Path: abs, FileInfo: info, Named: true}}
		}
		var keys []string
		for _, task := range tasks {
			key := task.Path
			if real, err := filepath.EvalSymlinks(task.Path); err == nil {
				key = real
			}
			if listed[key] {
				continue
			}
			keys = append(keys, key)
			in.tasks = append(in.tasks, task)
		}
		for _, key := range keys {
			listed[key] = true
		}
		inputs = append(inputs, in)
	}
	return inputs, nil
}

// allTasks returns the files of every input in order, indexed for
// processTasks.
func allTasks(inputs []pathInput) []FileTask {
	var tasks []FileTask
	for _, in := range inputs {
		for _, task := range in.tasks {
			task.Index = len(tasks)
			tasks = append(tasks, task)
		}
	}
	return tasks
}

// ProcessPaths distils several paths as one run: each as ProcessPath
// distils it alone, the files in argument order, and a file an earlier path
// already selected (the same real path) only once. Output paths are relative
// to opts.BasePath, which the caller sets to BaseDir(paths). A file path that
// cannot be distilled fails the run, as a single file path does; a file of a
// directory that cannot be distilled is skipped with a warning. With
// opts.SymbolResolution it returns ProcessWithDependencies' directory. One
// path is ProcessPath.
func (p *Processor) ProcessPaths(paths []string, opts ProcessOptions) (ir.DistilledNode, error) {
	if len(paths) == 1 {
		return p.ProcessPath(paths[0], opts)
	}
	if opts.SymbolResolution {
		result, _, err := p.ProcessWithDependencies(paths, opts)
		if err != nil {
			return nil, err
		}
		return result, nil
	}
	inputs, err := p.listInputs(paths, opts)
	if err != nil {
		return nil, err
	}
	base, err := BaseDir(paths)
	if err != nil {
		return nil, err
	}
	return p.processTasks(base, allTasks(inputs), opts)
}
