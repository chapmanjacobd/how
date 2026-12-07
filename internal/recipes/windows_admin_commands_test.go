package recipes

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestWindowsAdminCommandsRank covers Windows system-administration recipes.
// Queries are written the way a reader would ask for the operation, not as the
// recipe description.
func TestWindowsAdminCommandsRank(t *testing.T) {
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
			name:     "discard-both-output-streams-to-nul",
			platform: "windows",
			shell:    "cmd",
			query:    "Run a command silently by discarding standard output and standard error",
			want:     "{{command}} >nul 2>&1",
		},
		{
			name:     "print-the-previous-exit-code",
			platform: "windows",
			shell:    "cmd",
			query:    "Print the exit code of the previous command",
			want:     "echo %ERRORLEVEL%",
		},
		{
			name:     "error-when-exit-code-is-at-least-one",
			platform: "windows",
			shell:    "cmd",
			query:    "Check whether the previous exit code is at least one and print ERROR",
			want:     "if errorlevel 1 echo ERROR",
		},
		{
			name:     "run-another-batch-program-and-return",
			platform: "windows",
			shell:    "cmd",
			query:    "Run another batch program and return to the caller",
			want:     "call {{program}}",
		},
		{
			name:     "append-to-machine-path-through-intermediate-variable",
			platform: "windows",
			shell:    "cmd",
			query:    "Append a directory to the machine PATH through an intermediate variable",
			want:     "set \"NEW_PATH=%PATH%;{{path}}\"\nsetx /M PATH \"%NEW_PATH%\"",
		},
		{
			name:     "print-lines-that-do-not-match",
			platform: "windows",
			shell:    "cmd",
			query:    "Print the lines that do not contain a pattern",
			want:     "findstr /v \"{{pattern}}\" {{path}}",
		},
		{
			name:     "verbose-process-information",
			platform: "windows",
			shell:    "cmd",
			query:    "Show verbose process information including status and CPU time",
			want:     "tasklist /v",
		},
		{
			name:     "filter-process-list-by-image-name",
			platform: "windows",
			shell:    "cmd",
			query:    "Filter the process list by image name",
			want:     "tasklist /fi \"imagename eq {{pattern}}\"",
		},
		{
			name:     "kill-every-process-matching-an-image-filter",
			platform: "windows",
			shell:    "cmd",
			query:    "Kill every process that matches an image-name filter",
			want:     "taskkill /fi \"imagename eq {{pattern}}\"",
		},
		{
			name:     "list-local-user-accounts",
			platform: "windows",
			shell:    "cmd",
			query:    "List the local user accounts",
			want:     "net user",
		},
		{
			name:     "show-one-local-account-details",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the details and group memberships of one local account",
			want:     "net user {{username}}",
		},
		{
			name:     "install-a-winget-package-without-prompts",
			platform: "windows",
			shell:    "cmd",
			query:    "Install a package with winget without the license and source prompts",
			want:     "winget install {{package}} --accept-package-agreements --accept-source-agreements",
		},
		{
			name:     "register-dns-names",
			platform: "windows",
			shell:    "cmd",
			query:    "Refresh all DHCP leases and re-register the computer DNS names",
			want:     "ipconfig /registerdns",
		},
		{
			name:     "netstat-with-owning-executable",
			platform: "windows",
			shell:    "cmd",
			query:    "Show every endpoint with the owning executable and PID",
			want:     "netstat -bao",
		},
		{
			name:     "netstat-refresh-every-second",
			platform: "windows",
			shell:    "cmd",
			query:    "Refresh the connection list every second until interrupted",
			want:     "netstat 1",
		},
		{
			name:     "show-wifi-profile-password",
			platform: "windows",
			shell:    "cmd",
			query:    "Show a stored wireless profile with its security key in plaintext",
			want:     "netsh wlan show profile name=\"{{ssid}}\" key=clear",
		},
		{
			name:     "list-stored-wireless-profiles",
			platform: "windows",
			shell:    "cmd",
			query:    "List the stored wireless profiles",
			want:     "netsh wlan show profile",
		},
		{
			name:     "show-all-wireless-information",
			platform: "windows",
			shell:    "cmd",
			query:    "Show every wireless device, interface, profile, and visible network",
			want:     "netsh wlan show all",
		},
		{
			name:     "show-details-of-every-wireless-profile",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the details of every stored wireless profile",
			want:     "netsh wlan show profile *",
		},
		{
			name:     "show-firewall-profiles",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the domain, private, and public firewall profiles",
			want:     "netsh advfirewall show allprofiles",
		},
		{
			name:     "show-every-firewall-rule",
			platform: "windows",
			shell:    "cmd",
			query:    "Show every firewall rule with netsh",
			want:     "netsh advfirewall firewall show rule name=all",
		},
		{
			name:     "allow-inbound-tcp-to-a-local-port",
			platform: "windows",
			shell:    "cmd",
			query:    "Allow inbound TCP traffic to a local port",
			want:     "netsh advfirewall firewall add rule name=\"{{name}}\" action=allow localport={{port}} protocol=TCP dir=in",
		},
		{
			name:     "show-one-named-firewall-rule",
			platform: "windows",
			shell:    "cmd",
			query:    "Show one named firewall rule",
			want:     "netsh advfirewall firewall show rule name=\"{{name}}\"",
		},
		{
			name:     "delete-one-named-firewall-rule",
			platform: "windows",
			shell:    "cmd",
			query:    "Delete one named firewall rule",
			want:     "netsh advfirewall firewall delete rule name=\"{{name}}\"",
		},
		{
			name:     "allow-inbound-traffic-for-one-program",
			platform: "windows",
			shell:    "cmd",
			query:    "Allow inbound traffic for one program",
			want:     "netsh advfirewall firewall add rule name=\"{{name}}\" action=allow program=\"{{path}}\" dir=in",
		},
		{
			name:     "allow-inbound-traffic-from-one-remote-address",
			platform: "windows",
			shell:    "cmd",
			query:    "Allow inbound traffic from one remote address",
			want:     "netsh advfirewall firewall add rule name=\"{{name}}\" action=allow remoteip={{ip}} dir=in",
		},
		{
			name:     "show-ip-configuration-of-every-interface",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the IP configuration of every interface",
			want:     "netsh interface ip show config",
		},
		{
			name:     "list-network-interfaces-and-states",
			platform: "windows",
			shell:    "cmd",
			query:    "List the network interfaces and their states with netsh",
			want:     "netsh interface show interface",
		},
		{
			name:     "disable-a-network-interface",
			platform: "windows",
			shell:    "cmd",
			query:    "Disable a network interface",
			want:     "netsh interface set interface name=\"{{interface}}\" admin=disabled",
		},
		{
			name:     "configure-interface-for-dhcp",
			platform: "windows",
			shell:    "cmd",
			query:    "Configure an interface to obtain its address from DHCP",
			want:     "netsh interface ip set address name=\"{{interface}}\" source=dhcp",
		},
		{
			name:     "assign-a-static-ipv4-address",
			platform: "windows",
			shell:    "cmd",
			query:    "Assign a static IPv4 address, subnet mask, and default gateway",
			want:     "netsh interface ip set address name=\"{{interface}}\" static {{address}} {{mask}} {{gateway}}",
		},
		{
			name:     "short-inline-help-for-a-powershell-command",
			platform: "windows",
			shell:    "powershell",
			query:    "Show the short inline help for a PowerShell command",
			want:     "{{command}} -?",
		},
		{
			name:     "show-every-property-of-an-object",
			platform: "windows",
			shell:    "powershell",
			query:    "Show every property of a PowerShell object instead of the default table view",
			want:     "{{command}} | Select-Object *",
		},
		{
			name:     "list-loaded-powershell-modules",
			platform: "windows",
			shell:    "powershell",
			query:    "List the modules loaded in the current PowerShell session",
			want:     "Get-Module",
		},
		{
			name:     "show-one-loaded-module",
			platform: "windows",
			shell:    "powershell",
			query:    "Show the loaded module with the given name",
			want:     "Get-Module {{name}}",
		},
		{
			name:     "show-every-property-of-one-module",
			platform: "windows",
			shell:    "powershell",
			query:    "Show every property of one module including the properties hidden by the default view",
			want:     "Get-Module {{name}} | Format-List *",
		},
		{
			name:     "find-firewall-rule-by-display-name",
			platform: "windows",
			shell:    "powershell",
			query:    "Find a firewall rule by display name",
			want:     "Get-NetFirewallRule -DisplayName '{{name}}'",
		},
		{
			name:     "filter-firewall-rules-by-direction-and-action",
			platform: "windows",
			shell:    "powershell",
			query:    "Filter firewall rules by direction and action",
			want:     "Get-NetFirewallRule -Direction {{Inbound|Outbound}} -Action {{Allow|Block}}",
		},
		{
			name:     "enable-or-disable-a-firewall-rule",
			platform: "windows",
			shell:    "powershell",
			query:    "Enable or disable an existing firewall rule",
			want:     "Set-NetFirewallRule -Name '{{name}}' -Enabled {{True|False}}",
		},
		{
			name:     "open-the-control-panel",
			platform: "windows",
			shell:    "cmd",
			query:    "Open the Control Panel",
			want:     "control",
		},
		{
			name:     "open-event-viewer",
			platform: "windows",
			shell:    "cmd",
			query:    "Open Event Viewer",
			want:     "eventvwr",
		},
		{
			name:     "open-programs-and-features",
			platform: "windows",
			shell:    "cmd",
			query:    "Open Programs and Features",
			want:     "control appwiz.cpl",
		},
		{
			name:     "open-computer-management",
			platform: "windows",
			shell:    "cmd",
			query:    "Open Computer Management",
			want:     "compmgmt.msc",
		},
		{
			name:     "open-disk-management",
			platform: "windows",
			shell:    "cmd",
			query:    "Open Disk Management",
			want:     "diskmgmt.msc",
		},
		{
			name:     "switch-system-theme-to-dark-mode",
			platform: "windows",
			shell:    "cmd",
			query:    "Switch the Windows system theme to dark mode",
			want:     "reg add \"HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize\" /v SystemUsesLightTheme /t REG_DWORD /d 0 /f",
		},
		{
			name:     "switch-apps-to-dark-mode",
			platform: "windows",
			shell:    "cmd",
			query:    "Switch app windows to dark mode",
			want:     "reg add \"HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize\" /v AppsUseLightTheme /t REG_DWORD /d 0 /f",
		},
		{
			name:     "restart-explorer-to-apply-theme-changes",
			platform: "windows",
			shell:    "cmd",
			query:    "Restart Explorer so the desktop picks up theme and registry changes",
			want:     "taskkill /f /im explorer.exe && start explorer.exe",
		},
		{
			name:     "open-system-information",
			platform: "windows",
			shell:    "cmd",
			query:    "Open System Information",
			want:     "msinfo32",
		},
		{
			name:     "open-system-configuration",
			platform: "windows",
			shell:    "cmd",
			query:    "Open System Configuration including the boot options",
			want:     "msconfig",
		},
		{
			name:     "open-firewall-with-advanced-security",
			platform: "windows",
			shell:    "cmd",
			query:    "Open Windows Defender Firewall with Advanced Security",
			want:     "wf.msc",
		},
		{
			name:     "run-media-appropriate-disk-optimization",
			platform: "windows",
			shell:    "cmd",
			query:    "Run the media-appropriate optimization on the C drive",
			want:     "defrag c: /o",
		},
		{
			name:     "analyze-fragmentation-without-optimizing",
			platform: "windows",
			shell:    "cmd",
			query:    "Analyze fragmentation only with progress and verbose output",
			want:     "defrag c: /a /u /v",
		},
		{
			name:     "read-reparse-point-data",
			platform: "windows",
			shell:    "cmd",
			query:    "Read the reparse-point data for a path",
			want:     "fsutil reparsepoint query {{path}}",
		},
		{
			name:     "check-whether-a-file-is-sparse",
			platform: "windows",
			shell:    "cmd",
			query:    "Show whether a file is marked sparse",
			want:     "fsutil sparse queryflag {{path}}",
		},
		{
			name:     "dismount-a-volume",
			platform: "windows",
			shell:    "cmd",
			query:    "Dismount a volume so it can be serviced",
			want:     "fsutil volume dismount {{drive}}:",
		},
		{
			name:     "list-loaded-minifilter-drivers",
			platform: "windows",
			shell:    "cmd",
			query:    "List the loaded minifilter drivers",
			want:     "fltmc filters",
		},
		{
			name:     "show-file-version-signature-and-metadata",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the version, signature, and metadata for a file with sigcheck",
			want:     "sigcheck -a {{path}}",
		},
		{
			name:     "submit-file-hash-to-virustotal",
			platform: "windows",
			shell:    "cmd",
			query:    "Submit a file hash to VirusTotal and show the scan result with sigcheck",
			want:     "sigcheck -vt {{path}}",
		},
		{
			name:     "dump-every-autostart-entry",
			platform: "windows",
			shell:    "cmd",
			query:    "Dump every autostart entry from the command line with autorunsc",
			want:     "autorunsc -accepteula -a *",
		},
		{
			name:     "report-dlls-loaded-into-a-process",
			platform: "windows",
			shell:    "cmd",
			query:    "Report the DLLs loaded into a process with listdlls",
			want:     "listdlls {{process}}",
		},
		{
			name:     "list-tcp-and-udp-endpoints-without-resolving",
			platform: "windows",
			shell:    "cmd",
			query:    "List every TCP and UDP endpoint without resolving addresses with tcpvcon",
			want:     "tcpvcon -a -n",
		},
		{
			name:     "defragment-a-single-file",
			platform: "windows",
			shell:    "cmd",
			query:    "Defragment a single file with contig",
			want:     "contig {{path}}",
		},
		{
			name:     "dump-an-event-log",
			platform: "windows",
			shell:    "cmd",
			query:    "Dump an event log such as application, system, or security with psloglist",
			want:     "psloglist {{log}}",
		},
		{
			name:     "launch-process-explorer",
			platform: "windows",
			shell:    "cmd",
			query:    "Launch Process Explorer",
			want:     "procexp",
		},
		{
			name:     "launch-process-monitor",
			platform: "windows",
			shell:    "cmd",
			query:    "Launch Process Monitor",
			want:     "procmon",
		},
		{
			name:     "launch-autoruns",
			platform: "windows",
			shell:    "cmd",
			query:    "Launch Autoruns",
			want:     "autoruns",
		},
		{
			name:     "launch-tcpview",
			platform: "windows",
			shell:    "cmd",
			query:    "Launch TCPView",
			want:     "tcpview",
		},
		{
			name:     "launch-diskview",
			platform: "windows",
			shell:    "cmd",
			query:    "Launch DiskView",
			want:     "diskview",
		},
		{
			name:     "dumpbin-section-summary",
			platform: "windows",
			shell:    "cmd",
			query:    "Show a summary of the sections and their sizes with dumpbin",
			want:     "dumpbin /summary {{path}}",
		},
		{
			name:     "dumpbin-show-every-view",
			platform: "windows",
			shell:    "cmd",
			query:    "Show every available dumpbin view",
			want:     "dumpbin /all {{path}}",
		},
		{
			name:     "dumpbin-coff-and-optional-headers",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the COFF and optional headers with dumpbin",
			want:     "dumpbin /headers {{path}}",
		},
		{
			name:     "dumpbin-exported-symbols",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the exported symbols of a DLL or executable with dumpbin",
			want:     "dumpbin /exports {{path}}",
		},
		{
			name:     "dumpbin-coff-symbol-table",
			platform: "windows",
			shell:    "cmd",
			query:    "Show the COFF symbol table with dumpbin",
			want:     "dumpbin /symbols {{path}}",
		},
		{
			name:     "dumpbin-disassemble-code-section",
			platform: "windows",
			shell:    "cmd",
			query:    "Disassemble the code section with dumpbin",
			want:     "dumpbin /disasm {{path}}",
		},
		{
			name:     "dumpbin-raw-data-hex-dump",
			platform: "windows",
			shell:    "cmd",
			query:    "Show a hexadecimal raw-data dump with dumpbin",
			want:     "dumpbin /rawdata {{path}}",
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
