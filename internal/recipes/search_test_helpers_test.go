package recipes

import (
	"reflect"
	"sync"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

type recipeSearcherKey struct {
	entries  uintptr
	length   int
	platform string
	shell    string
	display  string
}

var recipeSearchers sync.Map

func newRecipeSearcher(entries []index.Entry, platform, shell, display string) *search.Searcher {
	var entriesPointer uintptr
	if len(entries) > 0 {
		entriesPointer = reflect.ValueOf(&entries[0]).Pointer()
	}
	key := recipeSearcherKey{
		entries:  entriesPointer,
		length:   len(entries),
		platform: platform,
		shell:    shell,
		display:  display,
	}
	if cached, ok := recipeSearchers.Load(key); ok {
		return cached.(*search.Searcher)
	}

	searcher := search.New(&index.Index{Entries: entries}, nil, platform, shell).
		WithDisplayServer(display)
	cached, _ := recipeSearchers.LoadOrStore(key, searcher)
	return cached.(*search.Searcher)
}
