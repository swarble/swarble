//go:build !darwin && !linux

package cli

func newService() (service, error) { return nil, errNoService }

// updaterFolder is "": there is no swarble-update service here.
func updaterFolder(string) string { return "" }
