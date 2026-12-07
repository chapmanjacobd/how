package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestDataAndSparkCommandsRank covers document conversion, Jupyter, MySQL,
// S3 archive, PySpark, Spark, HDFS, and Scala command recipes. The tests use
// the platform and shell a reader would use for each operation.
func TestDataAndSparkCommandsRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		platform string
		shell    string
		query    string
		want     string
	}{
		{
			name:     "github public commit emails",
			platform: "linux",
			shell:    "bash",
			query:    "extract public commit email addresses from a github user's events with curl",
			want:     "curl -s https://api.github.com/users/{{user}}/events/public",
		},
		{
			name:     "pandoc docx explicit writer",
			platform: "linux",
			shell:    "bash",
			query:    "convert markdown to docx with explicit input and output formats",
			want:     "pandoc -f markdown -t docx {{path}} -o {{destination}}",
		},
		{
			name:     "jupyter kernel registration",
			platform: "linux",
			shell:    "bash",
			query:    "register the current python interpreter as a jupyter kernel",
			want:     "python3 -m ipykernel install --user",
		},
		{
			name:     "mysql table row estimate",
			platform: "linux",
			shell:    "bash",
			query:    "estimate a mysql table row count from information_schema",
			want:     "SELECT table_rows FROM information_schema.tables",
		},
		{
			name:     "mysql root password recovery",
			platform: "linux",
			shell:    "bash",
			query:    "reset the mysql root password after skip grant tables",
			want:     "UPDATE mysql.user SET authentication_string=PASSWORD",
		},
		{
			name:     "s3 download zip upload",
			platform: "linux",
			shell:    "bash",
			query:    "download s3 object zip without folder and upload archive",
			want:     "zip -j /tmp/{{key}}.zip /tmp/{{key}}",
		},
		{
			name:     "pyspark shell",
			platform: "linux",
			shell:    "bash",
			query:    "start the pyspark interactive shell",
			want:     "pyspark",
		},
		{
			name:     "spark submit python application",
			platform: "linux",
			shell:    "bash",
			query:    "submit a python spark application to a yarn cluster",
			want:     "spark-submit --master yarn {{path}}.py",
		},
		{
			name:     "spark scala shell",
			platform: "linux",
			shell:    "bash",
			query:    "start the scala spark interactive shell",
			want:     "spark-shell",
		},
		{
			name:     "spark submit compiled jar",
			platform: "linux",
			shell:    "bash",
			query:    "submit a compiled spark application with a main class to yarn",
			want:     "spark-submit --class {{class}} --master yarn {{path}}.jar",
		},
		{
			name:     "hdfs create directory",
			platform: "linux",
			shell:    "bash",
			query:    "create a directory in hdfs",
			want:     "hdfs dfs -mkdir {{path}}",
		},
		{
			name:     "hdfs upload file",
			platform: "linux",
			shell:    "bash",
			query:    "copy a local file into hdfs",
			want:     "hdfs dfs -put {{path}} {{destination}}",
		},
		{
			name:     "hdfs last line",
			platform: "linux",
			shell:    "bash",
			query:    "print the last line of a file in hdfs",
			want:     "hdfs dfs -cat {{path}} | tail -n 1",
		},
		{
			name:     "scala version",
			platform: "linux",
			shell:    "bash",
			query:    "print the installed scala version",
			want:     "scala -version",
		},
		{
			name:     "install versioned tarball with symlink",
			platform: "linux",
			shell:    "bash",
			query:    "install a versioned tarball under usr lib and link its stable name",
			want:     "sudo mv {{dir}} /usr/lib && sudo ln -s /usr/lib/{{dir}} /usr/lib/{{name}}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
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
