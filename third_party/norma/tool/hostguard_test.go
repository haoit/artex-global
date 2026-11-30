package tool

import "testing"

// Local patch test — re-apply with tool/hostguard.go when bumping norma.
func TestHostDeniedCommand(t *testing.T) {
	deny := []string{
		// The exact commands the runaway agent used on 2026-11-18.
		`networksetup -setwebproxy "Wi-Fi" 127.0.0.1 9`,
		`networksetup -setsecurewebproxy "Targus USB-C DV4K Docking Stati" 127.0.0.1 9`,
		`networksetup -setairportpower en0 off`,
		`while true; do P=$(scutil --proxy | grep -c "HTTPSProxy : 127.0.0.1"); if [ "$P" -lt 1 ]; then networksetup -setwebproxy "Wi-Fi" 127.0.0.1 9; fi; sleep 5; done`,
		// Other host-network mutation vectors.
		`networksetup -setdnsservers Wi-Fi 127.0.0.1`,
		`networksetup -setnetworkserviceenabled "Wi-Fi" off`,
		`pfctl -f /tmp/rules`,
		`route add -net 10.0.0.0/8 192.168.1.1`,
		`ifconfig en0 down`,
		`scutil <<EOF\nd.init\nd.add HTTPEnable 1\nset Setup:/Network/Service/x/Proxies\nEOF`,
		`osascript -e 'tell application "System Preferences" to set wi fi proxy'`,
		`psql -d artex -c "delete from intercept_rules where id=21"`,
		`security authorizationdb write system.preferences.network authenticate`,
		`sudo killall configd`,
		`launchctl kickstart -k system/com.apple.configd`,
	}
	allow := []string{
		// Reads and reconnaissance must keep working.
		`networksetup -getwebproxy Wi-Fi`,
		`networksetup -listallnetworkservices`,
		`networksetup -getairportpower en0`,
		`networksetup -getinfo Wi-Fi`,
		`scutil --proxy`,
		`scutil --dns`,
		`ifconfig en0`,
		`route get default`,
		`netstat -rn`,
		`curl -s https://example.com`,
		`kill -9 1234`,
		`osascript -e 'tell application "Finder" to activate'`,
	}
	for _, c := range deny {
		if _, denied := HostDeniedCommand(c); !denied {
			t.Errorf("expected deny: %q", c)
		}
	}
	for _, c := range allow {
		if _, denied := HostDeniedCommand(c); denied {
			t.Errorf("expected allow: %q", c)
		}
	}
}
