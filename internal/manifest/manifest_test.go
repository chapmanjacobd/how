package manifest

import (
	"strings"
	"testing"
)

func TestModelsHaveCompletePinnedFiles(t *testing.T) {
	required := map[string]bool{
		"model.safetensors": false,
		"tokenizer.json":    false,
		"config.json":       false,
	}
	for name, model := range Models {
		t.Run(name, func(t *testing.T) {
			if strings.TrimSpace(model.Description) == "" {
				t.Error("Description is empty")
			}
			seen := make(map[string]bool, len(required))
			for _, file := range model.Files {
				if _, ok := required[file.Name]; !ok {
					t.Errorf("unexpected file %q", file.Name)
					continue
				}
				if seen[file.Name] {
					t.Errorf("duplicate file %q", file.Name)
				}
				seen[file.Name] = true
				if !strings.HasPrefix(file.URL, "https://huggingface.co/") {
					t.Errorf("%s URL = %q, want a pinned Hugging Face URL", file.Name, file.URL)
				}
				if len(file.SHA256) != 64 {
					t.Errorf("%s SHA256 = %q, want 64 hex characters", file.Name, file.SHA256)
				}
				if file.Size <= 0 {
					t.Errorf("%s Size = %d, want a positive size", file.Name, file.Size)
				}
			}
			for name := range required {
				if !seen[name] {
					t.Errorf("missing file %q", name)
				}
			}
		})
	}
}
