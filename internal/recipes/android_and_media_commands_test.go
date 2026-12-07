package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestAndroidAndMediaCommandsRank covers Android, archive, media, and shell
// recipes. The tests use the platform and shell a reader would use for each
// operation.
func TestAndroidAndMediaCommandsRank(t *testing.T) {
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
			name:     "find current directory only",
			platform: "linux",
			shell:    "bash",
			query:    "find names matching a pattern only one level deep with maxdepth",
			want:     "find . -maxdepth 1 -name '{{pattern}}'",
		},
		{
			name:     "find follow symlinks",
			platform: "linux",
			shell:    "bash",
			query:    "list regular files while following symbolic links with find",
			want:     "find -L {{path}} -type f",
		},
		{
			name:     "find zip relative paths",
			platform: "linux",
			shell:    "bash",
			query:    "zip every file under a tree and keep its relative path",
			want:     "find -L {{path}} -type f | zip {{archive}} -@",
		},
		{
			name:     "find zip flatten paths",
			platform: "linux",
			shell:    "bash",
			query:    "zip every file under a tree and flatten its path",
			want:     "find -L {{path}} -type f | zip -j {{archive}} -@",
		},
		{
			name:     "find zip matching relative paths",
			platform: "linux",
			shell:    "bash",
			query:    "zip only files matching a pattern and keep their relative paths",
			want:     "find -L {{path}} -type f -name '{{pattern}}' | zip {{archive}} -@",
		},
		{
			name:     "find zip matching flat paths",
			platform: "linux",
			shell:    "bash",
			query:    "zip only matching files and flatten their paths",
			want:     "find -L {{path}} -type f -name '{{pattern}}' | zip -j {{archive}} -@",
		},
		{
			name:     "count duplicate lines",
			platform: "linux",
			shell:    "bash",
			query:    "count how many distinct lines occur more than once",
			want:     "sort {{path}} | uniq -d | wc -l",
		},
		{
			name:     "git author line totals",
			platform: "linux",
			shell:    "bash",
			query:    "summarize one author's added and deleted lines across git history",
			want:     "git log --author='{{author}}' --pretty=tformat: --numstat",
		},
		{
			name:     "git decoration graph",
			platform: "linux",
			shell:    "bash",
			query:    "show a compact git graph of branches and tags with only decoration commits",
			want:     "git log --graph --decorate --oneline --simplify-by-decoration --all",
		},
		{
			name:     "git apply stat",
			platform: "linux",
			shell:    "bash",
			query:    "print a patch diffstat without applying it",
			want:     "git apply --stat {{patch}}",
		},
		{
			name:     "git am signoff",
			platform: "linux",
			shell:    "bash",
			query:    "apply a mailbox patch and add signed off by line",
			want:     "git am -s < {{patch}}",
		},
		{
			name:     "gitk simplified decorations",
			platform: "linux",
			shell:    "bash",
			query:    "open gitk on the decoration only view of every ref",
			want:     "gitk --simplify-by-decoration --all",
		},
		{
			name:     "ffmpeg hls segment playlist",
			platform: "linux",
			shell:    "bash",
			query:    "split media into fixed length ts segments and write an hls playlist",
			want:     "ffmpeg -i {{input}} -c copy -map 0 -f segment -segment_list",
		},
		{
			name:     "ffmpeg rtp send copy",
			platform: "linux",
			shell:    "bash",
			query:    "send a raw h264 stream over rtp at its native rate and save the sdp",
			want:     "ffmpeg -re -i {{input.h264}} -c:v copy -f rtp",
		},
		{
			name:     "ffmpeg rtp send fixed fps",
			platform: "linux",
			shell:    "bash",
			query:    "retime a raw h264 stream and send it over rtp at a fixed frame rate",
			want:     "-fflags +genpts",
		},
		{
			name:     "ffmpeg rtp receive segmented ts",
			platform: "linux",
			shell:    "bash",
			query:    "receive an sdp described rtp stream and save segmented mpeg ts with a playlist",
			want:     "-protocol_whitelist rtp,udp,sdp,file -i {{input.sdp}} -c:v libx264",
		},
		{
			name:     "ffmpeg rtp receive hls",
			platform: "linux",
			shell:    "bash",
			query:    "receive an sdp described rtp stream and write a vod hls playlist",
			want:     "-f hls -hls_time {{seconds}} -hls_playlist_type vod",
		},
		{
			name:     "ffmpeg avfoundation rtp",
			platform: "osx",
			shell:    "bash",
			query:    "capture a macos avfoundation camera and send it over rtp",
			want:     "ffmpeg -f avfoundation -framerate {{fps}}",
		},
		{
			name:     "android key hash",
			platform: "linux",
			shell:    "bash",
			query:    "compute the android key hash used by facebook with keytool and openssl",
			want:     "keytool -exportcert -alias {{alias}} -keystore {{keystore}} | openssl sha1 -binary | openssl base64",
		},
		{
			name:     "apk certificate",
			platform: "linux",
			shell:    "bash",
			query:    "print the signing certificate stored in an apk with keytool",
			want:     "keytool -printcert -jarfile {{apk}}",
		},
		{
			name:     "android screenshot pull",
			platform: "linux",
			shell:    "bash",
			query:    "save an android device screenshot to the host without crlf corruption",
			want:     "adb -s {{device}} shell screencap -p /sdcard/{{name}}.png && adb -s {{device}} pull",
		},
		{
			name:     "android monkey launch package",
			platform: "linux",
			shell:    "bash",
			query:    "launch an installed android app by package name with monkey launcher category",
			want:     "adb -s {{device}} shell monkey -p {{package}} -c android.intent.category.LAUNCHER 1",
		},
		{
			name:     "android running activity stack",
			platform: "linux",
			shell:    "bash",
			query:    "print the running activity stack from android dumpsys",
			want:     "dumpsys activity activities | sed -En '/Running activities/,/Run #0/p'",
		},
		{
			name:     "android top activity",
			platform: "linux",
			shell:    "bash",
			query:    "show the top activity line from android dumpsys",
			want:     "adb -s {{device}} shell dumpsys activity top | grep ACTIVITY",
		},
		{
			name:     "keytool list alias with password",
			platform: "linux",
			shell:    "bash",
			query:    "list one android keystore alias in detail with a command line password",
			want:     "keytool -list -v -keystore {{keystore}} -alias {{alias}} -storepass {{password}}",
		},
		{
			name:     "bundletool build install",
			platform: "linux",
			shell:    "bash",
			query:    "build an apk set from a bundle install it and remove the temporary apks file",
			want:     "bundletool build-apks --bundle {{bundle.aab}}",
		},
		{
			name:     "android window focus monitor",
			platform: "linux",
			shell:    "bash",
			query:    "watch the android window focus and print it whenever it changes",
			want:     "prev=''; while true; do cur=$(adb -s {{device}} shell dumpsys window",
		},
		{
			name:     "random keystore",
			platform: "linux",
			shell:    "bash",
			query:    "keytool genkeypair throwaway random jks keystore",
			want:     "keytool -genkeypair -alias \"$R\"",
		},
		{
			name:     "random keystore resign apk",
			platform: "linux",
			shell:    "bash",
			query:    "re-sign an apk with jarsigner using a random keystore and a signed copy",
			want:     "jarsigner -verbose -keystore \"$R.jks\"",
		},
		{
			name:     "apktool decode to directory",
			platform: "linux",
			shell:    "bash",
			query:    "decode an apk into a specific directory and overwrite it with apktool",
			want:     "apktool d {{apk}} -o {{directory}} -f",
		},
		{
			name:     "apktool rebuild to path",
			platform: "linux",
			shell:    "bash",
			query:    "rebuild an apk from a decoded directory to a specific path with apktool",
			want:     "apktool b {{directory}} -o {{apk}}",
		},
		{
			name:     "retrace crash log",
			platform: "linux",
			shell:    "bash",
			query:    "deobfuscate an r8 proguard crash log with its mapping file",
			want:     "retrace {{mapping}} {{crash_log}}",
		},
		{
			name:     "tcpdump payload between hosts",
			platform: "linux",
			shell:    "bash",
			query:    "capture only tcp packets with a payload between two hosts to a pcap with tcpdump",
			want:     "tcpdump -i {{interface}} -s 0 'tcp and (ip[2:2]",
		},
		{
			name:     "hex to base64",
			platform: "linux",
			shell:    "bash",
			query:    "convert a hex string to base64 with printf xxd reverse plain",
			want:     "printf '%s' '{{hex}}' | xxd -r -p | base64",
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
