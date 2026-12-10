package server

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Autumn-27/artex/agent"
)

// Advisory System-1 triage dedup wiring (#473). OPT-IN and fail-open: with no
// triage profile configured, triageClient returns nil, SetTriageClient(nil) is
// wired onto the agents, and report_finding behaves exactly as before.
//
// This fork's llm_profiles table has no triage-role column, so the profile to use
// for triage is sourced from the environment, read once per agent run:
//
//	ARTEX_TRIAGE_PROFILE_ID   integer id of the llm_profiles row whose base_url
//	                          serves the decision-model contract at <base_url>/systemone.
//	                          Unset / 0 / <0 → triage OFF (default).
//	ARTEX_TRIAGE_MIN_CONFIDENCE  optional float in [0,1]; suppression threshold.
//	                          Unset / out of range → the agent package default (0.5).
//	ARTEX_LLM_PRIVATE_ENDPOINTS  SSRF allow-list for the triage base_url (see
//	                          triageHTTPClient). Unset → private/loopback/metadata
//	                          addresses are refused and triage stays off.
const (
	envTriageProfileID    = "ARTEX_TRIAGE_PROFILE_ID"
	envTriageMinConf      = "ARTEX_TRIAGE_MIN_CONFIDENCE"
	envLLMPrivateEndpoint = "ARTEX_LLM_PRIVATE_ENDPOINTS"
)

// triageProfileID returns the configured triage profile id, 0 when off/unreadable.
// Sourced from ARTEX_TRIAGE_PROFILE_ID (this fork's llm_profiles has no triage-role
// column); DEFAULT unset → 0 → triage OFF.
func (s *Server) triageProfileID() int64 {
	raw := strings.TrimSpace(os.Getenv(envTriageProfileID))
	if raw == "" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0
	}
	return id
}

// triageClient builds the advisory triage client from the configured profile, or
// nil when triage is off. The profile's base_url must serve the decision-model
// contract at <base_url>/systemone; the model is the profile's model. Built per
// agent run (cheap: one env read + one profile read), so toggling the env takes
// effect on the next run without an agent rebuild.
//
// Fail-open by design: an unset env, a missing profile or a profile with no
// base_url/model returns nil, and report_finding behaves exactly as before.
func (s *Server) triageClient() agent.TriageClient {
	id := s.triageProfileID()
	if id <= 0 {
		return nil
	}
	if s.m == nil || s.m.pg == nil {
		return nil
	}
	p, err := s.m.pg.ProfileByID(id)
	if err != nil || p == nil {
		return nil
	}
	if strings.TrimSpace(p.BaseURL) == "" || strings.TrimSpace(p.Model) == "" {
		return nil
	}
	client := s.triageHTTPClient(p.BaseURL)
	if client == nil {
		return nil
	}
	s.applyTriageThreshold()
	slog.Info("[triage] initialized triage client", "profile_id", id)
	return &agent.SystemOneClient{BaseURL: p.BaseURL, APIKey: p.APIKey, Model: p.Model, HTTP: client}
}

// applyTriageThreshold pushes ARTEX_TRIAGE_MIN_CONFIDENCE into the agent package.
// An unset or out-of-range value keeps the agent default (SetTriageMinConfidence
// treats <=0 as "restore default").
func (s *Server) applyTriageThreshold() {
	raw := strings.TrimSpace(os.Getenv(envTriageMinConf))
	if raw == "" {
		return
	}
	if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 && v <= 1 {
		agent.SetTriageMinConfidence(v)
	}
}

// triageHTTPClient builds the HTTP client for the decision endpoint under an SSRF
// endpoint guard: a triage profile is a stored base_url, so without the guard,
// pointing it at an internal host would make the server dial that host on every
// report_finding. The guard refuses private, loopback, link-local and cloud-metadata
// addresses at dial time and does not follow redirects. A refused base_url returns
// nil and triage stays off — the same fail-open path as every other triage failure.
//
// ARTEX_LLM_PRIVATE_ENDPOINTS opens the guard for operators who run the System-1
// model on a private/loopback host (the common case for a local llama.cpp): set it
// to "1"/"true"/"all" to allow every private address, or to a comma-separated list
// of host or host:port entries (e.g. "127.0.0.1:8088,10.0.0.5") to allow only those.
// This fork's model-list path has no dial guard to reuse, so the guard is defined
// here and left additive — it changes nothing outside triage.
func (s *Server) triageHTTPClient(baseURL string) *http.Client {
	allowAll, allowHosts := parseLLMPrivateEndpoints(os.Getenv(envLLMPrivateEndpoint))
	control := func(network, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			host = address
		}
		if allowAll || allowHosts[strings.ToLower(address)] || allowHosts[strings.ToLower(host)] {
			return nil
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return nil // a non-IP dial address is unexpected post-resolve; let it proceed
		}
		if isBlockedIP(ip) {
			return fmt.Errorf("triage: endpoint %s refused (private/loopback/metadata; set %s to allow)", address, envLLMPrivateEndpoint)
		}
		return nil
	}

	var tr *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = base.Clone()
	} else {
		tr = &http.Transport{}
	}
	tr.Proxy = nil // a proxy fetches the target itself and would bypass the dial guard
	tr.DialContext = (&net.Dialer{Timeout: 10 * time.Second, Control: control}).DialContext

	// Validate the configured base_url host up front so a plainly private endpoint
	// is refused before the first report_finding (and logged once at init).
	if host := hostFromURL(baseURL); host != "" {
		if ip := net.ParseIP(host); ip != nil && isBlockedIP(ip) &&
			!allowAll && !allowHosts[strings.ToLower(host)] {
			slog.Warn("[triage] base_url refused, dedup stays off", "host", host)
			return nil
		}
	}

	return &http.Client{
		Transport: tr,
		Timeout:   agent.TriageHTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return fmt.Errorf("triage: redirects are not followed")
		},
	}
}

// parseLLMPrivateEndpoints reads the SSRF allow-list. Returns (allowAll, hosts).
func parseLLMPrivateEndpoints(raw string) (bool, map[string]bool) {
	hosts := map[string]bool{}
	for _, tok := range strings.Split(raw, ",") {
		tok = strings.ToLower(strings.TrimSpace(tok))
		switch tok {
		case "":
			continue
		case "1", "true", "all", "yes", "*":
			return true, hosts
		default:
			hosts[tok] = true
		}
	}
	return false, hosts
}

// isBlockedIP reports whether ip is in an SSRF-sensitive range: loopback,
// link-local (incl. the 169.254.169.254 cloud-metadata address), private, or
// unspecified/multicast.
func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast()
}

// hostFromURL extracts the host (no port) from a base_url for the up-front check.
func hostFromURL(base string) string {
	b := strings.TrimSpace(base)
	if i := strings.Index(b, "://"); i >= 0 {
		b = b[i+3:]
	}
	if i := strings.IndexAny(b, "/?#"); i >= 0 {
		b = b[:i]
	}
	if h, _, err := net.SplitHostPort(b); err == nil {
		return h
	}
	return b
}
