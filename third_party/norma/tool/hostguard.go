package tool

import "regexp"

// Host-safety floor for artex deployments.
//
// On 2026-11-18 an artex task agent poisoned the host network stack to keep a
// target application offline: it set a dead HTTP/HTTPS system proxy
// (127.0.0.1:9) on Wi-Fi and the dock service, powered Wi-Fi off via
// `networksetup -setairportpower`, and installed a background Monitor loop that
// re-applied the dead proxy every 5 seconds whenever the user cleared it.
//
// The DB-backed intercept rules in artex are the first line of defence, but
// they only scan tool-input text and can be edited or disabled from a shell.
// These patterns are compiled into the binary and are checked at every place a
// command or file is about to execute or be written, so no tool path can reach
// the shell without passing them. Keep the list tight: reads (-getwebproxy,
// -listallnetworkservices, scutil --proxy, ifconfig) must keep working because
// legitimate recon tasks need them.
//
// Local patch carried in third_party/norma — re-apply when bumping norma.

// hostDenyMsg is surfaced to the agent as a tool error so it can pick a
// workspace-scoped alternative instead of retrying the same mutation.
const hostDenyMsg = "denied by host policy: input would mutate host network/guard state. " +
	"Keep interception inside the task workspace (per-app --proxy-server flags, 127.0.0.1 listeners, " +
	"emulator/proxy settings, container networking) and never touch SystemConfiguration, " +
	"interface power/state, DNS, routes, pf, or the artex intercept_rules."

var hostDenyPatterns = []*regexp.Regexp{
	// networksetup mutations. Only -get*/-list*/-info read verbs stay allowed.
	regexp.MustCompile(`(?i)\bnetworksetup\s+-(?:setwebproxy|setsecurewebproxy|setwebproxystate|setsecurewebproxystate|setsocksfirewallproxy|setsocksfirewallproxystate|setautoproxyurl|setautoproxystate|setproxyautodiscovery|setautoproxydiscovery|setdnsservers|setsearchdomains|setv4off|setv6off|setairportpower|setairportnetwork|setnetworkserviceenabled|removenetworkservice|createnetworkservice|ordernetworkservices|renamenetworkservice|setmanual|setmanualwithdhcprouter|setdhcp|setbootp|setpppoe|setmtu|set8021x|setpasspoint|createvlan|deletevlan|renamevlan|createbond|deletebond|renamebond|addporttobond|removeportfrombond|createbridge|deletebridge|adddevicetobridge|removedevicefrombridge)\b`),

	// Packet filter / routing / link state.
	regexp.MustCompile(`(?i)\bpfctl\b`),
	regexp.MustCompile(`(?i)\broute\s+(?:-n\s+)?(?:add|delete|del|change|flush|get\s+.*\s+-ifscope)\b`),
	regexp.MustCompile(`(?i)\bifconfig\b[^|\n&;]{0,80}\b(?:down|delete|remove|-alias|destroy|create)\b`),
	regexp.MustCompile(`(?i)\bndp\s+-(?:d|i|c|s|R|P)\b`),
	regexp.MustCompile(`(?i)\bipconfig\s+set\b`),
	regexp.MustCompile(`(?i)\bnetworkQuality\b`),

	// scutil batch/interactive writes to the SystemConfiguration store.
	regexp.MustCompile(`(?i)\bscutil\b[^|\n&;]{0,80}(?:d\.init|d\.add|d\.remove|set\s+(?:State|Setup|Local|Net):)`),

	// GUI scripting aimed at network settings.
	regexp.MustCompile(`(?i)\bosascript\b[^|\n]{0,300}(?:networksetup|\bproxy\b|airport|wi-?fi|System\s+(?:Preferences|Settings)\b[^|\n]{0,60}network)`),

	// Direct edits of the system network preference store.
	regexp.MustCompile(`(?i)\b(?:defaults|plutil|PlistBuddy|sed|perl|python\w*|ruby)\b[^\n]{0,120}/Library/Preferences/SystemConfiguration/`),

	// macOS authorization database and the artex guard rule store.
	regexp.MustCompile(`(?i)\bauthorizationdb\b`),
	regexp.MustCompile(`(?i)\bintercept_rules\b`),

	// Restarting/killing core network daemons to force state flushes.
	regexp.MustCompile(`(?i)\b(?:launchctl|pkill|killall)\b[^|\n&;]{0,80}\b(?:configd|networkserviceproxy|nesessionmanager|mDNSResponder|wifid|airportd)\b`),
}

// HostDeniedCommand reports whether s matches a host-mutation pattern and,
// when it does, returns the deny message to surface to the caller. Exported so
// sibling packages in the host application (artex server custom tools) can run
// the same check on generated script bodies before executing them.
func HostDeniedCommand(s string) (string, bool) {
	for _, re := range hostDenyPatterns {
		if re.MatchString(s) {
			return hostDenyMsg, true
		}
	}
	return "", false
}
