package container

import "gaze/internal/agenthome"

// provideAgentHome resolves and creates the .gaze artifact home.
func provideAgentHome() (*agenthome.Home, error) {
	return agenthome.New(agenthome.ResolveRoot())
}
