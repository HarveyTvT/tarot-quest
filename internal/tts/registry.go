package tts

import "fmt"

// ProviderConfig is the resolved (env-substituted) shape that
// BuildRegistry consumes. The internal/config package converts its
// YAML form into this before calling BuildRegistry. BaseURL is only
// used by HTTP providers (e.g. elevenlabs); edge_tts ignores it.
type ProviderConfig struct {
	Name    string
	Kind    string
	BaseURL string // optional; defaults applied per kind
	APIKey  string // optional; some providers (edge_tts) need none
}

// Registry holds named Synthesizer instances.
type Registry struct {
	providers map[string]Synthesizer
}

func NewRegistry() *Registry {
	return &Registry{providers: make(map[string]Synthesizer)}
}

func (r *Registry) Register(s Synthesizer) {
	r.providers[s.Name()] = s
}

func (r *Registry) Get(name string) (Synthesizer, error) {
	s, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotFound, name)
	}
	return s, nil
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for n := range r.providers {
		names = append(names, n)
	}
	return names
}

// Default base URLs by kind. Used when ProviderConfig.BaseURL is empty.
const (
	defaultElevenLabsBaseURL = "https://api.elevenlabs.io"
)

// BuildRegistry constructs a Registry from a slice of provider
// configs. New kinds are added by extending the switch.
func BuildRegistry(cfgs []ProviderConfig) (*Registry, error) {
	r := NewRegistry()
	seen := make(map[string]struct{}, len(cfgs))

	for _, c := range cfgs {
		if _, dup := seen[c.Name]; dup {
			return nil, fmt.Errorf("duplicate tts provider name: %s", c.Name)
		}
		seen[c.Name] = struct{}{}

		switch c.Kind {
		case "elevenlabs":
			base := c.BaseURL
			if base == "" {
				base = defaultElevenLabsBaseURL
			}
			r.Register(NewElevenLabs(c.Name, base, c.APIKey))
		case "edge_tts":
			r.Register(NewEdgeTTS(c.Name, c.BaseURL))
		default:
			return nil, fmt.Errorf("unknown tts provider kind: %s", c.Kind)
		}
	}

	return r, nil
}
