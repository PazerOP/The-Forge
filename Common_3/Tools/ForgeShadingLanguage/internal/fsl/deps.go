// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package fsl

import (
	"os"
	"path/filepath"
	"strings"
)

// NeedsRegen checks if any shader outputs are out of date and need regeneration.
func NeedsRegen(fslInput string, destDir string, depFilepath string,
	platforms []Platform, regen map[string]bool, dependencies map[string][]string,
	internalTS int64,
) bool {

	if _, err := os.Stat(depFilepath); os.IsNotExist(err) {
		regen["deps"] = true
		return true
	}

	srcInfo, err := os.Stat(fslInput)
	if err != nil {
		regen["deps"] = true
		return true
	}
	srcTS := srcInfo.ModTime().Unix()
	if internalTS > srcTS {
		srcTS = internalTS
	}

	depInfo, err := os.Stat(depFilepath)
	if err != nil || depInfo.ModTime().Unix() < srcTS {
		regen["deps"] = true
		return true
	}

	data, err := os.ReadFile(depFilepath)
	if err != nil {
		regen["deps"] = true
		return true
	}

	blocks := strings.Split(string(data), "\n\n")
	if len(blocks) > 1 {
		blocks = blocks[1:] // skip header
	}

	for _, block := range blocks {
		files := strings.Split(strings.TrimSpace(block), "\n")
		if len(files) == 0 {
			continue
		}

		genFilename := files[0]
		files = files[1:]
		dependencies[genFilename] = append([]string{genFilename}, files...)
		dependencies[genFilename] = append(dependencies[genFilename], "")

		depFiles := make([]string, 0, len(files))
		for _, f := range files {
			depFiles = append(depFiles, strings.Trim(f, "\""))
		}

		for _, platform := range platforms {
			platFilename := genFilename
			if platform == PlatformMacOS || platform == PlatformIOS {
				platFilename += ".metal"
			}

			genPath := filepath.Join(destDir, platform.String(), platFilename)
			genPath = Fixpath(genPath)

			if _, err := os.Stat(genPath); os.IsNotExist(err) {
				regen[platFilename] = true
				continue
			}

			genInfo, _ := os.Stat(genPath)
			dstTS := genInfo.ModTime().Unix()
			if dstTS < srcTS {
				regen[platFilename] = true
				continue
			}

			var allTS []int64
			for _, f := range depFiles {
				f = strings.TrimSpace(f)
				if info, err := os.Stat(f); err == nil {
					allTS = append(allTS, info.ModTime().Unix())
				}
			}
			if len(allTS) == 0 {
				regen[platFilename] = true
				continue
			}

			depsTS := allTS[0]
			for _, t := range allTS[1:] {
				if t > depsTS {
					depsTS = t
				}
			}
			if dstTS < depsTS {
				regen[platFilename] = true
			}
		}
	}

	return len(regen) > 0
}
