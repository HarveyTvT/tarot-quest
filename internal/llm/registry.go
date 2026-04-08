package llm

import (
	"fmt"
)

// ProviderConfig is the resolved (env-substituted) shape that
// BuildRegistry consumes. The internal/config package converts its
// YAML representation into this form before calling BuildRegistry.
type ProviderConfig struct {
	Name    string
	Kind    string
	BaseURL string
	APIKey  string
}

// Registry holds named Provider instances.
type Registry struct {
	providers map[string]Provider
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{providers: make(map[string]Provider)}
}

// Register adds a Provider under its Name(). Calling Register twice
// with the same name overwrites; BuildRegistry rejects duplicates
// at config-load time.
func (r *Registry) Register(p Provider) {
	r.providers[p.Name()] = p
}

// Get returns the provider with the given name or ErrProviderNotFound.
func (r *Registry) Get(name string) (Provider, error) {
	p, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotFound, name)
	}
	return p, nil
}

// Names returns all registered provider names. Useful for admin UIs
// that need to populate a dropdown.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for n := range r.providers {
		names = append(names, n)
	}
	return names
}

// BuildRegistry constructs a Registry from a slice of provider
// configs. It validates that names are unique and that each Kind is
// known. New kinds are added by extending the switch in this function.
func BuildRegistry(cfgs []ProviderConfig) (*Registry, error) {
	r := NewRegistry()
	seen := make(map[string]struct{}, len(cfgs))

	for _, c := range cfgs {
		if _, dup := seen[c.Name]; dup {
			return nil, fmt.Errorf("duplicate llm provider name: %s", c.Name)
		}
		seen[c.Name] = struct{}{}

		switch c.Kind {
		case "openai_compatible":
			r.Register(NewOpenAICompat(c.Name, c.BaseURL, c.APIKey))
		default:
			return nil, fmt.Errorf("unknown llm provider kind: %s", c.Kind)
		}
	}

	return r, nil
}
