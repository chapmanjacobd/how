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

// TestObaharethKnowledgeFollowUpRecipeTricksRank covers the advanced kubectl
// output, selection, storage, application-console, cleanup, and legacy commands
// that remained after the first harvest from Omar Bahareth's knowledge wiki.
func TestObaharethKnowledgeFollowUpRecipeTricksRank(t *testing.T) {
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
			name:     "kubelet health check",
			platform: "linux",
			shell:    "bash",
			query:    "check the kubelet health endpoint",
			want:     "curl -L http://{{host}}:10250/healthz",
		},
		{
			name:     "remote installer pipeline",
			platform: "linux",
			shell:    "bash",
			query:    "download a remote installer script with curl and pipe it to bash",
			want:     "curl -fsSL {{url}} | bash",
		},
		{
			name:     "validate manifest dry run",
			platform: "linux",
			shell:    "bash",
			query:    "validate a kubernetes manifest without sending it to the cluster",
			want:     "kubectl create --dry-run=client -f {{path}}",
		},
		{
			name:     "patch service load balancer",
			platform: "linux",
			shell:    "bash",
			query:    "change a kubernetes service to a load balancer with an inline patch",
			want:     "kubectl patch svc {{service}}",
		},
		{
			name:     "pods json every namespace",
			platform: "linux",
			shell:    "bash",
			query:    "dump every kubernetes pod in every namespace as json",
			want:     "kubectl get pods --all-namespaces -o json",
		},
		{
			name:     "pod labels column",
			platform: "linux",
			shell:    "bash",
			query:    "show kubernetes pods with their labels in an extra column",
			want:     "kubectl get pods --show-labels",
		},
		{
			name:     "filter pods by label",
			platform: "linux",
			shell:    "bash",
			query:    "filter kubernetes pods by a label selector",
			want:     "kubectl get pods -l {{label}}",
		},
		{
			name:     "deployment yaml",
			platform: "linux",
			shell:    "bash",
			query:    "print the yaml manifest of one kubernetes deployment in a namespace",
			want:     "kubectl -n {{namespace}} get deployment {{name}} -o yaml",
		},
		{
			name:     "kubeadm config map",
			platform: "linux",
			shell:    "bash",
			query:    "read the kubeadm bootstrap config map from kube-system",
			want:     "kubectl -n kube-system get configmap kubeadm-config -o yaml",
		},
		{
			name:     "list replicasets",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes replicasets including old deployment revisions",
			want:     "kubectl get rs",
		},
		{
			name:     "pod names jsonpath",
			platform: "linux",
			shell:    "bash",
			query:    "print only the names of kubernetes pods matching a label selector",
			want:     "-o jsonpath=",
		},
		{
			name:     "custom columns images",
			platform: "linux",
			shell:    "bash",
			query:    "show a custom column table of kubernetes pod names and container images",
			want:     "custom-columns=",
		},
		{
			name:     "init container status",
			platform: "linux",
			shell:    "bash",
			query:    "show the init container status object for a kubernetes pod stuck initializing",
			want:     "initContainerStatuses",
		},
		{
			name:     "sort pods restart count",
			platform: "linux",
			shell:    "bash",
			query:    "sort kubernetes pods by restart count to surface crash loops",
			want:     "restartCount",
		},
		{
			name:     "sort services by name",
			platform: "linux",
			shell:    "bash",
			query:    "sort kubernetes services by name for stable output",
			want:     "kubectl get services --sort-by=.metadata.name",
		},
		{
			name:     "pods not running",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes pods that are not running in every namespace",
			want:     "--field-selector=status.phase!=Running",
		},
		{
			name:     "top per container",
			platform: "linux",
			shell:    "bash",
			query:    "show cpu and memory usage per container for every kubernetes pod",
			want:     "kubectl top pod --all-namespaces --containers",
		},
		{
			name:     "describe deployment",
			platform: "linux",
			shell:    "bash",
			query:    "show a kubernetes deployment selector strategy conditions and events",
			want:     "kubectl describe deployment {{name}}",
		},
		{
			name:     "describe service",
			platform: "linux",
			shell:    "bash",
			query:    "show a kubernetes service type cluster ip ports selector and endpoints",
			want:     "kubectl describe service {{name}}",
		},
		{
			name:     "describe job",
			platform: "linux",
			shell:    "bash",
			query:    "show a kubernetes job completion state active pods and events",
			want:     "kubectl describe job {{name}}",
		},
		{
			name:     "list endpoints",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes service endpoints and pod ips",
			want:     "kubectl get endpoints",
		},
		{
			name:     "service yaml",
			platform: "linux",
			shell:    "bash",
			query:    "print the yaml manifest of one kubernetes service",
			want:     "kubectl get service {{name}} -o yaml",
		},
		{
			name:     "expose service load balancer",
			platform: "linux",
			shell:    "bash",
			query:    "expose an existing kubernetes service through a cloud load balancer",
			want:     "kubectl expose service {{name}}",
		},
		{
			name:     "rails console in pod",
			platform: "linux",
			shell:    "bash",
			query:    "open a rails console inside a running kubernetes pod",
			want:     "kubectl exec -it {{pod}} -- rails console",
		},
		{
			name:     "rails console environment",
			platform: "linux",
			shell:    "bash",
			query:    "pass a rails environment argument to a console inside a kubernetes pod",
			want:     "rails console -e {{environment}}",
		},
		{
			name:     "rake task in pod",
			platform: "linux",
			shell:    "bash",
			query:    "run a non-interactive rake task inside a kubernetes pod",
			want:     "kubectl exec {{pod}} -- rake {{task}}",
		},
		{
			name:     "append output in pod",
			platform: "linux",
			shell:    "bash",
			query:    "append a command output to a file inside a kubernetes pod with sh -c",
			want:     "sh -c '{{command}} >>{{path}}'",
		},
		{
			name:     "secret from file",
			platform: "linux",
			shell:    "bash",
			query:    "create a kubernetes secret from a file's contents",
			want:     "kubectl create secret generic {{name}} --from-file={{path}}",
		},
		{
			name:     "secret multiple literals",
			platform: "linux",
			shell:    "bash",
			query:    "create a namespaced kubernetes secret with more than one literal value",
			want:     "--from-literal={{key1}}={{value1}} --from-literal={{key2}}={{value2}}",
		},
		{
			name:     "list secrets all namespaces",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes secrets in every namespace without printing values",
			want:     "kubectl get secrets --all-namespaces",
		},
		{
			name:     "list statefulsets",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes statefulsets",
			want:     "kubectl get sts",
		},
		{
			name:     "list storage classes",
			platform: "linux",
			shell:    "bash",
			query:    "list the cluster kubernetes storage classes",
			want:     "kubectl get storageclass",
		},
		{
			name:     "describe persistent volume",
			platform: "linux",
			shell:    "bash",
			query:    "show a persistent volume capacity access modes reclaim policy and claim binding",
			want:     "kubectl describe pv {{name}}",
		},
		{
			name:     "list resource quotas",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes resource quotas and their hard limits in a namespace",
			want:     "kubectl get resourcequota",
		},
		{
			name:     "list limit ranges",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes limitranges that set default and maximum resources",
			want:     "kubectl get limitrange",
		},
		{
			name:     "list network policies",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes network policies",
			want:     "kubectl get networkpolicy",
		},
		{
			name:     "list certificate requests",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes certificate signing requests including pending node and user certificates",
			want:     "kubectl get csr",
		},
		{
			name:     "delete pods by label",
			platform: "linux",
			shell:    "bash",
			query:    "delete every kubernetes pod matching a label selector",
			want:     "kubectl delete pod -l {{label}}",
		},
		{
			name:     "delete deployments by label",
			platform: "linux",
			shell:    "bash",
			query:    "delete every kubernetes deployment matching a label selector",
			want:     "kubectl delete deployment -l {{label}}",
		},
		{
			name:     "delete claims by label",
			platform: "linux",
			shell:    "bash",
			query:    "delete kubernetes persistentvolumeclaims by label",
			want:     "kubectl delete pvc -l {{label}}",
		},
		{
			name:     "delete completed job",
			platform: "linux",
			shell:    "bash",
			query:    "delete a completed kubernetes job and its pod",
			want:     "kubectl delete job {{name}}",
		},
		{
			name:     "delete statefulset keep pods",
			platform: "linux",
			shell:    "bash",
			query:    "delete a kubernetes statefulset with kubectl and cascade false but leave its pods running",
			want:     "kubectl delete sts {{name}} --cascade=false",
		},
		{
			name:     "scale statefulset",
			platform: "linux",
			shell:    "bash",
			query:    "scale a kubernetes statefulset to a replica count",
			want:     "kubectl scale sts/{{name}} --replicas={{count}}",
		},
		{
			name:     "pause rollout",
			platform: "linux",
			shell:    "bash",
			query:    "pause a kubernetes deployment rollout before applying several changes",
			want:     "kubectl rollout pause deployment/{{name}}",
		},
		{
			name:     "resume rollout",
			platform: "linux",
			shell:    "bash",
			query:    "resume a paused kubernetes deployment rollout",
			want:     "kubectl rollout resume deployment/{{name}}",
		},
		{
			name:     "run deployment replicas port",
			platform: "linux",
			shell:    "bash",
			query:    "create a generated kubernetes deployment with a replica count and container port",
			want:     "--replicas={{count}} --port={{port}}",
		},
		{
			name:     "run deployment and service",
			platform: "linux",
			shell:    "bash",
			query:    "create a generated kubernetes deployment and service in one step",
			want:     "--port={{port}} --expose",
		},
		{
			name:     "run bare pod expose",
			platform: "linux",
			shell:    "bash",
			query:    "create a bare kubernetes pod instead of a deployment and expose it",
			want:     "--restart=Never --image={{image}} --port={{port}} --expose",
		},
		{
			name:     "forward to replicaset",
			platform: "linux",
			shell:    "bash",
			query:    "forward a local port to a kubernetes replicaset",
			want:     "kubectl port-forward rs/{{name}}",
		},
		{
			name:     "component status alternate kubeconfig",
			platform: "linux",
			shell:    "bash",
			query:    "query control plane component status through an alternate kubeconfig",
			want:     "kubectl get cs --kubeconfig {{path}}",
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
