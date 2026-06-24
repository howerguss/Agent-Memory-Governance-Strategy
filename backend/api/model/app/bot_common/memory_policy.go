package bot_common

// MemoryPolicyType values
const (
	MemoryPolicyTypeShort      = "short"
	MemoryPolicyTypeSummarize  = "summarize"
	MemoryPolicyTypeHybrid     = "hybrid"
	MemoryPolicyTypeImportance = "importance"
)

// MemoryPolicy describes configurable memory strategies for agents.
// All new fields are optional to preserve backward compatibility.
type MemoryPolicy struct {
	// Type: "short" | "summarize" | "hybrid" | "importance"
	Type string `json:"type,omitempty" yaml:"type,omitempty"`

	// MaxContextTokens: maximum tokens allowed for the assembled context (optional)
	MaxContextTokens *int `json:"max_context_tokens,omitempty" yaml:"max_context_tokens,omitempty"`

	// CompressionThreshold: ratio [0.0-1.0] of token usage that triggers compression (optional)
	CompressionThreshold *float32 `json:"compression_threshold,omitempty" yaml:"compression_threshold,omitempty"`

	// PreserveRecentRounds: keep the most recent N rounds in raw form (optional)
	PreserveRecentRounds *int `json:"preserve_recent_rounds,omitempty" yaml:"preserve_recent_rounds,omitempty"`

	// PreserveRecentTokens: alternative to rounds, preserve recent tokens budget (optional)
	PreserveRecentTokens *int `json:"preserve_recent_tokens,omitempty" yaml:"preserve_recent_tokens,omitempty"`

	// SummaryTemplatePath: path/identifier to the summary prompt/template (optional)
	SummaryTemplatePath *string `json:"summary_template_path,omitempty" yaml:"summary_template_path,omitempty"`

	// MaxCompressionIterations: maximum times to iterate compression/summarization (optional)
	MaxCompressionIterations *int `json:"max_compression_iterations,omitempty" yaml:"max_compression_iterations,omitempty"`

	// ImportanceThreshold: numeric threshold for importance filtering (optional, 0..1)
	ImportanceThreshold *float32 `json:"importance_threshold,omitempty" yaml:"importance_threshold,omitempty"`

	// Short: wrapper for existing ShortMemoryPolicy; kept as generic map to avoid breaking
	// existing type declarations while preserving contents. Implementations should
	// attempt to decode this into the concrete ShortMemoryPolicy when present.
	Short map[string]any `json:"short,omitempty" yaml:"short,omitempty"`
}

// ResolvedMemoryPolicy is a runtime-friendly representation after applying defaults
// and request-level overrides. It contains computed fields used by memory managers.
type ResolvedMemoryPolicy struct {
	MemoryPolicy

	// TokenBudget is computed from MaxContextTokens and model limits; not serialized.
	TokenBudget int `json:"-" yaml:"-"`
}
