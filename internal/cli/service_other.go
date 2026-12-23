//go:build !darwin && !linux

package cli

func newService() (service, error) { return nil, errNoService }
