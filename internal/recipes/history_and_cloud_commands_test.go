package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestHistoryAndCloudCommandsRank covers Git history cleanup, CloudWatch,
// Datadog, and AWS command recipes. The tests use the platform and shell a
// reader would use for each operation.
func TestHistoryAndCloudCommandsRank(t *testing.T) {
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
			name:     "git largest blobs",
			platform: "linux",
			shell:    "bash",
			query:    "list the largest files in git history",
			want:     "git rev-list --objects --all",
		},
		{
			name:     "git clone mirror",
			platform: "linux",
			shell:    "bash",
			query:    "clone a repository as a bare mirror for history rewriting",
			want:     "git clone --mirror",
		},
		{
			name:     "git strip large blobs with bfg",
			platform: "linux",
			shell:    "bash",
			query:    "strip large blobs from git history with bfg",
			want:     "--strip-blobs-bigger-than",
		},
		{
			name:     "git expire reflogs and gc",
			platform: "linux",
			shell:    "bash",
			query:    "expire old reflogs and garbage collect git objects",
			want:     "git reflog expire --expire=now --all",
		},
		{
			name:     "git directory size",
			platform: "linux",
			shell:    "bash",
			query:    "show how much disk space the git directory uses",
			want:     "du -sh .git",
		},
		{
			name:     "cloudwatch publish metric",
			platform: "linux",
			shell:    "bash",
			query:    "publish a custom cloudwatch metric",
			want:     "aws cloudwatch put-metric-data",
		},
		{
			name:     "cloudwatch read statistics",
			platform: "linux",
			shell:    "bash",
			query:    "read cloudwatch metric statistics over a time range",
			want:     "aws cloudwatch get-metric-statistics",
		},
		{
			name:     "datadog array query",
			platform: "linux",
			shell:    "bash",
			query:    "search datadog logs for a value in an array of objects",
			want:     "@entries.value:",
		},
		{
			name:     "s3 create bucket",
			platform: "linux",
			shell:    "bash",
			query:    "create an s3 bucket",
			want:     "aws s3 mb s3://",
		},
		{
			name:     "s3 enable public access",
			platform: "linux",
			shell:    "bash",
			query:    "disable the public access block on an s3 bucket",
			want:     "aws s3api put-public-access-block",
		},
		{
			name:     "s3 sync site",
			platform: "linux",
			shell:    "bash",
			query:    "upload a built site to s3 and delete removed files",
			want:     "aws s3 sync",
		},
		{
			name:     "s3 static website hosting",
			platform: "linux",
			shell:    "bash",
			query:    "enable static website hosting on an s3 bucket",
			want:     "aws s3api put-bucket-website",
		},
		{
			name:     "acm request certificate",
			platform: "linux",
			shell:    "bash",
			query:    "request a dns validated acm certificate for cloudfront",
			want:     "aws acm request-certificate",
		},
		{
			name:     "cloudfront create distribution",
			platform: "linux",
			shell:    "bash",
			query:    "create a cloudfront distribution from a json config",
			want:     "aws cloudfront create-distribution",
		},
		{
			name:     "route53 find hosted zone",
			platform: "linux",
			shell:    "bash",
			query:    "find the route 53 hosted zone for a domain",
			want:     "aws route53 list-hosted-zones-by-name",
		},
		{
			name:     "route53 change records",
			platform: "linux",
			shell:    "bash",
			query:    "point a route 53 record at cloudfront with a change batch",
			want:     "aws route53 change-resource-record-sets",
		},
		{
			name:     "s3 public bucket policy",
			platform: "linux",
			shell:    "bash",
			query:    "make an s3 bucket publicly readable for static website hosting",
			want:     "aws s3api put-bucket-policy",
		},
		{
			name:     "acm certificate arn",
			platform: "linux",
			shell:    "bash",
			query:    "request an acm certificate and output only the arn",
			want:     "CertificateArn",
		},
		{
			name:     "acm validation record",
			platform: "linux",
			shell:    "bash",
			query:    "print the dns validation record for an acm certificate",
			want:     "DomainValidationOptions",
		},
		{
			name:     "acm certificate status",
			platform: "linux",
			shell:    "bash",
			query:    "check the status of an acm certificate",
			want:     "Certificate.Status",
		},
		{
			name:     "route53 hosted zone id",
			platform: "linux",
			shell:    "bash",
			query:    "resolve a domain to its route 53 hosted zone id",
			want:     "--max-items 1",
		},
		{
			name:     "cloudfront distribution domain",
			platform: "linux",
			shell:    "bash",
			query:    "get a cloudfront distribution domain name",
			want:     "Distribution.DomainName",
		},
		{
			name:     "acm wait for validation",
			platform: "linux",
			shell:    "bash",
			query:    "wait until an acm certificate is validated",
			want:     "aws acm wait certificate-validated",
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
