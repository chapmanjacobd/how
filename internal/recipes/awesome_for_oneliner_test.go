package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestAwesomeForOnelinerRecipeTricksRank covers the one-liners harvested from
// sheepla/awesome-for-oneliner and the linked project manuals. Queries are
// written the way a reader would ask for the trick, not as the description.
func TestAwesomeForOnelinerRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"date loop", "generate a range of dates with a shell loop using date -d", "date -d"},
		{"rg json", "print ripgrep matches as json lines for a program", "rg --json"},
		{"rg type add", "define a custom file type with ripgrep", "rg --type-add"},
		{"rg pattern file", "search for every pattern listed in a file with ripgrep", "rg -f {{patterns_file}}"},
		{"fd changed within", "find files modified within a duration with fd", "fd --changed-within"},
		{"fd null xargs", "feed nul separated paths to xargs with fd", "fd -0"},
		{"fd clang format", "format every c and cpp source file with fd and clang-format", "fd -e h -e cpp"},
		{"bat diff", "show only changed lines in a file with bat", "bat --diff"},
		{"bat map syntax", "treat files matching a glob as a known syntax with bat", "bat --map-syntax"},
		{"bat config", "generate a commented configuration file for bat", "bat --generate-config-file"},
		{"ag ignore dir", "search a tree while skipping a directory with ag", "ag --ignore-dir"},
		{"ag whole word", "match whole words only with ag", "ag -w"},
		{"ugrep and", "require two patterns on the same line with ugrep", "--and '{{pattern2}}'"},
		{"ugrep andnot", "keep lines matching the first pattern but not the second with ugrep", "--andnot"},
		{"rich stdin", "render markdown from standard input with rich", "rich - --markdown"},
		{"rich rule", "print rich markup with a horizontal rule", "rich --print"},
		{"glow width", "render markdown at a fixed width with glow", "glow -w"},
		{"glow style", "render markdown with a named style with glow", "glow -s"},
		{"sd fixed", "replace a fixed string literally with sd", "sd -F"},
		{"sd across", "replace across the whole input with sd", "sd -A"},
		{"sad batch", "apply a batch edit to every file in a tree with sad", "sad '{{pattern}}'"},
		{"sad exact", "use sad exact string mode for a tree-wide edit", "sad -e"},
		{"jq sum", "sum a stream of json numbers with jq", "reduce inputs"},
		{"jq walk", "lowercase every string value in a nested document with jq", "walk(if type"},
		{"yq yaml output", "query yaml and output yaml with kislyuk yq", "yq -y"},
		{"yq preserve", "query yaml while preserving tags and comments with yq", "yq -Y"},
		{"yq in place", "edit a yaml file in place with kislyuk yq", "yq -i -y"},
		{"jo object", "build a pretty printed json object with jo", "jo -p"},
		{"jo array", "build a json array from standard input", "| jo -a"},
		{"jo nested", "nest json objects with command substitution in jo", "$(jo fruit=Orange"},
		{"dasel query", "query json with dasel selectors", "dasel -i json '{{selector}}'"},
		{"dasel convert", "convert json documents to yaml with dasel", "dasel -i json -o yaml"},
		{"dasel recursive", "recursively find every value for a key with dasel", "dasel -i json '..{{key}}'"},
		{"dasel search", "find every record whose field matches a value with dasel", "search({{key}}"},
		{"jql concatenated", "apply a query to concatenated json documents", "jql '\"a\"'"},
		{"jql selectors", "build an array from several selectors with jql", "jql '\"a\",\"b\",\"c\"'"},
		{"jql recursive", "recursively walk every value in a document with jql", "jql '..'"},
		{"jql raw", "use jql -r to print a raw string", "jql -r"},
		{"jql stream", "process one json document per line as a stream with jql", "jql -s"},
		{"gojq big integer", "read a json integer larger than 64 bits without losing precision", "gojq .foo"},
		{"gojq recursive", "evaluate a recursive function with arbitrary precision in gojq", "fact(50)"},
		{"gojq alt destructure", "destructure different input shapes with gojq alternative operator", "?//"},
		{"rjo object", "build a pretty printed json object with rjo", "rjo -p"},
		{"rjo array", "build a json array from one value per input line with the rust jo port", "| rjo -a"},
		{"rjo nested", "nest json objects with command substitution in rjo", "$(rjo fruit=Orange"},
		{"rjo key value", "convert key value lines to json objects with rjo", "rjo"},
		{"tv sort", "sort table rows by a key with tv", "tv -s"},
		{"tv markdown", "emit a markdown table with tv", "tv --style markdown"},
		{"tvgo header", "render json as a table and keep the header with tvgo", "tvgo | less --header"},
		{"csvq query", "query a csv file with sql from standard input with csvq", "csvq 'select"},
		{"csvq tsv", "query tab separated input with csvq", "csvq -d"},
		{"csvq headerless", "query a csv file with no header row using csvq", "csvq --no-header"},
		{"csvq json", "emit csv query results as json with csvq", "csvq -f json"},
		{"csvq output", "write csv query results to another file with csvq", "csvq -o {{destination}}"},
		{"htmlq base", "extract link targets with absolute urls using htmlq", "htmlq --base"},
		{"htmlq text", "get element text and drop whitespace-only nodes with htmlq -w", "htmlq -w"},
		{"emmet expand", "expand an emmet abbreviation to html", "emmet '#foo"},
		{"emmet skeleton", "expand the html5 document skeleton with emmet", "emmet"},
		{"emmet placeholders", "expand an abbreviation with lsp placeholders in emmet", "emmet -p"},
		{"cell write", "create an xlsx file and set a cell with cell", "cell -to"},
		{"cell read", "read a column from a workbook with cell", "cell -from {{path}} -n"},
		{"cell stdin", "write standard input into a new workbook using gets", "[\"A1\"]=gets()"},
		{"cell sql", "turn worksheet rows into sql inserts with cell", "| psql"},
		{"frawk filter", "filter csv rows by numeric fields with frawk", "frawk -icsv '$4"},
		{"frawk sum", "sum two numeric csv columns with frawk", "sum1 += $6"},
		{"frawk parallel", "sum two numeric csv columns in parallel with frawk", "frawk -icsv -pr"},
		{"frawk select tsv", "select tsv columns and keep tabs with frawk", "frawk -F"},
		{"frawk group mean", "compute a group mean while skipping the header with frawk", "BEGIN { getline"},
		{"opy even", "print even input lines with opy", "opy 'F1%2==0'"},
		{"opy join", "join input into one line with opy", "print(F1,end"},
		{"opy list", "build a list from fields and arithmetic with opy", "F3*3"},
		{"opy accumulate", "accumulate a total with begin and end blocks in opy", "B:{a=0}"},
		{"opy comprehension", "run a python list comprehension over selected fields with opy", "1.0/x"},
		{"rargs named groups", "use named capture groups to build a command from each csv line with rargs", "rargs -p"},
		{"rargs delimiter", "split input on a custom delimiter with rargs", "rargs -d"},
		{"teip characters", "convert the first characters of each line to a timestamp with teip", "teip -c 1-15"},
		{"teip pattern", "run a replacement only on lines that match a pattern with teip", "teip -g"},
		{"teip csv", "uppercase one csv field with teip", "teip --csv"},
		{"teip field range", "uppercase a field range in tsv input with teip", "teip -D"},
		{"teip mask", "mask the lines around each match with teip", "teip -e"},
		{"hawk range", "evaluate a haskell range over standard input with hawk", "hawk '[1..3]'"},
		{"hawk field", "extract the first colon separated field with hawk", "hawk -d:"},
		{"grex color", "generate a colorized regular expression with grex", "grex -c"},
		{"grex surrogates", "escape non ascii and use surrogate pairs with grex", "--with-surrogates"},
		{"align left", "left justify every line with align", "align left"},
		{"align center", "center every line within a fixed width with align", "align center -n"},
		{"align right", "right justify every line with align", "align right"},
		{"forest tree", "render paths as a tree with forest", "forest"},
		{"tate vertical", "convert japanese text to vertical writing with tate", "tate <"},
		{"ffmpeg mirror", "mirror a video horizontally with ffmpeg", "hflip"},
		{"ffmpeg cut", "cut the first duration without re-encoding with ffmpeg", "-t {{duration}} -c copy"},
		{"magick orient", "rotate an image by its exif orientation with magick", "-auto-orient"},
		{"magick canvas", "fill an exact canvas without distortion with magick", "-extent 800x600"},
		{"magick compare", "count differing pixels between two images with magick compare", "compare -metric AE"},
		{"magick exif", "print one exif timestamp with magick", "EXIF:DateTimeOriginal"},
		{"pandoc toc", "add a table of contents with pandoc", "--toc --toc-depth"},
		{"pandoc wrap", "convert to markdown without hard wrapping with pandoc", "--wrap=none"},
		{"pandoc reference", "use a reference docx for styles with pandoc", "--reference-doc"},
		{"pdftotext raw", "extract pdf text in content-stream order with pdftotext", "pdftotext -raw"},
		{"pdftotext nopgbrk", "extract pdf text without form-feed characters between pages with pdftotext", "pdftotext -nopgbrk"},
		{"pdftotext bbox", "write a pdf xhtml file with word bounding boxes with pdftotext", "pdftotext -bbox"},
		{"cpdf info", "show pdf page count metadata encryption with cpdf -info", "cpdf -info"},
		{"cpdf compress", "compress a pdf without changing content with cpdf", "cpdf -compress"},
		{"cpdf squeeze", "apply cpdf squeeze for lossless pdf size reduction", "cpdf -squeeze"},
		{"textimg ansi", "render ansi colored text to a png with textimg", "textimg $'"},
		{"textimg background", "text to png with a black background", "--background black"},
		{"textimg bat", "turn a syntax-highlighted source file into an image", "bat --color=always"},
		{"pastel lighten", "lighten a color with pastel", "pastel lighten"},
		{"pastel saturate", "increase a color saturation with pastel", "pastel saturate"},
		{"pastel mix", "mix two colors with pastel", "pastel mix"},
		{"pastel paint", "print text with foreground and background colors with pastel", "pastel paint"},
		{"uni identify", "show the code point utf-8 bytes and name for a character with uni identify", "uni identify {{text}}"},
		{"uni search", "search the unicode database by name with uni", "uni search"},
		{"uni print range", "print every code point in a range with uni", "uni print {{start}}..{{end}}"},
		{"uni table", "render a unicode block as a table with uni", "uni print -as table"},
		{"uni emoji", "find emojis by cldr keyword with uni", "uni emoji {{keyword}}"},
		{"uni emoji gender", "search emojis by gender and group with uni", "uni emoji -gender man"},
		{"uni json", "emit every unicode property as json with uni", "uni identify -as json -f all"},
		{"chr lookup", "look up a character unicode details with chr", "chr '{{characters}}'"},
		{"chr name", "search characters by unicode name with chr", "chr --name"},
		{"chr colorize", "colorize the character report with chr", "chr --colorize"},
		{"trans brief", "print a brief translation without ansi codes with trans", "trans -b -no-ansi"},
		{"deepl explicit", "translate with explicit source and target languages with deepl", "deepl -F {{source_lang}}"},
		{"deepl detect", "translate and detect the source language with deepl", "deepl -T {{target_lang}}"},
		{"deepl file", "translate the contents of a text file listed by path", "deepl -f {{path}}"},
		{"translatepy translate", "translate text and print json with translatepy", "translatepy translate"},
		{"translatepy transliterate", "transliterate text into another script with translatepy", "translatepy transliterate"},
		{"dateseq range", "generate every date between two endpoints with dateseq", "dateseq {{start}} {{end}}"},
		{"dateseq weekdays", "generate weekdays only with dateseq", "dateseq {{start}} {{end}} --skip"},
		{"dateseq interval", "generate dates at a fixed interval with dateseq", "dateseq {{start}} {{interval}}"},
		{"dateadd add", "add a duration to a date with dateadd", "dateadd {{date}}"},
		{"dateadd subtract", "subtract a day and hour duration from a timestamp with dateadd", "-1d4h"},
		{"dateconv format", "reformat a date with dateconv", "dateconv {{date}} -f"},
		{"dateconv zone", "convert a timestamp between time zones with dateconv", "--from-zone"},
		{"datediff duration", "print the duration between two dates with datediff", "datediff {{date1}} {{date2}}"},
		{"datediff format", "control the datediff duration format", "datediff {{date1}} {{date2}} -f"},
		{"dateround month", "round a date back to the first of its month with dateround", "dateround {{date}} -1"},
		{"dateround weekday", "round to a named weekday with dateround", "dateround today"},
		{"dategrep bound", "print lines with a timestamp older than a bound with dategrep", "dategrep"},
		{"datesort chronological", "sort lines chronologically by their date with datesort", "datesort"},
		{"datetest compare", "compare two dates and set the exit status with datetest", "datetest"},
		{"datezone matrix", "show the same instants in two time zones with datezone", "now {{datetime}}"},
		{"datezone next", "show the next daylight saving transition with datezone", "datezone --next"},
		{"strptime parse", "parse a date with an explicit format with strptime", "strptime -i"},
		{"uniname file", "print unicode names for every character in a file with uniname", "uniname {{path}}"},
		{"unidesc ranges", "report the unicode ranges in a file with unidesc", "unidesc {{path}}"},
		{"unihist histogram", "build a character frequency histogram with unihist", "unihist {{path}}"},
		{"unireverse characters", "reverse characters while keeping utf-8 intact with unireverse", "unireverse {{path}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.Contains(got, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, got, tt.want)
			}
		})
	}
}
