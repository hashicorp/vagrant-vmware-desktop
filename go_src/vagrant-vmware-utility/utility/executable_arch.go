// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package utility

import (
	"debug/pe"
)

// IsWindows32BitExecutable reports if the Windows (PE) executable
// at the given path is a 32-bit x86 binary.
func IsWindows32BitExecutable(path string) (bool, error) {
	f, err := pe.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	return f.Machine == pe.IMAGE_FILE_MACHINE_I386, nil
}
