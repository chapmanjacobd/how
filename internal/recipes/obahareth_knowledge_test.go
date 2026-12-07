package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestObaharethKnowledgeRecipeTricksRank covers Kubernetes, Rails, Docker, and
// shell tips harvested from Omar Bahareth's knowledge wiki. Queries are written
// the way a reader would ask for the tip.
func TestObaharethKnowledgeRecipeTricksRank(t *testing.T) {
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
			name:     "all resources every namespace",
			platform: "linux",
			shell:    "bash",
			query:    "list everything in kubernetes",
			want:     "kubectl get all --all-namespaces",
		},
		{
			name:     "pods with node details",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes pods with node and ip details",
			want:     "kubectl get pods -o wide",
		},
		{
			name:     "nodes with labels",
			platform: "linux",
			shell:    "bash",
			query:    "show kubernetes nodes with labels",
			want:     "kubectl get nodes --show-labels",
		},
		{
			name:     "deployments every namespace",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes deployments in every namespace",
			want:     "kubectl get deployments --all-namespaces",
		},
		{
			name:     "watch pods",
			platform: "linux",
			shell:    "bash",
			query:    "watch kubernetes pods for changes",
			want:     "kubectl get pods --watch",
		},
		{
			name:     "follow pod logs",
			platform: "linux",
			shell:    "bash",
			query:    "follow the logs of a kubernetes pod",
			want:     "kubectl logs -f",
		},
		{
			name:     "logs by label",
			platform: "linux",
			shell:    "bash",
			query:    "show logs for kubernetes pods matching a label",
			want:     "kubectl logs -l",
		},
		{
			name:     "shell into pod",
			platform: "linux",
			shell:    "bash",
			query:    "open a shell inside a kubernetes pod",
			want:     "kubectl exec -it",
		},
		{
			name:     "run command in pod",
			platform: "linux",
			shell:    "bash",
			query:    "run a command inside a kubernetes pod",
			want:     "kubectl exec {{pod}} -- {{command}}",
		},
		{
			name:     "copy local file to pod",
			platform: "linux",
			shell:    "bash",
			query:    "copy a local file into a kubernetes pod",
			want:     "kubectl cp {{path}} {{pod}}:",
		},
		{
			name:     "copy file from pod",
			platform: "linux",
			shell:    "bash",
			query:    "copy a file from a kubernetes pod to the local machine",
			want:     "kubectl cp {{pod}}:",
		},
		{
			name:     "apply manifests recursively",
			platform: "linux",
			shell:    "bash",
			query:    "apply all kubernetes manifests in a directory recursively",
			want:     "kubectl apply -R -f",
		},
		{
			name:     "delete manifest resources",
			platform: "linux",
			shell:    "bash",
			query:    "delete kubernetes resources defined in a manifest",
			want:     "kubectl delete -f",
		},
		{
			name:     "force delete stuck pod",
			platform: "linux",
			shell:    "bash",
			query:    "force delete a stuck kubernetes pod",
			want:     "--grace-period=0 --force",
		},
		{
			name:     "delete resources by label",
			platform: "linux",
			shell:    "bash",
			query:    "delete kubernetes resources by label",
			want:     "kubectl delete pods,services -l",
		},
		{
			name:     "scale deployment",
			platform: "linux",
			shell:    "bash",
			query:    "change the number of replicas in a kubernetes deployment",
			want:     "kubectl scale deployment/",
		},
		{
			name:     "rollout status",
			platform: "linux",
			shell:    "bash",
			query:    "check the status of a kubernetes rollout",
			want:     "kubectl rollout status",
		},
		{
			name:     "rollout history",
			platform: "linux",
			shell:    "bash",
			query:    "show the rollout history of a kubernetes deployment",
			want:     "kubectl rollout history",
		},
		{
			name:     "roll back deployment",
			platform: "linux",
			shell:    "bash",
			query:    "roll back a kubernetes deployment to the previous version",
			want:     "kubectl rollout undo deployment/{{name}}",
		},
		{
			name:     "roll back to revision",
			platform: "linux",
			shell:    "bash",
			query:    "roll back a kubernetes deployment to revision 3",
			want:     "--to-revision={{revision}}",
		},
		{
			name:     "set deployment image",
			platform: "linux",
			shell:    "bash",
			query:    "update the image of a kubernetes deployment",
			want:     "kubectl set image",
		},
		{
			name:     "node resource usage",
			platform: "linux",
			shell:    "bash",
			query:    "show kubernetes node resource usage",
			want:     "kubectl top node",
		},
		{
			name:     "pod resource usage",
			platform: "linux",
			shell:    "bash",
			query:    "show kubernetes pod resource usage",
			want:     "kubectl top pod",
		},
		{
			name:     "forward port to service",
			platform: "linux",
			shell:    "bash",
			query:    "forward a local port to a kubernetes service",
			want:     "kubectl port-forward svc/",
		},
		{
			name:     "expose deployment",
			platform: "linux",
			shell:    "bash",
			query:    "expose a kubernetes deployment as a load balancer",
			want:     "kubectl expose deployment/",
		},
		{
			name:     "list namespaces",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes namespaces",
			want:     "kubectl get namespaces",
		},
		{
			name:     "list contexts",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes contexts",
			want:     "kubectl config get-contexts",
		},
		{
			name:     "switch context",
			platform: "linux",
			shell:    "bash",
			query:    "switch to another kubernetes context",
			want:     "kubectl config use-context",
		},
		{
			name:     "default namespace",
			platform: "linux",
			shell:    "bash",
			query:    "set the default namespace for the current kubernetes context",
			want:     "kubectl config set-context --current --namespace",
		},
		{
			name:     "cordon node",
			platform: "linux",
			shell:    "bash",
			query:    "mark a kubernetes node unschedulable",
			want:     "kubectl cordon",
		},
		{
			name:     "uncordon node",
			platform: "linux",
			shell:    "bash",
			query:    "mark a kubernetes node schedulable again",
			want:     "kubectl uncordon",
		},
		{
			name:     "drain node",
			platform: "linux",
			shell:    "bash",
			query:    "drain a kubernetes node for maintenance",
			want:     "kubectl drain",
		},
		{
			name:     "events sorted by time",
			platform: "linux",
			shell:    "bash",
			query:    "list recent kubernetes events sorted by time",
			want:     "kubectl get events",
		},
		{
			name:     "api resources",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes resource types",
			want:     "kubectl api-resources",
		},
		{
			name:     "custom resource definitions",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes custom resource definitions",
			want:     "kubectl get crd",
		},
		{
			name:     "check permission",
			platform: "linux",
			shell:    "bash",
			query:    "check whether i can delete pods in kubernetes",
			want:     "kubectl auth can-i",
		},
		{
			name:     "explain resource",
			platform: "linux",
			shell:    "bash",
			query:    "show documentation for a kubernetes resource",
			want:     "kubectl explain",
		},
		{
			name:     "secret from literal",
			platform: "linux",
			shell:    "bash",
			query:    "create a kubernetes secret from a literal value",
			want:     "kubectl create secret generic",
		},
		{
			name:     "docker registry secret",
			platform: "linux",
			shell:    "bash",
			query:    "create a kubernetes secret for a private docker registry",
			want:     "kubectl create secret docker-registry",
		},
		{
			name:     "temporary pod shell",
			platform: "linux",
			shell:    "bash",
			query:    "run a temporary kubernetes pod with a shell",
			want:     "kubectl run --rm -it",
		},
		{
			name:     "running pods",
			platform: "linux",
			shell:    "bash",
			query:    "list running kubernetes pods",
			want:     "--field-selector=status.phase=Running",
		},
		{
			name:     "new rails app with postgres",
			platform: "linux",
			shell:    "bash",
			query:    "create a new rails app with postgresql",
			want:     "rails new {{name}} --database=postgresql",
		},
		{
			name:     "new rails app without active record",
			platform: "linux",
			shell:    "bash",
			query:    "create a rails app without active record",
			want:     "--skip-active-record",
		},
		{
			name:     "edit rails credentials",
			platform: "linux",
			shell:    "bash",
			query:    "edit rails encrypted credentials",
			want:     "rails credentials:edit",
		},
		{
			name:     "run rails migrations",
			platform: "linux",
			shell:    "bash",
			query:    "run rails database migrations",
			want:     "rails db:migrate",
		},
		{
			name:     "open rails console",
			platform: "linux",
			shell:    "bash",
			query:    "open a rails console",
			want:     "rails console",
		},
		{
			name:     "start sidekiq",
			platform: "linux",
			shell:    "bash",
			query:    "start sidekiq background workers",
			want:     "bundle exec sidekiq",
		},
		{
			name:     "push docker image",
			platform: "linux",
			shell:    "bash",
			query:    "push a docker image to a registry",
			want:     "docker push",
		},
		{
			name:     "minikube docker daemon",
			platform: "linux",
			shell:    "bash",
			query:    "use minikube's docker daemon",
			want:     "eval $(minikube docker-env)",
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
