// Package policyfile reads a preset's policy from its file, and the releases it
// pins from theirs.
package policyfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
	"github.com/ianflanagan1/tomlconfig"
)

// Files reads policy files.
type Files struct{}

// NewFiles returns a Files.
func NewFiles() *Files {
	return &Files{}
}

// policyFile is everything a policy's file sets, read at once, so that
// tomlconfig can refuse a key that nothing reads.
type policyFile struct {
	pins    []policy.Pin
	sources policy.Sources
	steps   [][]policy.Check
}

// ReadPins reads the pins of the policy in file.
func (f *Files) ReadPins(file string) ([]policy.Pin, error) {
	content, err := read(file)
	if err != nil {
		return nil, err
	}
	return content.pins, nil
}

// ReadSources reads which files the policy in file says are source files.
func (f *Files) ReadSources(file string) (policy.Sources, error) {
	content, err := read(file)
	if err != nil {
		return policy.Sources{}, err
	}
	return content.sources, nil
}

// ReadSteps reads the steps of the policy in file, each as its checks.
func (f *Files) ReadSteps(file string) ([][]policy.Check, error) {
	content, err := read(file)
	if err != nil {
		return nil, err
	}
	return content.steps, nil
}

// ReadPinned reads the text of the file that pins pin, for the policy in file.
func (f *Files) ReadPinned(file string, pin policy.Pin) (string, error) {
	content, err := os.ReadFile(filepath.Join(filepath.Dir(file), pin.File))
	if err != nil {
		return "", fmt.Errorf("reading the file that pins %s: %w", pin.Name, err)
	}
	return string(content), nil
}

func read(file string) (policyFile, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return policyFile{}, fmt.Errorf("reading the policy: %w", err)
	}
	content, err := tomlconfig.Parse(string(text), readData)
	if err != nil {
		return policyFile{}, fmt.Errorf("%s: %w", file, err)
	}
	return content, nil
}

func readData(data tomlconfig.Data) (policyFile, error) {
	if err := policy.CheckVersion(data); err != nil {
		return policyFile{}, err
	}
	pins, pinsErr := policy.ParsePins(data)
	if pinsErr != nil {
		return policyFile{}, pinsErr
	}
	sources, sourcesErr := policy.ParseSources(data)
	steps, stepsErr := policy.ParseSteps(data)
	if sourcesErr != nil || stepsErr != nil {
		return policyFile{}, errors.Join(sourcesErr, stepsErr)
	}
	return policyFile{pins: pins, sources: sources, steps: steps}, nil
}
