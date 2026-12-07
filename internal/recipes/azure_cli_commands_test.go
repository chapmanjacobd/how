package recipes

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestAzureCLICommandsRank covers Azure CLI recipes for login, resource
// groups, virtual machines, disks, networking, and load balancers. Queries are
// written the way a reader would ask for the operation.
func TestAzureCLICommandsRank(t *testing.T) {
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
			name:     "device-code login",
			platform: "linux",
			shell:    "bash",
			query:    "authenticate to the Azure CLI on a terminal that cannot open a browser with a device code",
			want:     "az login --use-device-code",
		},
		{
			name:     "resource group list",
			platform: "linux",
			shell:    "bash",
			query:    "list resource groups in the current Azure subscription",
			want:     "az group list",
		},
		{
			name:     "virtual machine show",
			platform: "linux",
			shell:    "bash",
			query:    "show every property of an Azure virtual machine",
			want:     "az vm show -g {{resource_group}} -n {{vm_name}}",
		},
		{
			name:     "instance view table",
			platform: "linux",
			shell:    "bash",
			query:    "show a virtual machine's runtime state and instance metadata as a table",
			want:     "az vm get-instance-view -g {{resource_group}} -n {{vm_name}} --output table",
		},
		{
			name:     "virtual machine size name",
			platform: "linux",
			shell:    "bash",
			query:    "print only the size name of an Azure virtual machine",
			want:     "az vm show -g {{resource_group}} -n {{vm_name}} --query '[hardwareProfile.vmSize]' -o tsv",
		},
		{
			name:     "virtual machine public IPs",
			platform: "linux",
			shell:    "bash",
			query:    "print the public IP addresses of an Azure VM",
			want:     "az vm show -d -g {{resource_group}} -n {{vm_name}} --query 'publicIps' -o tsv",
		},
		{
			name:     "regional size list",
			platform: "linux",
			shell:    "bash",
			query:    "list the virtual machine sizes available in an Azure region",
			want:     "az vm list-sizes -l {{location}} -o tsv",
		},
		{
			name:     "create from SSH public key",
			platform: "linux",
			shell:    "bash",
			query:    "create an Azure virtual machine from an existing SSH public key",
			want:     "az vm create -g {{resource_group}} -n {{vm_name}} --image {{image}} --ssh-key-values {{path/to/key.pub}} --admin-username {{admin_user}} -l {{location}} --size {{vm_size}}",
		},
		{
			name:     "create in availability set with cloud-init",
			platform: "linux",
			shell:    "bash",
			query:    "create an Azure virtual machine in an availability set and NIC with cloud-init data and return before provisioning finishes",
			want:     "az vm create -g {{resource_group}} -n {{vm_name}} --availability-set {{availability_set}} --nics {{nic}} --image {{image}} --admin-username {{admin_user}} --generate-ssh-keys --custom-data {{path/to/cloud-init.yml}} --no-wait",
		},
		{
			name:     "attach new data disk",
			platform: "linux",
			shell:    "bash",
			query:    "create and attach a new data disk of a requested size to a virtual machine",
			want:     "az vm disk attach -g {{resource_group}} --vm-name {{vm_name}} --disk {{disk_name}} --size-gb {{size_gb}} --new",
		},
		{
			name:     "availability set create",
			platform: "linux",
			shell:    "bash",
			query:    "create an availability set for grouping virtual machines across fault and update domains",
			want:     "az vm availability-set create -g {{resource_group}} -n {{availability_set}}",
		},
		{
			name:     "public IP create",
			platform: "linux",
			shell:    "bash",
			query:    "create a public IP address for an Azure virtual machine or load balancer",
			want:     "az network public-ip create -g {{resource_group}} -n {{public_ip}}",
		},
		{
			name:     "public IP show",
			platform: "linux",
			shell:    "bash",
			query:    "print the address assigned to a public IP",
			want:     "az network public-ip show -g {{resource_group}} -n {{public_ip}} --query '[ipAddress]' -o tsv",
		},
		{
			name:     "network security group create",
			platform: "linux",
			shell:    "bash",
			query:    "create an empty network security group",
			want:     "az network nsg create -g {{resource_group}} -n {{nsg}}",
		},
		{
			name:     "network security group rule create",
			platform: "linux",
			shell:    "bash",
			query:    "add an inbound network security group rule with priority, protocol, and destination port range",
			want:     "az network nsg rule create -g {{resource_group}} --nsg-name {{nsg}} -n {{rule}} --priority {{priority}} --protocol {{protocol}} --destination-port-range {{port}}",
		},
		{
			name:     "network interface create",
			platform: "linux",
			shell:    "bash",
			query:    "create a network interface in a subnet attached to a security group and load balancer backend pool",
			want:     "az network nic create -g {{resource_group}} --name {{nic}} --vnet-name {{vnet}} --subnet {{subnet}} --network-security-group {{nsg}} --lb-name {{lb}} --lb-address-pools {{backend_pool}}",
		},
		{
			name:     "load balancer create",
			platform: "linux",
			shell:    "bash",
			query:    "create a load balancer with a frontend IP configuration, backend pool, and public IP",
			want:     "az network lb create -g {{resource_group}} -n {{lb}} --frontend-ip-name {{frontend_ip}} --backend-pool-name {{backend_pool}} --public-ip-address {{public_ip}}",
		},
		{
			name:     "load balancer health probe",
			platform: "linux",
			shell:    "bash",
			query:    "add a load balancer health probe that checks backend instances",
			want:     "az network lb probe create -g {{resource_group}} --lb-name {{lb}} -n {{probe}} --protocol {{protocol}} --port {{port}}",
		},
		{
			name:     "load balancer rule",
			platform: "linux",
			shell:    "bash",
			query:    "add an Azure load balancing rule that connects a frontend IP and port to a backend pool through a health probe",
			want:     "az network lb rule create -g {{resource_group}} --lb-name {{lb}} -n {{rule}} --protocol {{protocol}} --frontend-port {{frontend_port}} --backend-port {{backend_port}} --frontend-ip-name {{frontend_ip}} --backend-pool-name {{backend_pool}} --probe-name {{probe}}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}
