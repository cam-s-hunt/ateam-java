// Package web serves the embedded SvelteKit PM UI and JSON state API.
package web

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/c360studio/ateam/internal/state"
	"github.com/c360studio/ateam/internal/taskrunner"
)

//go:embed all:dist
var embeddedDist embed.FS

// RepoEntry describes a repository registered with the ATeam web server.
type RepoEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Active bool   `json:"active"`
}

// DashboardPayload aggregates the full state for the SvelteKit PM UI.
type DashboardPayload struct {
	ModelRouting ModelRouting        `json:"model_routing"`
	State        *state.State        `json:"state"`
	PickupText   string              `json:"pickup_text"`
	Tasks        []taskrunner.Target `json:"tasks"`
	Repos        []RepoEntry         `json:"repos"`
	ActiveRepo   string              `json:"active_repo"`
}

// Server serves the ATeam HTTP API and embedded static UI.
type Server struct {
	repoRoot              string
	activeRepo            string
	repos                 []string
	webhookSecret         string
	allowUnsignedWebhooks bool
	apiToken              string
	limiter               *webhookLimiter
	forgeFiles            func(root string, cfg state.ForgeConfig) (state.ForgeFiles, error) // tests replace it
	now                   func() time.Time
	replays               *replayMemory // guarded by mu
	mu                    sync.Mutex
	mux                   *http.ServeMux
}

// NewServer creates a new ATeam HTTP server rooted at repoRoot.
func NewServer(repoRoot string) (*Server, error) {
	cleanRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve repository: %w", err)
	}
	s := &Server{
		repoRoot:              cleanRoot,
		activeRepo:            cleanRoot,
		repos:                 loadRegisteredRepos(cleanRoot),
		webhookSecret:         strings.TrimSpace(os.Getenv("ATEAM_WEBHOOK_SECRET")),
		allowUnsignedWebhooks: strings.TrimSpace(os.Getenv("ATEAM_ALLOW_UNSIGNED_WEBHOOKS")) == "1",
		apiToken:              strings.TrimSpace(os.Getenv("ATEAM_API_TOKEN")),
		limiter:               newWebhookLimiter(60, time.Minute),
		replays:               newReplayMemory(1024),
		forgeFiles:            state.NewForgeFiles,
		now:                   time.Now,
		mux:                   http.NewServeMux(),
	}
	if err := s.registerRoutes(); err != nil {
		return nil, err
	}
	return s, nil
}

// Handler returns the HTTP handler for the server.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) registerRoutes() error {
	s.mux.HandleFunc("/api/state", s.handleState)
	s.mux.HandleFunc("/api/model-routing", s.handleModelRouting)
	s.mux.HandleFunc("/api/repos", s.handleRepos)
	s.mux.HandleFunc("/api/forges", s.handleForges)
	s.mux.HandleFunc("/api/cards", s.handleCards)
	s.mux.HandleFunc("/api/cards/move", s.handleCardMove)
	s.mux.HandleFunc("/api/handoff", s.handleHandoff)
	s.mux.HandleFunc("/api/mode", s.handleMode)
	s.mux.HandleFunc("/api/openspec", s.handleOpenSpec)
	s.mux.HandleFunc("/api/openspec/approve", s.handleOpenSpecApprove)
	s.mux.HandleFunc("/api/shortcuts", s.handleShortcuts)
	s.mux.HandleFunc("/api/sync", s.handleSyncForge)
	s.mux.HandleFunc("/api/webhooks/gitea", s.handleWebhook("gitea"))
	s.mux.HandleFunc("/api/webhooks/github", s.handleWebhook("github"))

	sub, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		return err
	}
	fileServer := http.FileServer(http.FS(sub))
	// An unknown API path is an error, not the application's index.html with 200 (#621).
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "unknown API path: "+r.URL.Path)
	})
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := fs.Stat(sub, path); err != nil {
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
	return nil
}

func (s *Server) authorizeAPIRequest(w http.ResponseWriter, r *http.Request, remoteMsg string) bool {
	token := strings.TrimSpace(s.apiToken)
	if token == "" {
		token = strings.TrimSpace(os.Getenv("ATEAM_API_TOKEN"))
	}
	if token != "" {
		provided := strings.TrimSpace(r.Header.Get("X-ATeam-Token"))
		if provided == "" {
			if bearer, ok := strings.CutPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer "); ok {
				provided = strings.TrimSpace(bearer)
			}
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid or missing API token")
			return false
		}
		return true
	}
	if !isLoopbackRequest(r.RemoteAddr) {
		writeError(w, http.StatusUnauthorized, remoteMsg)
		return false
	}
	// A page on another site can have its DNS name re-pointed at 127.0.0.1; the browser then sends this server a
	// loopback request whose Host and Origin both name that site, so the peer address alone does not show the user
	// addressed the board. Without a token, answer only a request addressed to this machine by a loopback name.
	if !loopbackAddressed(r) {
		writeError(w, http.StatusForbidden, "without ATEAM_API_TOKEN the board answers only localhost, 127.0.0.1 and [::1]")
		return false
	}
	return true
}

// loopbackAddressed reports whether r's Host, and its Origin when it has one, name a loopback host.
func loopbackAddressed(r *http.Request) bool {
	if !isLoopbackHost(r.Host) {
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && isLoopbackHost(u.Host)
}

// isLoopbackHost reports whether authority ("localhost:8420", "[::1]", "127.0.0.1") names a loopback host.
func isLoopbackHost(authority string) bool {
	host := strings.TrimSpace(authority)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return isLoopbackRequest(strings.Trim(host, "[]"))
}

func (s *Server) validateReadRequest(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	if isCrossSite(r) {
		writeError(w, http.StatusForbidden, "cross-site read rejected")
		return false
	}
	return s.authorizeAPIRequest(w, r, "remote read requires ATEAM_API_TOKEN")
}

func (s *Server) validateMutationRequest(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	if isCrossSite(r) {
		writeError(w, http.StatusForbidden, "cross-origin mutation rejected")
		return false
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
			writeError(w, http.StatusForbidden, "cross-origin mutation rejected")
			return false
		}
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	return s.authorizeAPIRequest(w, r, "remote mutation requires ATEAM_API_TOKEN")
}

// isCrossSite reports whether the browser marked r as sent from another site.
func isCrossSite(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site")
}

func isLoopbackRequest(remoteAddr string) bool {
	host := extractClientIP(remoteAddr)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func loadRegisteredRepos(primary string) []string {
	repos := []string{primary}
	seen := map[string]bool{primary: true}
	p := filepath.Join(primary, ".ateam", "repos.json")
	if data, err := os.ReadFile(p); err == nil {
		var saved []string
		if json.Unmarshal(data, &saved) == nil {
			for _, item := range saved {
				clean := filepath.Clean(strings.TrimSpace(item))
				if clean != "" && !seen[clean] && isValidRepoDir(clean) {
					seen[clean] = true
					repos = append(repos, clean)
				}
			}
		}
	}
	return repos
}

func saveRegisteredRepos(primary string, repos []string) error {
	dir := filepath.Join(primary, ".ateam")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create repository registry: %w", err)
	}
	data, err := json.MarshalIndent(repos, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "repos-*.json")
	if err != nil {
		return fmt.Errorf("create repository registry: %w", err)
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		return fmt.Errorf("write repository registry: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close repository registry: %w", err)
	}
	if err := os.Rename(file.Name(), filepath.Join(dir, "repos.json")); err != nil {
		return fmt.Errorf("save repository registry: %w", err)
	}
	return nil
}

func isValidRepoDir(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
		return true
	}
	return false
}

func (s *Server) currentRepo() string {
	if s.activeRepo != "" {
		return s.activeRepo
	}
	return s.repoRoot
}

func (s *Server) repoEntries() []RepoEntry {
	active := s.currentRepo()
	out := make([]RepoEntry, 0, len(s.repos))
	for _, p := range s.repos {
		name := filepath.Base(p)
		out = append(out, RepoEntry{
			ID:     p,
			Name:   name,
			Path:   p,
			Active: p == active,
		})
	}
	return out
}

func (s *Server) buildDashboard(ctx context.Context) (*DashboardPayload, error) {
	root := s.currentRepo()
	st, err := state.Refresh(ctx, root, false)
	if err != nil {
		return nil, err
	}
	tasks, _ := taskrunner.ListTargets(ctx, root)
	return &DashboardPayload{
		ModelRouting: readModelRouting(root),
		State:        st,
		PickupText:   state.BuildPickupSummary(st),
		Tasks:        tasks,
		Repos:        s.repoEntries(),
		ActiveRepo:   root,
	}, nil
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.validateReadRequest(w, r) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	payload, err := s.buildDashboard(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

type repoRequest struct {
	Active     string `json:"active,omitempty"`
	AddPath    string `json:"add_path,omitempty"`
	RemovePath string `json:"remove_path,omitempty"`
}

func (s *Server) handleRepos(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if !s.validateReadRequest(w, r) {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"repos":       s.repoEntries(),
			"active_repo": s.currentRepo(),
		})
		return
	}
	if !s.validateMutationRequest(w, r) {
		return
	}
	var req repoRequest
	if !decodeBody(w, r, &req, "repo") {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if add := strings.TrimSpace(req.AddPath); add != "" {
		clean, err := filepath.Abs(add)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid repository path")
			return
		}
		if !isValidRepoDir(clean) {
			writeError(w, http.StatusBadRequest, "directory must exist and contain .git or AGENTS.md")
			return
		}
		exists := false
		for _, p := range s.repos {
			if p == clean {
				exists = true
				break
			}
		}
		if !exists {
			next := append(append([]string(nil), s.repos...), clean)
			if err := saveRegisteredRepos(s.repoRoot, next); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			s.repos = next
		}
		s.activeRepo = clean
	} else if rem := strings.TrimSpace(req.RemovePath); rem != "" {
		clean := filepath.Clean(rem)
		if clean == s.repoRoot {
			writeError(w, http.StatusBadRequest, "cannot remove primary startup repository")
			return
		}
		var kept []string
		for _, p := range s.repos {
			if p != clean {
				kept = append(kept, p)
			}
		}
		if err := saveRegisteredRepos(s.repoRoot, kept); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.repos = kept
		if s.activeRepo == clean {
			s.activeRepo = s.repoRoot
		}
	} else if act := strings.TrimSpace(req.Active); act != "" {
		matched := ""
		clean := filepath.Clean(act)
		for _, p := range s.repos {
			if p == clean {
				matched = p
				break
			}
		}
		if matched == "" {
			writeError(w, http.StatusBadRequest, "unknown repository: "+act)
			return
		}
		s.activeRepo = matched
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"repos":       s.repoEntries(),
		"active_repo": s.currentRepo(),
	})
}

type forgeRequest struct {
	Action   string              `json:"action,omitempty"`
	Provider state.ForgeProvider `json:"provider"`
	BaseURL  string              `json:"base_url,omitempty"`
	Owner    string              `json:"owner,omitempty"`
	Repo     string              `json:"repo,omitempty"`
}

func (s *Server) handleForges(w http.ResponseWriter, r *http.Request) {
	if !s.validateMutationRequest(w, r) {
		return
	}
	var req forgeRequest
	if !decodeBody(w, r, &req, "forge") {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.validateRepoSelection(w, r) {
		return
	}

	root := s.currentRepo()
	// A committed list would overwrite the edit on the next refresh, so refuse it and name the file (#333 OQ2).
	settings, committed, err := state.LoadSettings(root)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if committed && len(settings.Forges) > 0 {
		writeError(w, http.StatusConflict, "forges are committed in "+state.SettingsPath+"; edit that file instead")
		return
	}
	var badReqErr error
	st, err := state.Update(root, func(cur *state.State) error {
		if strings.EqualFold(strings.TrimSpace(req.Action), "remove") {
			cur.RemoveForge(req.Provider)
			return nil
		}
		if err := cur.UpsertForge(state.ForgeConfig{
			Provider: req.Provider,
			BaseURL:  req.BaseURL,
			Owner:    req.Owner,
			Repo:     req.Repo,
		}); err != nil {
			badReqErr = err
			return err
		}
		return nil
	})
	if badReqErr != nil {
		writeError(w, http.StatusBadRequest, badReqErr.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"forge":  st.Forge,
		"forges": st.Forges,
	})
}

func (s *Server) handleCards(w http.ResponseWriter, r *http.Request) {
	if !s.validateMutationRequest(w, r) {
		return
	}
	var card state.BoardCard
	if !decodeBody(w, r, &card, "card") {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.validateRepoSelection(w, r) {
		return
	}

	var updated state.BoardCard
	var badReqErr error
	_, err := state.Update(s.currentRepo(), func(st *state.State) error {
		c, err := st.UpsertCard(card)
		if err != nil {
			badReqErr = err
			return err
		}
		updated = c
		return nil
	})
	if badReqErr != nil {
		writeError(w, http.StatusBadRequest, badReqErr.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type moveRequest struct {
	ID     string `json:"id"`
	Column string `json:"column"`
	// Agent is a pointer so an omitted field keeps the assignee and "" clears it (#473).
	Agent *string `json:"agent,omitempty"`
}

func (s *Server) handleCardMove(w http.ResponseWriter, r *http.Request) {
	if !s.validateMutationRequest(w, r) {
		return
	}
	var req moveRequest
	if !decodeBody(w, r, &req, "move") {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.validateRepoSelection(w, r) {
		return
	}

	var updated state.BoardCard
	var badReqErr error
	_, err := state.Update(s.currentRepo(), func(st *state.State) error {
		c, err := st.MoveCard(req.ID, req.Column, req.Agent)
		if err != nil {
			badReqErr = err
			return err
		}
		updated = c
		return nil
	})
	if badReqErr != nil {
		writeError(w, http.StatusBadRequest, badReqErr.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// handoffRequest holds the handoff fields a caller owns. Branch, checkpoint, dirty flag, time, staleness and
// auto-compaction come from the server, never the body (#621).
type handoffRequest struct {
	Goal        string `json:"goal"`
	Addresses   string `json:"addresses"`
	Constraints string `json:"constraints"`
	DoneWhen    string `json:"done_when"`
	ChecksToRun string `json:"checks_to_run"`
	Agent       string `json:"agent"`
	SessionID   string `json:"session_id"`
	Post        *bool  `json:"post"`
}

// handoffResponse is the saved handoff plus what happened to its forge side effects.
type handoffResponse struct {
	state.Handoff
	PRComment       string             `json:"pr_comment"`
	CommitStatuses  string             `json:"commit_statuses,omitempty"`
	WriterLeaseKept *state.WriterLease `json:"writer_lease_kept,omitempty"`
}

// handleHandoff records a handoff with the effects ateam state handoff has: it releases the caller's writer
// lease, posts the PR comment and writes the commit statuses (#621).
func (s *Server) handleHandoff(w http.ResponseWriter, r *http.Request) {
	if !s.validateMutationRequest(w, r) {
		return
	}
	var req handoffRequest
	if !decodeBody(w, r, &req, "handoff") {
		return
	}
	if strings.TrimSpace(req.Goal) == "" {
		writeError(w, http.StatusBadRequest, "goal is required")
		return
	}

	s.mu.Lock()
	if !s.validateRepoSelection(w, r) {
		s.mu.Unlock()
		return
	}
	root := s.currentRepo()
	st, err := state.Refresh(r.Context(), root, false)
	if err != nil {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// The request's own session, never the serve process's environment or lease (#621).
	sessionID := strings.TrimSpace(req.SessionID)
	agent := state.ResolveActiveAgentForSession(root, req.Agent, sessionID, st.Git.Branch, st.Writer)
	ho := state.Handoff{
		Goal:          req.Goal,
		Addresses:     req.Addresses,
		Constraints:   req.Constraints,
		DoneWhen:      req.DoneWhen,
		ChecksToRun:   req.ChecksToRun,
		Agent:         agent,
		SessionID:     sessionID,
		Branch:        st.Git.Branch,
		CheckpointSHA: st.Git.HeadSHA,
		Dirty:         st.Git.Dirty,
		UpdatedAt:     time.Now().UTC(),
	}
	if strings.TrimSpace(ho.Addresses) == "" {
		ho.Addresses = fmt.Sprintf("branch %s, SHA %s", st.Git.Branch, st.Git.HeadSHA)
	}
	force := r.URL.Query().Get("force") == "1"
	var kept *state.WriterLease
	if sessionID != "" {
		kept, err = state.SaveHandoffReleasingLease(root, ho, force, sessionID, func(cur *state.State) {
			cur.CurrentAgent = agent
		})
	} else {
		// No caller identity, so no lease is the caller's: an empty session would make lease ownership fall back
		// to this serve process's environment, terminal and PID.
		_, err = state.Update(root, func(cur *state.State) error {
			if err := cur.SetHandoffGuarded(ho, force); err != nil {
				return err
			}
			cur.CurrentAgent = agent
			kept = cur.Writer
			return nil
		})
	}
	s.mu.Unlock()
	var held *state.HandoffSlotHeldError
	if errors.As(err, &held) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		// A *state.LeaseReleaseError names the saved handoff; the forge post is skipped either way, as in the CLI.
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if sessionID == "" && !st.MetricsOff {
		// The no-session write above saves through SetHandoffGuarded directly instead of
		// SaveHandoffReleasingLease, so the cost-accounting event that save gets from there is appended here
		// instead; a failing append never changes the response.
		if err := state.AppendEvent(root, state.MetricsEvent{Event: state.MetricsHandoff, Agent: agent,
			Branch: ho.Branch, SHA: ho.CheckpointSHA, Mode: string(st.Mode)}); err != nil {
			log.Printf("metrics append: %v", err)
		}
	}

	resp := handoffResponse{Handoff: ho, PRComment: "skipped (post=false)", WriterLeaseKept: kept}
	switch {
	case req.Post != nil && !*req.Post:
	case st.Forge.Provider == state.ForgeLocal:
		resp.PRComment = "skipped (local forge)"
	default:
		// A failed or uncertain post and a status error are reported, never failing the saved handoff (#302).
		post, postErr := state.PostPRHandoffComment(r.Context(), root, st.Forge, ho.Branch, state.FormatFiveFieldPrompt(ho))
		switch {
		case errors.Is(postErr, state.ErrPostUncertain):
			resp.PRComment = fmt.Sprintf("uncertain (%v)", postErr)
		case postErr != nil:
			resp.PRComment = fmt.Sprintf("skipped (%v)", postErr)
		case !post.Posted:
			resp.PRComment = "skipped (no open PR for branch)"
		default:
			resp.PRComment = "posted"
			if post.Existing {
				resp.PRComment += " (already on PR)"
			}
			if state.CommitStatusesEnabled(root) && post.HeadSHA != "" {
				res, statusErr := state.HandoffCommitStatuses(r.Context(), root, st, post, ho)
				resp.CommitStatuses = res.String()
				if statusErr != nil {
					resp.CommitStatuses = fmt.Sprintf("error (%v; %s)", statusErr, res)
				}
			}
		}
	}
	if sessionID == "" {
		w.Header().Set("X-Ateam-Warning", state.HandoffNoSessionWarning(ho))
	}
	writeJSON(w, http.StatusOK, resp)
}

type modeRequest struct {
	Mode string `json:"mode"`
}

func (s *Server) handleMode(w http.ResponseWriter, r *http.Request) {
	if !s.validateMutationRequest(w, r) {
		return
	}
	var req modeRequest
	if !decodeBody(w, r, &req, "mode") {
		return
	}
	mode, ok := state.NormalizeMode(req.Mode)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid mode: "+req.Mode)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.validateRepoSelection(w, r) {
		return
	}

	st, err := state.Update(s.currentRepo(), func(st *state.State) error {
		st.Mode = mode
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mode": string(st.Mode)})
}

func (s *Server) handleOpenSpec(w http.ResponseWriter, r *http.Request) {
	if !s.validateReadRequest(w, r) {
		return
	}
	s.mu.Lock()
	root := s.currentRepo()
	s.mu.Unlock()
	changes, err := state.ScanOpenSpecQueue(root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	specs, _ := state.ScanOpenSpecSpecs(root)
	formatted, hasCaveats := state.FormatOpenSpecQueue(changes)
	wtChanges, wtSkipped := state.ScanWorktreeChanges(r.Context(), root)
	writeJSON(w, http.StatusOK, map[string]any{
		"specs":            specs,
		"changes":          changes,
		"formatted":        formatted,
		"has_caveats":      hasCaveats,
		"worktree_changes": wtChanges,
		"worktree_skipped": wtSkipped,
	})
}

func (s *Server) handleShortcuts(w http.ResponseWriter, r *http.Request) {
	if !s.validateReadRequest(w, r) {
		return
	}
	s.mu.Lock()
	root := s.currentRepo()
	s.mu.Unlock()
	items, err := state.ScanShortcuts(root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type approveRequest struct {
	Change string `json:"change"`
	Branch string `json:"branch"`
	// Digest is the approval digest of the proposal.md and design.md the board showed, read from the worktree on disk
	// (#464); the forge copy must match it, or the approval would bind bytes the owner did not read.
	Digest string `json:"digest"`
}

// changeNameRe is an OpenSpec change directory name; it keeps the request from naming a path outside
// openspec/changes/.
var changeNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// approvalDigestRe is the 12-hex digest state.ApprovalDigest returns.
var approvalDigestRe = regexp.MustCompile(`^[0-9a-f]{12}$`)

// validBranchName reports whether name passes git check-ref-format for a branch, and is also refused when it is "@",
// "HEAD" or holds "#". The approve handler puts the name into forge API paths, so a name that git itself would refuse,
// one that climbs out of the branches path ("../../x"), one a forge reads as an option ("-x") or one that ends the
// path ("a#b") never reaches the forge. Each slash-separated part is checked on its own: git refuses a part that
// starts with "." or ends with ".lock", and a part that ends with "." is refused here as well.
func validBranchName(name string) bool {
	if name == "@" || name == "HEAD" || strings.HasPrefix(name, "-") || strings.Contains(name, "..") || strings.Contains(name, "@{") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return r < ' ' || r == 0x7f || strings.ContainsRune(" ~^:?*[\\#", r)
	})
}

// forgeSpecDeltas reads the spec deltas of the change directory dir (with its trailing slash) at head, keyed as
// state.ApprovalDigest takes them, and the files themselves for the write guard (#602 D3 A). A listing or read error
// is returned, never taken for a change without deltas, which would approve an unread delta.
func forgeSpecDeltas(ctx context.Context, files state.ForgeFiles, head, dir string) (map[string][]byte, []state.ForgeFile, error) {
	capabilities, err := files.Dirs(ctx, head, dir+"specs")
	if err != nil {
		return nil, nil, err
	}
	var specs map[string][]byte
	var read []state.ForgeFile
	for _, capability := range capabilities {
		rel := state.SpecDeltaPath(capability)
		f, err := files.Read(ctx, head, dir+rel)
		if err != nil {
			return nil, nil, err
		}
		if f.Missing {
			continue // a capability directory without spec.md holds no delta
		}
		if specs == nil {
			specs = map[string][]byte{}
		}
		specs[rel] = f.Content
		read = append(read, f)
	}
	return specs, read, nil
}

// handleOpenSpecApprove writes the owner approval edit (state.ApproveEdits) on a change's branch through the forge,
// never a local worktree (#181). The files are read at one head commit so the digest covers the bytes approved, and
// that digest must equal the one the board showed (#464), so a worktree behind or ahead of the branch is a 409. The
// one commit is refused if any of the three moved after that read, so a push in between is a 409 too.
func (s *Server) handleOpenSpecApprove(w http.ResponseWriter, r *http.Request) {
	// shortcut: loopback clients can approve without a token (owner ruling 2026-11-10), require ATEAM_API_TOKEN here once this route's log line shows browser=false
	if !s.validateMutationRequest(w, r) {
		return
	}
	var req approveRequest
	if !decodeBody(w, r, &req, "approve") {
		return
	}
	req.Branch = strings.TrimSpace(req.Branch)
	if !changeNameRe.MatchString(req.Change) || !validBranchName(req.Branch) {
		writeError(w, http.StatusBadRequest, "approve needs a change name and the change's branch, a valid git branch name")
		return
	}
	if !approvalDigestRe.MatchString(req.Digest) {
		writeError(w, http.StatusBadRequest, "approve needs the 12-hex approval digest of the proposal shown")
		return
	}

	// Hold mu only to bind the repository and read its state: the forge calls below can take up to 60 s, and the forge
	// write's own conflict check, not mu, keeps two approvals of one change apart (#474).
	s.mu.Lock()
	if !s.validateRepoSelection(w, r) {
		s.mu.Unlock()
		return
	}
	root := s.currentRepo()
	st, err := state.Load(root)
	startBranch, _ := state.ReadFastGitHead(root)
	s.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if st.IsDefaultBranch(req.Branch) {
		writeError(w, http.StatusBadRequest, "approve writes to a change's branch, never the default branch")
		return
	}
	// The request-time half of the attribution binding, judged before the forge calls start: a lease
	// renewed mid-approval must be judged by its own current record at completion, not by this snapshot's
	// soon-obsolete expiry.
	binding := captureApprovalBinding(st, startBranch, req.Branch, s.now())
	cfg := st.ResolveForge("")
	files, err := s.forgeFiles(root, cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	login, err := files.Login(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	head, err := files.Head(ctx, req.Branch)
	if errors.Is(err, state.ErrForgeNotFound) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	dir := "openspec/changes/" + req.Change + "/"
	read, err := readChangeFiles(ctx, files, head, dir)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if read["proposal.md"].Missing || read["tasks.md"].Missing {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%s has no proposal.md or tasks.md at %s", req.Change, head))
		return
	}
	var design []byte // nil when there is no design.md, as ApprovalDigest expects
	if !read["design.md"].Missing {
		design = append([]byte{}, read["design.md"].Content...)
	}
	specs, specFiles, err := forgeSpecDeltas(ctx, files, head, dir)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	// The board shows the worktree's files from disk; Refresh re-reads the disk, so only a push or pull brings the two
	// together.
	const retry = "; push or pull, refresh, then approve again"
	if got := state.ApprovalDigest(read["proposal.md"].Content, design, specs); got != req.Digest {
		writeError(w, http.StatusConflict, fmt.Sprintf("%s on %s at %s has digest sha256:%s, not the sha256:%s shown%s",
			req.Change, req.Branch, head, got, req.Digest, retry))
		return
	}
	proposal, tasks, err := state.ApproveEdits(read["proposal.md"].Content, design, read["tasks.md"].Content, specs, login, s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writes := []state.ForgeFile{
		{Path: dir + "proposal.md", Content: proposal, SHA: read["proposal.md"].SHA},
		{Path: dir + "tasks.md", Content: tasks, SHA: read["tasks.md"].SHA},
	}
	// The digest also covers design.md and the spec deltas, so the write must fail if one moved, though none is
	// rewritten.
	unchanged := append([]state.ForgeFile{read["design.md"]}, specFiles...)
	err = files.Write(ctx, req.Branch, head, "docs(openspec): approve "+req.Change+" via ateam serve", writes, unchanged)
	// Browsers send Sec-Fetch-Site on every fetch; curl and agent HTTP clients do not, so browser=false is the signal the
	// shortcut at the top of this handler waits for. A caller can forge the header: this flags a careless agent only.
	log.Printf("openspec approve %s on %s as %s from %s browser=%t: %v", req.Change, req.Branch, login, r.RemoteAddr,
		r.Header.Get("Sec-Fetch-Site") != "", err)
	if errors.Is(err, state.ErrForgeConflict) {
		writeError(w, http.StatusConflict, err.Error()+retry)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	recordApprovalMetrics(root, st, binding, req, head, login, s.now())
	writeJSON(w, http.StatusOK, map[string]string{"change": req.Change, "branch": req.Branch, "approved_by": login, "head": head})
}

// approvalBinding is the request-time half of an approval's attribution: judged from the state snapshot
// before the forge calls begin, and re-verified against current records at completion. keying is set only
// when the live branch read straight from .git equals the approved branch and the snapshot's writer lease
// is current at request time; session and agent carry that lease's identity, and taskID the issue's lease
// while the task lease is held (with an issue number) and unexpired at request time.
type approvalBinding struct {
	keyed   bool
	session string
	agent   string
	taskID  string
}

// captureApprovalBinding evaluates the attribution's request-time conditions on the state snapshot: the
// approved branch must still be the checked-out branch, the snapshot's writer lease current (its own
// LastSeen judged against the TTL right here, not later against a stale copy), and the task lease held
// with an issue at this moment. It makes no I/O beyond what the caller already holds.
func captureApprovalBinding(st *state.State, startBranch, approvedBranch string, now time.Time) approvalBinding {
	if startBranch != approvedBranch {
		return approvalBinding{}
	}
	if !state.WriterLeaseCurrent(st.Writer) {
		return approvalBinding{}
	}
	b := approvalBinding{keyed: true}
	b.session, b.agent = st.Writer.SessionID, st.Writer.Agent
	if tl := st.TaskLease; tl != nil && tl.Issue > 0 && now.Before(tl.ExpiresAt) {
		b.taskID = tl.ID
	}
	return b
}

// recordApprovalMetrics appends one cost-accounting event for a successful board approval, naming the change and
// approver. Attribution is bound at both ends of the approval, never off one snapshot: the checkout's branch and
// the writer lease can move or change hands — or be renewed — during a forge round-trip that takes up to 60 s.
// The binding captureApprovalBinding judged at request time (approved branch checked out, writer lease current,
// task lease held) must still hold against current records at completion: the live branch equals the approved
// branch, and a freshly loaded writer lease — current by its own LastSeen, however near the snapshot's expiry
// it looked — carries the same session and agent, so a writer renewed mid-approval keeps its credit while a
// replaced, expired or released one earns none. The issue rides on the task lease's identity, not its snapshot
// expiry: it is attached only while the bound lease id still holds the task at completion, unexpired by the
// lease's own current expiry — a renewal before expiry therefore keeps the issue. When either end fails —
// unreadable state, a branch that moved on or off, an expired, incomplete or replaced lease — the event lands
// in the sessionless unkeyed bucket with no issue, so a session on branch A is never credited for an approval
// of branch B, and an approval is never credited to a session that did not hold it for its duration. The
// snapshot off check here only spares the lock round-trip: AppendEvent re-checks the switch under the append
// lock, so a disable during the forge round-trip still wins. It makes no forge call, and a failing append is
// logged, not returned — the response never changes.
func recordApprovalMetrics(root string, st *state.State, binding approvalBinding, req approveRequest, head, login string, now time.Time) {
	if st.MetricsOff {
		return
	}
	ev := state.MetricsEvent{Ts: now, Event: state.MetricsApproval, Branch: req.Branch, SHA: head,
		Mode: string(st.Mode), Change: req.Change, Approver: login}
	liveBranch, _ := state.ReadFastGitHead(root)
	if binding.keyed {
		fresh, err := state.Load(root)
		if err == nil && liveBranch == req.Branch && state.WriterLeaseCurrent(fresh.Writer) &&
			fresh.Writer.SessionID == binding.session && fresh.Writer.Agent == binding.agent {
			ev.Session, ev.Agent = binding.session, binding.agent
			if binding.taskID != "" && fresh.TaskLease != nil && fresh.TaskLease.ID == binding.taskID &&
				now.Before(fresh.TaskLease.ExpiresAt) {
				ev.Issue = fresh.TaskLease.Issue
			}
		}
	}
	if err := state.AppendEvent(root, ev); err != nil {
		log.Printf("metrics append: %v", err)
	}
}

// readChangeFiles reads the three change documents at head; a read failure is the caller's to report.
func readChangeFiles(ctx context.Context, files state.ForgeFiles, head, dir string) (map[string]state.ForgeFile, error) {
	read := map[string]state.ForgeFile{}
	for _, name := range []string{"proposal.md", "design.md", "tasks.md"} {
		f, err := files.Read(ctx, head, dir+name)
		if err != nil {
			return nil, err
		}
		read[name] = f
	}
	return read, nil
}

type syncRequest struct {
	Provider state.ForgeProvider `json:"provider"`
}

func (s *Server) handleSyncForge(w http.ResponseWriter, r *http.Request) {
	if !s.validateMutationRequest(w, r) {
		return
	}
	var req syncRequest
	if !decodeBody(w, r, &req, "sync") {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.validateRepoSelection(w, r) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	root := s.currentRepo()
	st, err := state.Load(root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	cfg := st.ResolveForge(req.Provider)
	if cfg.Provider == "" || cfg.Provider == state.ForgeLocal {
		writeError(w, http.StatusBadRequest, "forge is not configured for this repository")
		return
	}
	cards, err := state.SyncForgeBoard(ctx, root, cfg)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	milestones, milestonesErr := state.SyncForgeMilestones(ctx, root, cfg)
	if _, err := state.Update(root, func(cur *state.State) error {
		cur.MergeForgeCards(cards, cfg.Provider)
		cur.SetForgeMilestones(cfg.Provider, milestones, milestonesErr)
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"synced": len(cards), "forge": cfg})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// validateRepoSelection must run under mu before any selected-repository write.
// Legacy single-repository clients may omit the header; multi-repository clients
// must bind mutations to the repository they actually displayed.
func (s *Server) validateRepoSelection(w http.ResponseWriter, r *http.Request) bool {
	expected := r.Header.Get("X-ATeam-Repo")
	if expected == s.currentRepo() || (expected == "" && len(s.repos) == 1) {
		return true
	}
	writeError(w, http.StatusConflict, "active repository changed; refresh before making changes")
	return false
}
